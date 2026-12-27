package sshsig

import (
	"crypto/ed25519"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHandOver(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(nil)
	path, err := HandOver(t.Context(), t.TempDir(), key)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeNamedPipe == 0 || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the key isn't in a pipe: %v %v", fi, err)
	}
	for range 3 {
		if raw, err := os.ReadFile(path); err != nil || !strings.HasPrefix(string(raw), "-----BEGIN OPENSSH PRIVATE KEY-----\n") {
			t.Fatalf("%q %v", raw, err)
		}
	}
}

// OpenSSH itself reads the key, where it is installed.
func TestSshKeygenReadsTheKey(t *testing.T) {
	keygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("no ssh-keygen here")
	}
	pub, key, _ := ed25519.GenerateKey(nil)
	path := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(path, keyFile(key), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(keygen, "-y", "-f", path).Output(); err != nil || !strings.HasPrefix(string(out), PublicKey(pub)) {
		t.Fatalf("ssh-keygen reads it as %s, %v", out, err)
	}
}
