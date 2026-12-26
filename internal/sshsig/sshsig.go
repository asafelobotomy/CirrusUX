// Package sshsig signs a message the way `ssh-keygen -Y sign` does, with
// an Ed25519 key, so `ssh-keygen -Y verify` checks it (OpenSSH's
// PROTOCOL.sshsig). Only what CirrusUX needs: Ed25519 and SHA-512.
package sshsig

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strings"
)

const (
	magic   = "SSHSIG"
	keyType = "ssh-ed25519"
	hashAlg = "sha512"
	begin   = "-----BEGIN SSH SIGNATURE-----"
	end     = "-----END SSH SIGNATURE-----"
)

func putString(b *bytes.Buffer, s []byte) {
	_ = binary.Write(b, binary.BigEndian, uint32(len(s)))
	b.Write(s)
}

func keyBlob(pub ed25519.PublicKey) []byte {
	var b bytes.Buffer
	putString(&b, []byte(keyType))
	putString(&b, pub)
	return b.Bytes()
}

// signed is what the key signs: the namespace and the message's hash.
func signed(namespace string, msg []byte) []byte {
	sum := sha512.Sum512(msg)
	var b bytes.Buffer
	b.WriteString(magic)
	putString(&b, []byte(namespace))
	putString(&b, nil)
	putString(&b, []byte(hashAlg))
	putString(&b, sum[:])
	return b.Bytes()
}

// Sign returns the armoured signature of msg under namespace.
func Sign(key ed25519.PrivateKey, namespace string, msg []byte) []byte {
	var sig bytes.Buffer
	putString(&sig, []byte(keyType))
	putString(&sig, ed25519.Sign(key, signed(namespace, msg)))

	var b bytes.Buffer
	b.WriteString(magic)
	_ = binary.Write(&b, binary.BigEndian, uint32(1))
	putString(&b, keyBlob(key.Public().(ed25519.PublicKey)))
	putString(&b, []byte(namespace))
	putString(&b, nil)
	putString(&b, []byte(hashAlg))
	putString(&b, sig.Bytes())

	enc := base64.StdEncoding.EncodeToString(b.Bytes())
	var out strings.Builder
	out.WriteString(begin + "\n")
	for len(enc) > 70 {
		out.WriteString(enc[:70] + "\n")
		enc = enc[70:]
	}
	out.WriteString(enc + "\n" + end + "\n")
	return []byte(out.String())
}

// PublicKey is the key as one authorized_keys line, without a comment.
func PublicKey(pub ed25519.PublicKey) string {
	return keyType + " " + base64.StdEncoding.EncodeToString(keyBlob(pub))
}

// Verify checks an armoured signature of msg under namespace against pub.
func Verify(pub ed25519.PublicKey, namespace string, msg, armoured []byte) error {
	bad := errors.New("not a signature of this by that key")
	text := strings.TrimSpace(string(armoured))
	text, ok := strings.CutPrefix(text, begin)
	if !ok {
		return bad
	}
	text, ok = strings.CutSuffix(text, end)
	if !ok {
		return bad
	}
	raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
	if err != nil || !bytes.HasPrefix(raw, []byte(magic)) || len(raw) < 10 || binary.BigEndian.Uint32(raw[6:10]) != 1 {
		return bad
	}
	rest := raw[10:]
	next := func() []byte {
		if len(rest) < 4 {
			rest = nil
			return nil
		}
		n := binary.BigEndian.Uint32(rest)
		if uint64(n) > uint64(len(rest)-4) {
			rest = nil
			return nil
		}
		v := rest[4 : 4+n]
		rest = rest[4+n:]
		return v
	}
	key, ns, _, alg, sig := next(), next(), next(), next(), next()
	if !bytes.Equal(key, keyBlob(pub)) || string(ns) != namespace || string(alg) != hashAlg {
		return bad
	}
	rest = sig
	if string(next()) != keyType || !ed25519.Verify(pub, signed(namespace, msg), next()) {
		return bad
	}
	return nil
}
