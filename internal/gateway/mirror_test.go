package gateway

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/build"
)

func (p *pushRepo) action(body string) {
	p.t.Helper()
	w := do(p.h, "POST", "/api/actions", body, actor)
	if w.Code != http.StatusAccepted {
		p.t.Fatalf("%s: %d %s", body, w.Code, w.Body)
	}
	var c struct{ ID string }
	json.Unmarshal(w.Body.Bytes(), &c)
	waitFor(p.t, "the action", func() bool {
		var got Command
		json.Unmarshal(do(p.h, "GET", "/api/actions/"+c.ID, "", owner).Body.Bytes(), &got)
		return got.State == "done"
	})
}

// fakeGitHub is a folder that stands in for github.com, with an empty
// repository me/notes in it. It returns what a branch there points at.
func fakeGitHub(t *testing.T, p *pushRepo) func(ref string) string {
	t.Helper()
	base := t.TempDir()
	there := filepath.Join(base, "me", "notes")
	os.MkdirAll(there, 0o755)
	runGit(t, there, "init", "-q", "--bare")
	p.s.git.GitHubBase = base + "/"
	return func(ref string) string {
		out, err := os.ReadFile(filepath.Join(there, ref))
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
}

const tokenBody = `{"value":"github_pat_0123456789abcdefghij"}`

func TestScheduledBuilds(t *testing.T) {
	p := newPushRepo(t)
	nightly := "schedule:\n  - daily 03:00\n" + testPipeline
	p.push("main", map[string]string{build.File: testPipeline, ".cirrus/nightly.yml": nightly})
	at := func(s string) time.Time {
		v, _ := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
		return v
	}
	// Not until the repository's owner turns scheduled builds on.
	p.s.scheduledBuilds(t.Context(), at("2026-12-28 02:59"), at("2026-12-28 03:00"))
	if n := len(p.builds()); n != 0 {
		t.Fatalf("%d builds with scheduled builds off", n)
	}
	p.action(`{"action":"git_build_settings","args":{"name":"notes","on_push":"no","wake":"no","on_schedule":"yes"}}`)
	p.s.scheduledBuilds(t.Context(), at("2026-12-28 02:58"), at("2026-12-28 02:59"))
	if n := len(p.builds()); n != 0 {
		t.Fatalf("%d builds before the time", n)
	}
	p.s.scheduledBuilds(t.Context(), at("2026-12-28 02:59"), at("2026-12-28 03:00"))
	list := p.builds()
	if len(list) != 1 || list[0].File != "nightly" || list[0].Ref != "main" || !list[0].Auto || list[0].Who != "The schedule" {
		t.Fatalf("at the time: %+v", list)
	}
	p.s.scheduledBuilds(t.Context(), at("2026-12-28 03:00"), at("2026-12-28 03:01"))
	if n := len(p.builds()); n != 1 {
		t.Fatalf("%d builds a minute later", n)
	}
}

func TestMirrorCopiesWhatPassed(t *testing.T) {
	p := newPushRepo(t)
	there := fakeGitHub(t, p)
	p.setBuildSettings("yes", "no")
	p.push("main", map[string]string{build.File: testPipeline})
	waitFor(t, "the build", func() bool { return len(p.builds()) == 1 })
	head := runGit(t, p.work, "rev-parse", "HEAD")

	// Rules: an https address, and a way of copying that exists.
	for _, body := range []string{
		`{"action":"git_mirror","args":{"name":"notes","url":"http://example.com/me/notes","mode":"green"}}`,
		`{"action":"git_mirror","args":{"name":"notes","url":"https://github.com/me/notes","mode":"off","pull":"-2"}}`,
		`{"action":"git_mirror","args":{"name":"notes","url":"https://github.com/me/notes","mode":"off","pull":"60m"}}`,
		`{"action":"git_mirror","args":{"name":"notes","url":"https://git.example.org/me/notes","mode":"off","report":"yes"}}`,
		`{"action":"git_mirror","args":{"name":"notes","url":"https://github.com/me/notes","mode":"timer"}}`,
		`{"action":"git_mirror","args":{"name":"notes","url":"","mode":"green"}}`,
		`{"action":"git_mirror_default","args":{"mode":""}}`,
	} {
		if w := do(p.h, "POST", "/api/actions", body, actor); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", body, w.Code)
		}
	}
	p.action(`{"action":"git_mirror","args":{"name":"notes","url":"https://github.com/me/notes","mode":"green"}}`)
	now := time.Now()
	// No token yet: nothing goes.
	p.s.mirrorDue(t.Context(), now)
	if there("refs/heads/main") != "" {
		t.Fatal("copied without a token")
	}
	if w := do(p.h, "PUT", "/api/git/mirror/token", tokenBody, actor); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "github_pat") {
		t.Fatalf("token: %d %s", w.Code, w.Body)
	}
	// The build hasn't passed: green waits.
	p.s.mirrorDue(t.Context(), now)
	if there("refs/heads/main") != "" {
		t.Fatal("copied before the build passed")
	}
	id := p.builds()[0].ID
	if _, err := p.s.builds.update(id, func(b *BuildRun) error { b.State = build.Passed; return nil }); err != nil {
		t.Fatal(err)
	}
	p.s.mirrorDue(t.Context(), now)
	if got := there("refs/heads/main"); got != head {
		t.Fatalf("GitHub has %q, want %s", got, head)
	}
	var v MirrorView
	getJSON(t, p.h, "/api/git/repos/notes/mirror", &v)
	if v.LastCopy == nil || v.Error != "" || v.Repo.URL != "https://github.com/me/notes" || v.TokenSet == nil {
		t.Fatalf("%+v", v)
	}

	// A failed build stays here; "always" sends it anyway.
	p.push("main", map[string]string{"a.txt": "x"})
	waitFor(t, "the second build", func() bool { return len(p.builds()) == 2 })
	p.s.builds.update(p.builds()[0].ID, func(b *BuildRun) error { b.State = build.Failed; return nil })
	p.s.mirrorDue(t.Context(), now)
	if got := there("refs/heads/main"); got != head {
		t.Fatalf("a failed build was copied: %s", got)
	}
	p.action(`{"action":"git_mirror","args":{"name":"notes","url":"https://github.com/me/notes","mode":"always"}}`)
	p.s.mirrorDue(t.Context(), now)
	head2 := runGit(t, p.work, "rev-parse", "HEAD")
	if got := there("refs/heads/main"); got != head2 {
		t.Fatalf("always: GitHub has %q, want %s", got, head2)
	}
}

