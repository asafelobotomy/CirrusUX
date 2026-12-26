package gateway

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/githost"
)

func TestGitProtectedTags(t *testing.T) {
	s, work, remote := pushedRepo(t)
	ctx := t.Context()
	first := runGit(t, work, "rev-parse", "main~1")
	runGit(t, work, "tag", "v1.0")
	runGit(t, work, "tag", "nightly")
	runGit(t, work, "push", "-q", remote, "v1.0", "nightly")
	v1 := runGit(t, work, "rev-parse", "v1.0")

	// A version tag can't be moved or deleted by a push; the client is
	// told which tag and why.
	out, ok := tryGit(t, work, "push", "--force", remote, first+":refs/tags/v1.0")
	if ok || !strings.Contains(out, "this tag is protected") {
		t.Fatalf("moving v1.0: %s", out)
	}
	if got := lastAudit(s).What; got != "Pushed to notes: tag v1.0 (refused: protected)" {
		t.Errorf("audit: %q", got)
	}
	// The rest of such a push isn't done either.
	runGit(t, work, "commit", "-q", "--allow-empty", "-m", "three")
	out, ok = tryGit(t, work, "push", remote, "main", ":refs/tags/v1.0")
	if ok || !strings.Contains(out, "this tag is protected") || !strings.Contains(out, "the same push changes a protected tag") {
		t.Fatalf("deleting v1.0 with main: %s", out)
	}
	if r, _ := s.git.Refs(ctx, "notes"); r["refs/tags/v1.0"] != v1 || r["refs/heads/main"] == runGit(t, work, "rev-parse", "main") {
		t.Fatalf("after refused pushes: %v", r)
	}
	// Other tags move, and new version tags are welcome.
	runGit(t, work, "tag", "v1.1")
	if out, ok := tryGit(t, work, "push", "--force", remote, "main", "main:refs/tags/nightly", "v1.1"); !ok {
		t.Fatalf("moving nightly: %s", out)
	}
	// "all" holds every tag, "off" none.
	if old, err := s.git.SetProtectTags(ctx, "notes", githost.TagsAll); err != nil || old != githost.TagsVersions {
		t.Fatalf("set all: %q %v", old, err)
	}
	if _, ok := tryGit(t, work, "push", remote, ":refs/tags/nightly"); ok {
		t.Fatal("all: nightly was deleted")
	}
	if _, err := s.git.SetProtectTags(ctx, "notes", githost.TagsOff); err != nil {
		t.Fatal(err)
	}
	if out, ok := tryGit(t, work, "push", remote, ":refs/tags/v1.0"); !ok {
		t.Fatalf("off: %s", out)
	}
	if info, _ := s.git.Info(ctx, "notes"); info.ProtectTags != githost.TagsOff {
		t.Errorf("info: %q", info.ProtectTags)
	}
}

