package sshsig

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/pem"
	"errors"
)

// An Ed25519 private key in OpenSSH's own form (PROTOCOL.key), without a
// passphrase, as `ssh-keygen -N ""` writes it. Made and read here so that a
// key never has to be a file.

const (
	privateType  = "OPENSSH PRIVATE KEY"
	privateMagic = "openssh-key-v1\x00"
)

var errPrivate = errors.New("this isn't an Ed25519 private key without a passphrase")

// NewPrivateKey makes a key.
func NewPrivateKey() (ed25519.PrivateKey, error) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	return key, err
}

// MarshalPrivateKey is the key as OpenSSH keeps it.
func MarshalPrivateKey(key ed25519.PrivateKey, comment string) []byte {
	pub := key.Public().(ed25519.PublicKey)
	check := make([]byte, 4)
	_, _ = rand.Read(check)

	var in bytes.Buffer
	in.Write(check)
	in.Write(check)
	putString(&in, []byte(keyType))
	putString(&in, pub)
	putString(&in, key)
	putString(&in, []byte(comment))
	for i := byte(1); in.Len()%8 != 0; i++ {
		in.WriteByte(i)
	}

	var b bytes.Buffer
	b.WriteString(privateMagic)
	putString(&b, []byte("none")) // cipher
	putString(&b, []byte("none")) // how its key is made
	putString(&b, nil)
	_ = binary.Write(&b, binary.BigEndian, uint32(1))
	putString(&b, keyBlob(pub))
	putString(&b, in.Bytes())
	return pem.EncodeToMemory(&pem.Block{Type: privateType, Bytes: b.Bytes()})
}

// ParsePrivateKey reads a key MarshalPrivateKey or ssh-keygen wrote.
func ParsePrivateKey(text []byte) (ed25519.PrivateKey, error) {
	blk, _ := pem.Decode(text)
	if blk == nil || blk.Type != privateType {
		return nil, errPrivate
	}
	b, ok := bytes.CutPrefix(blk.Bytes, []byte(privateMagic))
	if !ok {
		return nil, errPrivate
	}
	next := func() []byte {
		s, rest, good := cutString(b)
		ok, b = ok && good, rest
		return s
	}
	cipher, kdf, opts := next(), next(), next()
	if !ok || string(cipher) != "none" || string(kdf) != "none" || len(opts) != 0 || len(b) < 4 || binary.BigEndian.Uint32(b) != 1 {
		return nil, errPrivate
	}
	b = b[4:]
	next() // the public half
	in := next()
	if !ok || len(in) < 8 || !bytes.Equal(in[:4], in[4:8]) {
		return nil, errPrivate
	}
	b = in[8:]
	kind, pub, key := next(), next(), next()
	if !ok || string(kind) != keyType || len(key) != ed25519.PrivateKeySize || !bytes.Equal(key[32:], pub) {
		return nil, errPrivate
	}
	made := ed25519.NewKeyFromSeed(key[:ed25519.SeedSize])
	if !bytes.Equal(made, key) {
		return nil, errPrivate
	}
	return made, nil
}
