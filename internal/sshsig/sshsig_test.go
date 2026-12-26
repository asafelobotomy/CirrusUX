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

func TestSignAndVerify(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(bytes.NewReader(bytes.Repeat([]byte{7}, 64)))
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("{\"repo\":\"notes\"}\n")
	sig := Sign(key, "cirrusux-build", msg)
	if err := Verify(pub, "cirrusux-build", msg, sig); err != nil {
		t.Fatal(err)
	}
	if Verify(pub, "another", msg, sig) == nil {
		t.Error("another namespace verified")
	}
	if Verify(pub, "cirrusux-build", []byte("changed"), sig) == nil {
		t.Error("a changed message verified")
	}
	other, _, _ := ed25519.GenerateKey(bytes.NewReader(bytes.Repeat([]byte{9}, 64)))
	if Verify(other, "cirrusux-build", msg, sig) == nil {
		t.Error("another key verified")
	}
	if Verify(pub, "cirrusux-build", msg, []byte("-----BEGIN SSH SIGNATURE-----\nAAAA\n-----END SSH SIGNATURE-----\n")) == nil {
		t.Error("a cut-off signature verified")
	}
	if !strings.HasPrefix(PublicKey(pub), "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI") {
		t.Errorf("public key line: %s", PublicKey(pub))
	}
}

// OpenSSH itself accepts what Sign makes, where it is installed.
func TestSshKeygenAccepts(t *testing.T) {
	keygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("no ssh-keygen here")
	}
	pub, key, _ := ed25519.GenerateKey(nil)
	msg := []byte("what was built\n")
	dir := t.TempDir()
	write := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	signers := write("allowed_signers", []byte("builds@example namespaces=\"cirrusux-build\" "+PublicKey(pub)+"\n"))
	sig := write("msg.sig", Sign(key, "cirrusux-build", msg))
	cmd := exec.Command(keygen, "-Y", "verify", "-f", signers, "-I", "builds@example", "-n", "cirrusux-build", "-s", sig)
	cmd.Stdin = bytes.NewReader(msg)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v\n%s", err, out)
	}
	cmd = exec.Command(keygen, "-Y", "verify", "-f", signers, "-I", "builds@example", "-n", "cirrusux-build", "-s", sig)
	cmd.Stdin = strings.NewReader("something else\n")
	if err := cmd.Run(); err == nil {
		t.Error("ssh-keygen accepted a changed message")
	}
}
