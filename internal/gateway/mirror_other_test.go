package gateway

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/githost"
)

// otherServer is a folder that stands in for https://git.example.org/,
// with an empty repository me/notes in it.
func otherServer(t *testing.T, p *pushRepo) string {
	t.Helper()
	base := t.TempDir()
	there := filepath.Join(base, "me", "notes")
	os.MkdirAll(there, 0o755)
	runGit(t, there, "init", "-q", "--bare")
	p.s.git.Stand = map[string]string{"https://git.example.org/": base + "/"}
	return there
}

func TestCopyToAnotherServer(t *testing.T) {
	p := newPushRepo(t)
	there := otherServer(t, p)
	p.push("main", map[string]string{"a.txt": "one"})
	head := runGit(t, p.work, "rev-parse", "HEAD")
	const set = `{"action":"git_mirror","args":{"name":"notes","url":"https://git.example.org/me/notes","mode":"always"}}`
	p.action(set)
	// The server's GitHub token is never used for another host.
	do(p.h, "PUT", "/api/git/mirror/token", tokenBody, actor)
	p.s.mirrorDue(t.Context(), time.Now())
	if _, err := os.Stat(filepath.Join(there, "refs/heads/main")); err == nil {
		t.Fatal("copied to another server with the GitHub token")
	}
	if w := do(p.h, "POST", "/api/git/repos/notes/mirror/copy", "", actor); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "CG-522") || !strings.Contains(w.Body.String(), "git.example.org") {
		t.Fatalf("copy with no token: %d %s", w.Code, w.Body)
	}
	if w := do(p.h, "PUT", "/api/git/repos/notes/mirror/token", `{"user":"me","value":"a-token-of-its-own"}`, actor); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "a-token") {
		t.Fatalf("own token: %d %s", w.Code, w.Body)
	}
	p.s.mirrorDue(t.Context(), time.Now())
	got, _ := os.ReadFile(filepath.Join(there, "refs/heads/main"))
	if strings.TrimSpace(string(got)) != head {
		t.Fatalf("the other server has %q, want %s", got, head)
	}
	var v MirrorView
	getJSON(t, p.h, "/api/git/repos/notes/mirror", &v)
	if v.OwnSet == nil || v.User != "me" || !v.CanCopy || v.LastCopy == nil {
		t.Fatalf("%+v", v)
	}
	// Another path on the same host keeps the token; another host loses it.
	p.action(`{"action":"git_mirror","args":{"name":"notes","url":"https://git.example.org/me/other","mode":"off"}}`)
	getJSON(t, p.h, "/api/git/repos/notes/mirror", &v)
	if v.OwnSet == nil {
		t.Fatal("the token went with a change of path on one host")
	}
	p.action(`{"action":"git_mirror","args":{"name":"notes","url":"https://elsewhere.example.org/me/notes","mode":"off"}}`)
	v = MirrorView{}
	getJSON(t, p.h, "/api/git/repos/notes/mirror", &v)
	if v.OwnSet != nil || v.CanCopy {
		t.Fatalf("the token stayed for another host: %+v", v)
	}
	for _, bad := range []string{"http://git.example.org/me/notes", "https://me:pw@git.example.org/me/notes", "https://git.example.org/", "https://git.example.org/a/../b", "https://git.example.org/a?x=1", "ssh://git.example.org/a", "https://github.com/me"} {
		if err := githost.CheckRemoteURL(bad); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
}

func TestTimedBringIn(t *testing.T) {
	p := newPushRepo(t)
	there := otherServer(t, p)
	p.push("main", map[string]string{"a.txt": "one"})
	runGit(t, p.work, "push", "-q", there, "HEAD:main")
	p.action(`{"action":"git_mirror","args":{"name":"notes","url":"https://git.example.org/me/notes","mode":"off","pull":"6"}}`)
	now := time.Now()
	p.s.mirrorDue(t.Context(), now) // nothing new there
	var v MirrorView
	getJSON(t, p.h, "/api/git/repos/notes/mirror", &v)
	if v.LastPull == nil || v.PullError != "" || v.Repo.Pull != 6 {
		t.Fatalf("%+v", v)
	}
	// The other server moves ahead.
	hub := filepath.Join(t.TempDir(), "hub")
	runGit(t, t.TempDir(), "clone", "-q", "-b", "main", there, hub)
	writeFile(t, hub+"/b.txt", "made there")
	runGit(t, hub, "add", "-A")
	runGit(t, hub, "commit", "-q", "-m", "made there")
	runGit(t, hub, "push", "-q", "origin", "main")
	ahead := runGit(t, hub, "rev-parse", "HEAD")
	p.s.mirrorDue(t.Context(), now.Add(5*time.Hour))
	if refs, _ := p.s.git.Refs(t.Context(), "notes"); refs["refs/heads/main"] == ahead {
		t.Fatal("brought in before its hours had passed")
	}
	p.s.mirrorDue(t.Context(), now.Add(6*time.Hour))
	if refs, _ := p.s.git.Refs(t.Context(), "notes"); refs["refs/heads/main"] != ahead {
		t.Fatalf("not brought in: %v", refs)
	}
	if log := do(p.h, "GET", "/api/changelog", "", owner).Body.String(); !strings.Contains(log, "Brought in 1 branch of notes from git.example.org: main") || !strings.Contains(log, pullWho) {
		t.Errorf("Activity: %s", log)
	}
	// A failure is said once, and kept for the page.
	os.RemoveAll(there)
	p.s.mirrorDue(t.Context(), now.Add(12*time.Hour))
	p.s.mirrorDue(t.Context(), now.Add(18*time.Hour))
	getJSON(t, p.h, "/api/git/repos/notes/mirror", &v)
	if v.PullError == "" {
		t.Fatalf("no error kept: %+v", v)
	}
	if n := strings.Count(do(p.h, "GET", "/api/changelog", "", owner).Body.String(), "from git.example.org (failed)"); n != 1 {
		t.Errorf("the failure is in Activity %d times", n)
	}
}
