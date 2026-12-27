package sshsig

import (
	"context"
	"crypto/ed25519"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// HandOver gives key to one ssh, whose -i is the path it returns, a pipe
// in dir: ssh reads the key from this process's memory, and nothing of it
// is ever on a disk. It is for an ssh that runs where it can't reach an
// agent's socket. The offer ends with ctx.
func HandOver(ctx context.Context, dir string, key ed25519.PrivateKey) (string, error) {
	path := filepath.Join(dir, "ssh-key")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		return "", err
	}
	text := MarshalPrivateKey(key, "")
	go func() {
		// ssh opens it more than once: for the public half, then to sign.
		for ctx.Err() == nil {
			// Fails until the other end is open. The key fits in the pipe.
			if f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
				_, _ = f.Write(text)
				_ = f.Close()
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	return path, nil
}
