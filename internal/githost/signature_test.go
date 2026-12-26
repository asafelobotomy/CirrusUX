package githost

import (
	"crypto/ed25519"
	"strings"
	"testing"

	"cirrusux/internal/sshsig"
)

func TestCheckSignature(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	other, _, _ := ed25519.GenerateKey(nil)
	plain := "tree 4b825dc642cb6eb9a060e54bf8d69288fbee4904\nauthor Me <me@example.com> 1700000000 +0000\ncommitter Me <me@example.com> 1700000000 +0000\n\nFirst\n"
	sig := strings.TrimRight(string(sshsig.Sign(key, "git", []byte(plain))), "\n")
	head, body, _ := strings.Cut(plain, "\n\n")
	commit := head + "\ngpgsig " + strings.ReplaceAll(sig, "\n", "\n ") + "\n\n" + body
	for _, c := range []struct {
		what, raw string
		keys      []ed25519.PublicKey
		want      string
	}{
		{"a listed key", commit, []ed25519.PublicKey{other, pub}, SigVerified},
		{"no key listed", commit, nil, SigUnknown},
		{"another key listed", commit, []ed25519.PublicKey{other}, SigUnknown},
		{"changed after signing", strings.Replace(commit, "First", "Second", 1), []ed25519.PublicKey{pub}, SigBad},
		{"a GPG signature", head + "\ngpgsig -----BEGIN PGP SIGNATURE-----\n \n abc\n -----END PGP SIGNATURE-----\n\n" + body, []ed25519.PublicKey{pub}, SigUnchecked},
	} {
		got := checkSignature([]byte(c.raw), c.keys)
		if got == nil || got.State != c.want {
			t.Errorf("%s: %+v, want %s", c.what, got, c.want)
		}
	}
	if got := checkSignature([]byte(plain), []ed25519.PublicKey{pub}); got != nil {
		t.Errorf("an unsigned commit: %+v", got)
	}
	// A tag carries its signature after the message.
	tag := "object 4b825dc642cb6eb9a060e54bf8d69288fbee4904\ntype commit\ntag v1\ntagger Me <me@example.com> 1700000000 +0000\n\nOne\n"
	signedTag := tag + string(sshsig.Sign(key, "git", []byte(tag)))
	if got := checkSignature([]byte(signedTag), []ed25519.PublicKey{pub}); got == nil || got.State != SigVerified || got.Key != sshsig.Fingerprint(pub) {
		t.Errorf("a signed tag: %+v", got)
	}
	// The key reads back from the line a person pastes.
	if back, err := sshsig.ParsePublicKey(sshsig.PublicKey(pub) + " me@laptop"); err != nil || !back.Equal(pub) {
		t.Errorf("parsing the key line: %v", err)
	}
	if _, err := sshsig.ParsePublicKey("ssh-rsa AAAA"); err == nil {
		t.Error("an RSA key was taken")
	}
}
