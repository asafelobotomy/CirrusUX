package githost

import (
	"crypto/ed25519"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/sshsig"
)

func aurFilesOf(ver string) map[string][]byte {
	return map[string][]byte{
		"PKGBUILD": []byte("pkgname=notes\npkgver=" + ver + "\npkgrel=1\n"),
		".SRCINFO": []byte("pkgbase = notes\n\tpkgver = " + ver + "\n\tpkgrel = 1\n\npkgname = notes\n"),
	}
}

func code(err error) Code {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// standInAur is a folder that answers for the AUR, with an empty
// repository for notes.
func standInAur(t *testing.T, h *Host) string {
	t.Helper()
	dir := t.TempDir() + "/"
	gitIn(t, dir, "init", "-q", "--bare", "notes.git")
	h.Stand = map[string]string{aurRead: dir, aurWrite: dir}
	return dir + "notes.git"
}

func submitAur(t *testing.T, h *Host, files map[string][]byte, key ed25519.PrivateKey) (commit string, err error) {
	t.Helper()
	err = h.Aur(ctx, "notes", files, func(w *AurWork) error {
		var err error
		commit, err = w.Push(ctx, Author{"Ann", "ann@example.com"}, "Update to it", key)
		return err
	})
	return commit, err
}

func TestAurCompareAndPush(t *testing.T) {
	h := newHost(t)
	repo := standInAur(t, h)
	_, key, _ := ed25519.GenerateKey(nil)
	// A new package: everything is added, on a first commit.
	if err := h.Aur(ctx, "notes", aurFilesOf("1.0"), func(w *AurWork) error {
		files, cut, err := w.Diff(ctx)
		now, ierr := w.Info(ctx)
		if err != nil || ierr != nil || cut || now != nil || w.Base != "" || w.Same || len(files) != 2 || files[0].Change != "added" {
			t.Errorf("new: %+v %v %v %v", files, err, ierr, w)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	first, err := submitAur(t, h, aurFilesOf("1.0"), key)
	if err != nil || gitIn(t, repo, "rev-parse", "master") != first || gitIn(t, repo, "log", "-1", "--format=%an %ae %P", "master") != "Ann ann@example.com" {
		t.Fatalf("first push: %s %v", first, err)
	}
	// The next version is one commit on top, and a file left out goes.
	next := aurFilesOf("1.1")
	next["notes.install"] = []byte("x\n")
	if err := h.Aur(ctx, "notes", next, func(w *AurWork) error {
		files, _, err := w.Diff(ctx)
		now, _ := w.Info(ctx)
		if err != nil || now == nil || now.Version() != "1.0-1" || w.Base != first || len(files) != 3 || files[0].Added != 1 || files[0].Removed != 1 {
			t.Errorf("next: %+v %v %v", files, now, err)
		}
		// Someone else is faster: nothing of theirs is lost.
		theirs, err := submitAur(t, h, aurFilesOf("1.0.1"), key)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Push(ctx, Author{"Ann", "ann@example.com"}, "x", key); code(err) != CodeAurMoved {
			t.Errorf("a push over another's: %v", err)
		}
		if got := gitIn(t, repo, "rev-parse", "master"); got != theirs {
			t.Errorf("master is %s, want %s", got, theirs)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := submitAur(t, h, next, key); err != nil {
		t.Fatal(err)
	}
	if err := h.Aur(ctx, "notes", next, func(w *AurWork) error {
		if !w.Same {
			t.Error("the same files count as a change")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if n := gitIn(t, repo, "rev-list", "--count", "master"); n != "3" {
		t.Errorf("%s commits, want 3", n)
	}
	if left, _ := filepath.Glob(filepath.Join(h.Dir, ".tmp-*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestAurRefusals(t *testing.T) {
	h := newHost(t)
	h.NoSandbox() // or the stand-in's hook, run by the same git, couldn't start
	repo := standInAur(t, h)
	hook := func(says string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "hooks", "update"), []byte("#!/bin/sh\necho '"+says+"' >&2\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for says, want := range map[string]Code{
		"error: missing .SRCINFO":                                   CodeAurRefused,
		"The AUR is down due to maintenance. We will be back soon.": CodeAurReach,
		"error: permission denied: notes":                           CodeAurDenied,
	} {
		hook(says)
		_, err := submitAur(t, h, aurFilesOf("1.0"), nil)
		if code(err) != want {
			t.Errorf("%q: %v, want %s", says, err, want)
		}
		if want == CodeAurRefused && !strings.Contains(err.Error(), "missing .SRCINFO") {
			t.Errorf("its own words are lost: %v", err)
		}
	}
	for words, want := range map[string]Code{
		"aur@aur.archlinux.org: Permission denied (publickey).":                  CodeAurDenied,
		"Host key verification failed.":                                          CodeAurHostKey,
		"ssh: connect to host aur.archlinux.org port 22: Connection timed out":   CodeAurReach,
		"fatal: unable to access 'x': The requested URL returned error: 502":     CodeAurReach,
		"fatal: unable to access 'x': Could not resolve host: aur.archlinux.org": CodeAurReach,
	} {
		e := Errf(CodeGit, "git failed")
		e.stderr = words
		if got := aurError(e, "notes"); code(got) != want {
			t.Errorf("%q: %v, want %s", words, got, want)
		}
	}
	if err := h.Aur(ctx, "../notes", nil, nil); code(err) != CodeAurFiles {
		t.Errorf("a bad name: %v", err)
	}
}

func TestAurPackagesOfARelease(t *testing.T) {
	h := newHost(t)
	if err := h.Create(ctx, "notes", ""); err != nil {
		t.Fatal(err)
	}
	sha := commitFiles(t, h, "notes", map[string]string{"a": "1"}, "one")
	r, err := h.AddRelease("notes", Release{Tag: "v1.0", Commit: sha, Title: "v1.0"})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := h.AddAurPackage("notes", r.ID, "notes", aurFilesOf("1.0")); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, err := h.AddAurPackage("notes", r.ID, "notes", aurFilesOf("9.0")); ok || err != nil {
		t.Errorf("a package was replaced: %v %v", ok, err)
	}
	for name, files := range map[string]map[string][]byte{"../x": aurFilesOf("1"), "empty": {}} {
		if _, err := h.AddAurPackage("notes", r.ID, name, files); code(err) != CodeAurFiles {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := h.AurSubmitted("notes", r.ID, "notes", "ann", "abc"); err != nil {
		t.Fatal(err)
	}
	files, err := h.AurFiles("notes", r.ID, "notes")
	r, _ = h.Release("notes", r.ID)
	if err != nil || !strings.Contains(string(files["PKGBUILD"]), "pkgver=1.0\n") || len(r.Aur) != 1 || r.Aur[0].Version != "1.0-1" || r.Aur[0].Submitted == nil || r.Aur[0].Commit != "abc" {
		t.Errorf("%+v %v", r.Aur, err)
	}
	if _, err := h.AurFiles("notes", r.ID, "other"); code(err) != CodeNoAur {
		t.Errorf("another package: %v", err)
	}
}

// TestAurOverSSH pushes through a real sshd that stands in for the AUR:
// it needs a machine where aur.archlinux.org is this one, an account aur
// and /srv/aur/notes.git. scripts/test-aur-ssh.sh has one.
func TestAurOverSSH(t *testing.T) {
	hostKey := os.Getenv("CIRRUS_TEST_AUR_HOST_KEY")
	if hostKey == "" {
		t.Skip("no stand-in sshd here")
	}
	h := newHost(t)
	if ok, why := h.Sandboxed(); !ok {
		t.Fatalf("no sandbox: %s", why)
	}
	h.Stand = map[string]string{aurRead: "/srv/aur/"}
	real := aurHostKey
	defer func() { aurHostKey = real }()
	pub, key, _ := ed25519.GenerateKey(nil)
	// The AUR's true host key isn't this sshd's: nothing may be sent.
	if _, err := submitAur(t, h, aurFilesOf("1.0"), key); code(err) != CodeAurHostKey {
		t.Fatalf("another host key: %v", err)
	}
	aurHostKey = hostKey
	if _, err := submitAur(t, h, aurFilesOf("1.0"), key); code(err) != CodeAurDenied {
		t.Fatalf("an unknown key: %v", err)
	}
	if err := os.WriteFile(os.Getenv("CIRRUS_TEST_AUR_KEYS"), []byte(sshsig.PublicKey(pub)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	commit, err := submitAur(t, h, aurFilesOf("1.0"), key)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-c", "safe.directory=*", "-C", "/srv/aur/notes.git", "rev-parse", "master").Output(); err != nil || strings.TrimSpace(string(out)) != commit {
		t.Fatalf("master is %s, want %s: %v", out, commit, err)
	}
}