func TestGitTokenForOneRepositoryWithAnEnd(t *testing.T) {
	s, h := newGitServer(t)
	srv := httptest.NewServer(h)
	defer srv.Close()
	for _, name := range []string{"notes", "other"} {
		if err := s.git.Create(t.Context(), name, ""); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	s.gitTokens.now = func() time.Time { return now }
	secret, tok, err := s.gitTokens.Create("owner@example.com", "ci", "read", "notes", 30)
	if err != nil || tok.Repo != "notes" || tok.Expires == nil {
		t.Fatalf("Create: %+v %v", tok, err)
	}
	code := func(repo string) int {
		req, _ := http.NewRequest("GET", srv.URL+"/git/"+repo+".git/info/refs?service=git-upload-pack", nil)
		req.SetBasicAuth("x", secret)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if code("notes") != http.StatusOK || code("other") != http.StatusNotFound || code("nothere") != http.StatusNotFound {
		t.Fatalf("notes %d, other %d", code("notes"), code("other"))
	}
	// It follows a rename, and a new repository under the old name
	// doesn't inherit it.
	s.gitTokens.renameRepo("notes", "journal")
	if err := s.git.Rename(t.Context(), "notes", "journal"); err != nil {
		t.Fatal(err)
	}
	if code("journal") != http.StatusOK || code("notes") != http.StatusNotFound {
		t.Fatal("the token didn't follow the rename")
	}
	now = now.Add(31 * 24 * time.Hour)
	if code("journal") != http.StatusUnauthorized {
		t.Fatal("the token works after its end date")
	}
	s.gitTokens.dropRepo("journal")
	if len(s.gitTokens.List("owner@example.com")) != 0 {
		t.Error("the token outlived its repository's name")
	}
	if _, _, err := s.gitTokens.Create("owner@example.com", "x", "read", "", 5000); err == nil {
		t.Error("a token for longer than ten years was made")
	}
}

func TestSkipCIInCommitMessage(t *testing.T) {
	p := newPushRepo(t)
	p.setBuildSettings("yes", "no")
	p.push("main", map[string]string{build.File: testPipeline})
	waitFor(t, "the first push's build", func() bool { return len(p.builds()) == 1 })
	runGit(t, p.work, "commit", "-q", "--allow-empty", "-m", "Fix a typo [skip ci]")
	runGit(t, p.work, "push", "-q", "origin", "HEAD:main")
	waitFor(t, "the skip in the Changelog", func() bool {
		return strings.Contains(lastAudit(p.s).What, "as its newest commit asks ([skip ci])")
	})
	if n := len(p.builds()); n != 1 {
		t.Fatalf("%d builds after a commit that asked for none", n)
	}
}

func TestBringInFromGitHub(t *testing.T) {
	p := newPushRepo(t)
	fakeGitHub(t, p)
	p.push("main", map[string]string{"a.txt": "one"})
	pull := func() (int, string) {
		w := do(p.h, "POST", "/api/git/repos/notes/mirror/pull", "", actor)
		return w.Code, w.Body.String()
	}
	if code, body := pull(); code != http.StatusBadRequest {
		t.Fatalf("with no address set: %d %s", code, body)
	}
	p.action(`{"action":"git_mirror","args":{"name":"notes","url":"https://github.com/me/notes","mode":"off"}}`)
	there := strings.TrimSuffix(p.s.git.GitHubBase, "/") + "/me/notes"

	// GitHub moves ahead on main and gains a branch and a tag.
	hub := filepath.Join(t.TempDir(), "hub")
	runGit(t, p.work, "push", "-q", there, "HEAD:main")
	runGit(t, t.TempDir(), "clone", "-q", "-b", "main", there, hub)
	writeFile(t, hub+"/b.txt", "merged on GitHub")
	runGit(t, hub, "add", "-A")
	runGit(t, hub, "commit", "-q", "-m", "A pull request merged there")
	runGit(t, hub, "tag", "v2")
	runGit(t, hub, "push", "-q", "origin", "main", "main:feature", "v2")
	ahead := runGit(t, hub, "rev-parse", "HEAD")
	code, body := pull()
	if code != http.StatusOK || !strings.Contains(body, "Brought in 2 branches and 1 tag of notes from GitHub: feature, main, tag v2") {
		t.Fatalf("pull: %d %s", code, body)
	}
	refs, _ := p.s.git.Refs(t.Context(), "notes")
	if refs["refs/heads/main"] != ahead || refs["refs/heads/feature"] != ahead || refs["refs/tags/v2"] != ahead {
		t.Fatalf("after the pull: %v", refs)
	}
	if code, body := pull(); code != http.StatusOK || !strings.Contains(body, "nothing for notes") {
		t.Fatalf("a second pull: %d %s", code, body)
	}

	// Where the two have parted ways, or this server is ahead, nothing
	// here changes.
	runGit(t, p.work, "pull", "-q", "--ff-only", "origin", "main")
	p.push("main", map[string]string{"c.txt": "only here"})
	here := runGit(t, p.work, "rev-parse", "HEAD")
	if code, body := pull(); code != http.StatusOK || !strings.Contains(body, "nothing for notes") {
		t.Fatalf("a pull when ahead: %d %s", code, body)
	}
	writeFile(t, hub+"/d.txt", "only there")
	runGit(t, hub, "add", "-A")
	runGit(t, hub, "commit", "-q", "-m", "Another way")
	runGit(t, hub, "tag", "-f", "v2")
	runGit(t, hub, "push", "-q", "-f", "origin", "main", "v2")
	code, body = pull()
	if code != http.StatusOK || !strings.Contains(body, "Left alone, because they differ here: main, tag v2") {
		t.Fatalf("a pull after parting ways: %d %s", code, body)
	}
	refs, _ = p.s.git.Refs(t.Context(), "notes")
	if refs["refs/heads/main"] != here || refs["refs/tags/v2"] != ahead {
		t.Fatalf("something here was overwritten: %v", refs)
	}
	// Nothing of the comparison is left for clients to see.
	if out := runGit(t, p.work, "ls-remote", "origin"); strings.Contains(out, "refs/cirrus") {
		t.Errorf("ls-remote shows %s", out)
	}
}
