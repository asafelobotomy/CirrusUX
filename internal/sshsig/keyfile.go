package sshsig

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/pem"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// keyFile is a private key as OpenSSH keeps one in a file such as
// ~/.ssh/id_ed25519, without a passphrase (OpenSSH's PROTOCOL.key).
func keyFile(key ed25519.PrivateKey) []byte {
	pub := key.Public().(ed25519.PublicKey)
	var check [4]byte
	_, _ = rand.Read(check[:]) // the same twice, so that a wrong passphrase shows
	var priv bytes.Buffer
	priv.Write(check[:])
	priv.Write(check[:])
	putString(&priv, []byte(keyType))
	putString(&priv, pub)
	putString(&priv, key)
	putString(&priv, nil) // no comment
	for n := byte(1); priv.Len()%8 != 0; n++ {
		priv.WriteByte(n)
	}
	var b bytes.Buffer
	b.WriteString("openssh-key-v1\x00")
	putString(&b, []byte("none")) // cipher
	putString(&b, []byte("none")) // and how a passphrase becomes its key
	putString(&b, nil)
	_ = binary.Write(&b, binary.BigEndian, uint32(1))
	putString(&b, keyBlob(pub))
	putString(&b, priv.Bytes())
	return pem.EncodeToMemory(&pem.Block{Type: "OPENSSH PRIVATE KEY", Bytes: b.Bytes()})
}

// HandOver gives key to one ssh, whose -i is the path it returns, a pipe
// in dir: ssh reads the key from this process's memory, and nothing of it
// is ever on a disk. It is for an ssh that runs where it can't reach an
// agent's socket. The offer ends with ctx.
func HandOver(ctx context.Context, dir string, key ed25519.PrivateKey) (string, error) {
	path := filepath.Join(dir, "ssh-key")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		return "", err
	}
	go func() {
		// ssh opens it more than once: for the public half, then to sign.
		for ctx.Err() == nil {
			// Fails until the other end is open. The key fits in the pipe.
			if f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
				_, _ = f.Write(keyFile(key))
				_ = f.Close()
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	return path, nil
}
