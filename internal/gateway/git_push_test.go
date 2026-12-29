package gateway

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/build"
	"cirrusux/internal/githost"
)

// tryGit runs a person's git and returns what it printed and whether it
// worked.
func tryGit(t *testing.T, dir string, args ...string) (string, bool) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+foregroundGit(t, t.TempDir()), "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com")
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// pushedRepo is a served repository with two commits on main and a clone
// of it to push from.
func pushedRepo(t *testing.T, tweak ...func(*Config)) (s *Server, work, remote string) {
	t.Helper()
	s, h := newGitServer(t, append(tweak, func(c *Config) { c.Dev = true })...)
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	if err := s.git.Create(t.Context(), "notes", ""); err != nil {
		t.Fatal(err)
	}
	work = t.TempDir()
	runGit(t, work, "init", "-q", "-b", "main")
	for _, f := range []string{"one", "two"} {
		if err := os.WriteFile(filepath.Join(work, f), []byte(f+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit(t, work, "add", "-A")
		runGit(t, work, "commit", "-q", "-m", f)
	}
	remote = srv.URL + "/git/notes.git"
	runGit(t, work, "push", "-q", remote, "main")
	return s, work, remote
}

func TestGitProtectedBranches(t *testing.T) {
	s, work, remote := pushedRepo(t)
	ctx := t.Context()
	first := runGit(t, work, "rev-parse", "main~1")
	tip := runGit(t, work, "rev-parse", "main")
	runGit(t, work, "push", "-q", remote, "main:side")

	// By default the default branch can't be rewritten, others can.
	out, ok := tryGit(t, work, "push", "--force", remote, first+":refs/heads/main")
	if ok || !strings.Contains(out, "non-fast-forward") {
		t.Fatalf("a forced push to main went through: %s", out)
	}
	if got := lastAudit(s).What; got != "Pushed to notes: main (refused, CG-201)" {
		t.Errorf("audit: %q", got)
	}
	if _, ok := tryGit(t, work, "push", "--force", remote, first+":refs/heads/side"); !ok {
		t.Fatal("a forced push to another branch was refused")
	}
	if got := lastAudit(s).What; got != "Pushed to notes: side (history rewritten)" {
		t.Errorf("audit: %q", got)
	}
	// One push that rewrites both is refused for both.
	runGit(t, work, "push", "-q", remote, tip+":refs/heads/side")
	if _, ok := tryGit(t, work, "push", "--force", remote, first+":refs/heads/main", first+":refs/heads/side"); ok {
		t.Fatal("a forced push to main and side went through")
	}
	if r, _ := s.git.Refs(ctx, "notes"); r["refs/heads/main"] != tip || r["refs/heads/side"] != tip {
		t.Fatalf("branches moved: %v", r)
	}
	// Ordinary pushes, new branches, tags and deletes still work.
	runGit(t, work, "commit", "-q", "--allow-empty", "-m", "three")
	runGit(t, work, "tag", "v1")
	runGit(t, work, "push", "-q", remote, "main", "v1", ":side")
	if got := lastAudit(s).What; got != "Pushed to notes: main, deleted branch side, new tag v1" {
		t.Errorf("audit: %q", got)
	}

	// "all" covers every branch, "off" none.
	runGit(t, work, "push", "-q", remote, "main:side")
	if old, err := s.git.SetProtect(ctx, "notes", githost.ProtectAll); err != nil || old != githost.ProtectDefault {
		t.Fatalf("set all: %q %v", old, err)
	}
	if _, ok := tryGit(t, work, "push", "--force", remote, first+":refs/heads/side"); ok {
		t.Fatal("all: a forced push to side went through")
	}
	if _, err := s.git.SetProtect(ctx, "notes", githost.ProtectOff); err != nil {
		t.Fatal(err)
	}
	if _, ok := tryGit(t, work, "push", "--force", remote, first+":refs/heads/main"); !ok {
		t.Fatal("off: a forced push to main was refused")
	}
	if info, err := s.git.Info(ctx, "notes"); err != nil || info.Protect != githost.ProtectOff {
		t.Errorf("info: %q %v", info.Protect, err)
	}
	if _, err := s.git.SetProtect(ctx, "notes", "some"); err == nil {
		t.Error("an unknown protection was taken")
	}
}

func TestGitPartialCloneAndPushOptions(t *testing.T) {
	_, work, remote := pushedRepo(t)
	clone := filepath.Join(t.TempDir(), "c")
	out, ok := tryGit(t, work, "clone", "--filter=blob:none", "--no-checkout", remote, clone)
	if !ok || strings.Contains(out, "filtering not recognized") {
		t.Fatalf("partial clone: %s", out)
	}
	runGit(t, work, "commit", "-q", "--allow-empty", "-m", "three")
	if out, ok := tryGit(t, work, "push", "-o", "ci.skip", remote, "main"); !ok {
		t.Fatalf("a push with an option was refused: %s", out)
	}
}

// A push that brings a damaged object is refused whole.
func TestGitPushChecksObjects(t *testing.T) {
	s, work, remote := pushedRepo(t)
	tree := runGit(t, work, "rev-parse", "main^{tree}")
	raw := filepath.Join(t.TempDir(), "commit")
	// A commit with no author line.
	if err := os.WriteFile(raw, []byte("tree "+tree+"\ncommitter Test <test@example.com> 1700000000 +0000\n\nbroken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bad := runGit(t, work, "hash-object", "-t", "commit", "-w", "--literally", raw)
	if out, ok := tryGit(t, work, "push", remote, bad+":refs/heads/bad"); ok {
		t.Fatalf("a damaged commit was kept: %s", out)
	}
	if r, _ := s.git.Refs(t.Context(), "notes"); r["refs/heads/bad"] != "" {
		t.Error("the damaged branch is there")
	}
}

// git push -o ci.skip starts no builds, and the Changelog says why.
func TestPushOptionSkipsBuilds(t *testing.T) {
	p := newPushRepo(t)
	p.setBuildSettings("yes", "no")
	p.push("main", map[string]string{build.File: testPipeline})
	waitFor(t, "the first push's build", func() bool { return len(p.builds()) == 1 })
	runGit(t, p.work, "commit", "-q", "--allow-empty", "-m", "docs only")
	runGit(t, p.work, "push", "-q", "-o", "ci.skip", "origin", "HEAD:main")
	waitFor(t, "the skip in the Changelog", func() bool {
		return strings.Contains(lastAudit(p.s).What, "as the push asked (ci.skip)")
	})
	if n := len(p.builds()); n != 1 {
		t.Fatalf("%d builds after a push that asked for none", n)
	}
}

// A branch or tag called HEAD can't be pushed: git's server side would
// keep it, and no clone could check it out. One that is already there
// can be deleted by a push.
func TestGitPushRefusesHEADAsAName(t *testing.T) {
	s, work, remote := pushedRepo(t)
	main := runGit(t, work, "rev-parse", "main")
	for _, ref := range []string{"refs/heads/HEAD", "refs/tags/HEAD"} {
		out, ok := tryGit(t, work, "push", remote, "main:"+ref)
		if ok || !strings.Contains(out, "git keeps the name HEAD for itself") || !strings.Contains(out, "CG-207") {
			t.Fatalf("pushing %s: %s", ref, out)
		}
	}
	if got := lastAudit(s).What; got != "Pushed to notes: tag HEAD (refused, CG-207)" {
		t.Errorf("audit: %q", got)
	}
	runGit(t, work, "commit", "-q", "--allow-empty", "-m", "three")
	if out, ok := tryGit(t, work, "push", remote, "main", "main:refs/heads/HEAD"); ok || !strings.Contains(out, "the same push makes a branch or tag called HEAD") {
		t.Fatalf("with main: %s", out)
	}
	if r, _ := s.git.Refs(t.Context(), "notes"); len(r) != 1 || r["refs/heads/main"] != main {
		t.Fatalf("after refused pushes: %v", r)
	}
	runGit(t, filepath.Join(s.cfg.GitDir, "notes.git"), "update-ref", "refs/heads/HEAD", main)
	if out, ok := tryGit(t, work, "push", remote, ":refs/heads/HEAD"); !ok {
		t.Fatalf("deleting an old HEAD branch: %s", out)
	}
}