func TestMirrorTimerAndNoOverwrite(t *testing.T) {
	p := newPushRepo(t)
	there := fakeGitHub(t, p)
	p.push("main", map[string]string{"a.txt": "1"})
	do(p.h, "PUT", "/api/git/mirror/token", tokenBody, actor)
	// The server's own rule, which the repository follows.
	p.action(`{"action":"git_mirror_default","args":{"mode":"timer","hours":"6"}}`)
	p.action(`{"action":"git_mirror","args":{"name":"notes","url":"https://github.com/me/notes","mode":""}}`)
	now := time.Now()
	p.s.mirrorDue(t.Context(), now)
	first := runGit(t, p.work, "rev-parse", "HEAD")
	if got := there("refs/heads/main"); got != first {
		t.Fatalf("first copy: %q", got)
	}
	p.push("main", map[string]string{"a.txt": "2"})
	p.s.mirrorDue(t.Context(), now.Add(5*time.Hour))
	if got := there("refs/heads/main"); got != first {
		t.Fatal("copied before six hours were up")
	}
	p.s.mirrorDue(t.Context(), now.Add(6*time.Hour))
	second := runGit(t, p.work, "rev-parse", "HEAD")
	if got := there("refs/heads/main"); got != second {
		t.Fatalf("after six hours: %q", got)
	}

	// History rewritten here (which the repository first has to allow)
	// is not forced onto GitHub.
	if _, err := p.s.git.SetProtect(t.Context(), "notes", "off"); err != nil {
		t.Fatal(err)
	}
	runGit(t, p.work, "reset", "-q", "--hard", first)
	writeFile(t, p.work+"/a.txt", "other")
	runGit(t, p.work, "commit", "-q", "-am", "another way")
	runGit(t, p.work, "push", "-q", "-f", "origin", "HEAD:main")
	if w := do(p.h, "POST", "/api/git/repos/notes/mirror/copy", "", actor); w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "nothing was overwritten") {
		t.Fatalf("copy now: %d %s", w.Code, w.Body)
	}
	if got := there("refs/heads/main"); got != second {
		t.Fatalf("GitHub was overwritten: %q", got)
	}
	var v MirrorView
	getJSON(t, p.h, "/api/git/repos/notes/mirror", &v)
	if v.Error == "" {
		t.Fatal("the failure isn't shown")
	}
	raw, _ := os.ReadFile(p.s.mirror.path)
	if fi, _ := os.Stat(p.s.mirror.path); fi.Mode().Perm() != 0o600 || strings.Contains(string(raw), "github_pat") || !strings.Contains(string(raw), "sealed:1:") {
		t.Fatalf("the settings file: %v", fi.Mode())
	}
}
