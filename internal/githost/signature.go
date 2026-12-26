package githost

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"strings"

	"cirrusux/internal/sshsig"
)

// Whether a commit or an annotated tag is signed, and by whom. The
// gateway checks SSH signatures made with Ed25519 keys itself, against
// the keys the owner listed. Other kinds (GPG, other SSH keys) are named
// but not checked: that would need their programs and keyrings here.

const (
	SigVerified  = "verified"  // signed by a listed key, and the signature holds
	SigUnknown   = "unknown"   // signed with a key that isn't listed
	SigBad       = "bad"       // names a listed key, but doesn't hold
	SigUnchecked = "unchecked" // a kind this server doesn't check
)

// Signature is what was found. A nil one is no signature at all.
type Signature struct {
	State string `json:"state"`
	// Kind: "ssh" or "gpg".
	Kind string `json:"kind"`
	// Key is the signing key's fingerprint, when it can be read.
	Key string `json:"key,omitempty"`
}

// Signature checks the commit or tag object id against keys.
func (h *Host) Signature(ctx context.Context, name, id string, keys []ed25519.PublicKey) (*Signature, error) {
	if err := validCommit(id); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, browseTimeout)
	defer cancel()
	w := &capWriter{n: 1 << 20}
	if err := h.exec(ctx, h.path(name), w, nil, "cat-file", "-p", "--end-of-options", id); err != nil {
		return nil, err
	}
	if w.over {
		return nil, nil
	}
	return checkSignature(w.buf.Bytes(), keys), nil
}

// checkSignature reads a raw commit or tag. A commit keeps its signature
// in a gpgsig header; a tag has it after its message.
func checkSignature(raw []byte, keys []ed25519.PublicKey) *Signature {
	signed, sig := splitSigned(raw)
	switch {
	case sig == nil:
		return nil
	case !bytes.HasPrefix(sig, []byte("-----BEGIN SSH SIGNATURE-----")):
		return &Signature{State: SigUnchecked, Kind: "gpg"}
	}
	by, ok := sshsig.Signer(sig)
	if !ok {
		return &Signature{State: SigUnchecked, Kind: "ssh"}
	}
	out := &Signature{State: SigUnknown, Kind: "ssh", Key: sshsig.Fingerprint(by)}
	for _, k := range keys {
		if !k.Equal(by) {
			continue
		}
		out.State = SigBad
		if sshsig.Verify(k, "git", signed, sig) == nil {
			out.State = SigVerified
		}
	}
	return out
}

// splitSigned is what was signed and the signature, or a nil signature.
func splitSigned(raw []byte) (signed, sig []byte) {
	head, body, _ := bytes.Cut(raw, []byte("\n\n"))
	if !bytes.HasPrefix(raw, []byte("object ")) {
		// A commit: the gpgsig header and the lines that carry it on,
		// each starting with a space, are taken out of what was signed.
		var kept, got []string
		in := false
		for _, line := range strings.Split(string(head), "\n") {
			switch {
			case strings.HasPrefix(line, "gpgsig "):
				in, got = true, append(got, strings.TrimPrefix(line, "gpgsig "))
			case in && strings.HasPrefix(line, " "):
				got = append(got, line[1:])
			default:
				in, kept = false, append(kept, line)
			}
		}
		if got == nil {
			return nil, nil
		}
		return []byte(strings.Join(kept, "\n") + "\n\n" + string(body)), []byte(strings.Join(got, "\n") + "\n")
	}
	// A tag: everything up to the signature's first line was signed.
	for _, begin := range []string{"-----BEGIN SSH SIGNATURE-----", "-----BEGIN PGP SIGNATURE-----"} {
		if i := bytes.LastIndex(raw, []byte("\n"+begin)); i >= 0 {
			return raw[:i+1], raw[i+1:]
		}
	}
	return nil, nil
}
