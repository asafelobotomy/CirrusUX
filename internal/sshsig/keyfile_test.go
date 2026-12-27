package sshsig

import (
	"crypto/ed25519"
	"os"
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
