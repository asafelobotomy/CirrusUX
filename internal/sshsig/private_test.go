package sshsig

import (
	"bytes"
	"crypto/ed25519"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivateKey(t *testing.T) {
	key, err := NewPrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	text := MarshalPrivateKey(key, "a comment")
	if got, err := ParsePrivateKey(text); err != nil || !got.Equal(key) {
		t.Fatalf("read back: %v", err)
	}
	for _, bad := range [][]byte{nil, []byte("x"), bytes.Replace(text, []byte("OPENSSH"), []byte("RSA"), 2), text[:len(text)/2]} {
		if _, err := ParsePrivateKey(bad); err == nil {
			t.Errorf("read %q", bad)
		}
	}

	gen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("no ssh-keygen")
	}
	// ssh-keygen reads ours,
	file := filepath.Join(t.TempDir(), "k")
	if err := os.WriteFile(file, text, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(gen, "-y", "-f", file).CombinedOutput()
	if err != nil || !strings.HasPrefix(string(out), PublicKey(key.Public().(ed25519.PublicKey))) {
		t.Errorf("ssh-keygen: %v %s", err, out)
	}
	// and we read its own; one with a passphrase is refused.
	for i, pass := range []string{"", "secret"} {
		file := filepath.Join(t.TempDir(), "k")
		if out, err := exec.Command(gen, "-q", "-t", "ed25519", "-N", pass, "-f", file).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		text, _ := os.ReadFile(file)
		pub, _ := os.ReadFile(file + ".pub")
		got, err := ParsePrivateKey(text)
		if i == 1 {
			if err == nil {
				t.Error("read a key with a passphrase")
			}
			continue
		}
		if err != nil || !strings.HasPrefix(string(pub), PublicKey(got.Public().(ed25519.PublicKey))) {
			t.Errorf("ssh-keygen's: %v", err)
		}
	}
}
