package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"cirrusux/internal/access"
)

// A new account never takes a number that still owns a removed account's
// kept home folder.
func TestNewAccountUID(t *testing.T) {
	me := os.Getuid()
	if me < 1000 || me >= 60000 {
		t.Skip("needs to run as an ordinary account to own folders with a person's number")
	}
	home := t.TempDir()
	for _, d := range []string{"alice", "gone"} {
		if err := os.Mkdir(filepath.Join(home, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	line := func(name string, uid int) string {
		return name + ":x:" + strconv.Itoa(uid) + ":" + strconv.Itoa(uid) + "::/home/" + name + ":/bin/bash\n"
	}
	// "gone" was removed: its folder is still owned by its old number.
	passwd := "root:x:0:0::/root:/bin/bash\nnobody:x:65534:65534::/nonexistent:/usr/sbin/nologin\n" + line("bob", me-1)
	if got := newAccountUID(passwd, home, "carol"); got != me+1 {
		t.Errorf("a new name: %d, want %d (past the kept folders' owner)", got, me+1)
	}
	if got := newAccountUID(passwd, home, "gone"); got != me {
		t.Errorf("the same name again: %d, want its old number %d", got, me)
	}
	// The old number has since been given to someone else.
	if got := newAccountUID(passwd+line("dave", me), home, "gone"); got != me+1 {
		t.Errorf("old number taken: %d, want %d", got, me+1)
	}
	if got := newAccountUID(passwd, filepath.Join(home, "missing"), "carol"); got != 0 {
		t.Errorf("no /home to read: %d, want 0 (useradd chooses)", got)
	}
}

// An account made again under a removed one's name gets its old keys back,
// so the panel mustn't say that nobody can log in.
func TestKeptKeys(t *testing.T) {
	home := t.TempDir()
	for name, text := range map[string]string{"back": "ssh-ed25519 AAAA back\n", "empty": ""} {
		if err := os.MkdirAll(filepath.Join(home, name, ".ssh"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, name, ".ssh", "authorized_keys"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string]bool{"back": true, "empty": false, "new": false} {
		if got := keptKeys(home, name); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	if s := createdNote(true); strings.Contains(s, "nobody can log in") {
		t.Errorf("kept keys can log in: %q", s)
	}
}

func TestKeysFileRefusal(t *testing.T) {
	for _, ok := range []string{"", ".ssh/authorized_keys", ".ssh/authorized_keys .ssh/authorized_keys2"} {
		if err := keysFileRefusal(access.SSH{KeysFile: ok}); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	err := keysFileRefusal(access.SSH{KeysFile: "/etc/ssh/keys/%u"})
	if err == nil || !strings.Contains(err.Error(), "/etc/ssh/keys/%u") {
		t.Errorf("a keys file elsewhere: %v", err)
	}
}
