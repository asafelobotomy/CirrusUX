package githost

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/confine"
)

func sandboxed(t *testing.T) *Host {
	t.Helper()
	h := newHost(t)
	if !confine.Supported() {
		t.Skip("no Landlock here")
	}
	if ok, why := h.Sandboxed(); !ok {
		t.Fatal("not sandboxed:", why)
	}
	return h
}

// takenOver puts a script in git's place: what an attacker could do if a
// pushed file took git over while it was reading it.
func takenOver(t *testing.T, h *Host, script string) {
	t.Helper()
	evil := filepath.Join(t.TempDir(), "git")
	if err := os.WriteFile(evil, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	h.git, h.programs = evil, append(h.programs, evil)
}

func TestTakenOverGitReachesOneRepository(t *testing.T) {
	h := sandboxed(t)
	mustCreate(t, h, "bad")
	mustCreate(t, h, "good")
	token := filepath.Join(filepath.Dir(h.Dir), "git-tokens.json")
	if err := os.WriteFile(token, []byte("the panel's keys"), 0o600); err != nil {
		t.Fatal(err)
	}
	takenOver(t, h, `
try() { if (eval "$2") >/dev/null 2>&1; then echo "$1"; fi; }
try read-panel    'cat "`+token+`"'
try read-other    'cat "`+h.path("good")+`/HEAD"'
try write-other   'echo x > "`+h.path("good")+`/x"'
try write-hooks   'echo x > "`+h.home+`/hooks/pre-receive"'
try write-top     'echo x > "`+h.Dir+`/x"'
try read-own      'cat HEAD'
try write-own     'echo x > planted && chmod 755 planted'
try run-planted   './planted'
try link-out      'ln -s "`+token+`" cirrus-todo.json'
`)
	for _, c := range []struct{ cmd, want string }{
		{"cat-file", "read-own"},
		{"gc", "read-own write-own"},
	} {
		out, err := h.run(ctx, h.path("bad"), 4096, c.cmd)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(strings.Fields(string(out)), " "); got != c.want {
			t.Errorf("git %s could: %s; want only: %s", c.cmd, got, c.want)
		}
	}
}

// A served request is held to its repository, and only a push may write.
func TestServeBox(t *testing.T) {
	h := &Host{Dir: "/r"}
	for path, want := range map[string]string{
		"/a.git/info/refs":        "read",
		"/a.git/git-upload-pack":  "read",
		"/a.git/git-receive-pack": "write",
		"/../x.git/info/refs":     "none",
	} {
		b, got := h.serveBox([]string{"X=1", "PATH_INFO=" + path}), "none"
		switch {
		case len(b.read) == 1 && b.read[0] == "/r/a.git" && b.write == nil:
			got = "read"
		case len(b.write) == 1 && b.write[0] == "/r/a.git" && b.read == nil:
			got = "write"
		}
		if got != want || b.ports != nil {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
}

func TestSubcommand(t *testing.T) {
	for want, args := range map[string][]string{
		"show": {"-c", "core.quotePath=false", "show", "x"}, "log": {"--literal-pathspecs", "log"}, "": {"--exec-path"},
	} {
		if got := subcommand(args); got != want {
			t.Errorf("%v: %q", args, got)
		}
	}
}

// Switched off, git runs as it did before.
func TestNoSandbox(t *testing.T) {
	h := newHost(t)
	h.NoSandbox()
	mustCreate(t, h, "notes")
	var out bytes.Buffer
	if ok, why := h.Sandboxed(); ok || why == "" {
		t.Error("still sandboxed")
	}
	if err := h.runIn(ctx, h.path("notes"), &out, "rev-parse", "--is-bare-repository"); err != nil || strings.TrimSpace(out.String()) != "true" {
		t.Error(out.String(), err)
	}
}
