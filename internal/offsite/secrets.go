package offsite

import (
	"crypto/ed25519"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"

	"cirrusux/internal/fsutil"
	"cirrusux/internal/seal"
	"cirrusux/internal/sshsig"
)

// secretNames are the files that hold a secret, and what each is locked as.
var secretNames = map[string]string{secretFile: "backup-copy/secret", keyFile: "backup-copy/ssh-key"}

func (st Store) readSecret(file string) ([]byte, error) {
	box, err := st.Box()
	if err != nil {
		return nil, err
	}
	return box.ReadFile(st.file(file), secretNames[file])
}

func (st Store) writeSecret(file string, secret []byte) error {
	box, err := st.Box()
	if err != nil {
		return err
	}
	return box.WriteFile(st.file(file), secretNames[file], secret)
}

// Lock locks the secrets an earlier release stored in the open.
func (st Store) Lock() error {
	var errs []error
	for f := range secretNames {
		if _, err := st.readSecret(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Unlock stores them in the open again, for such a release.
func (st Store) Unlock() error {
	var errs []error
	for f := range secretNames {
		b, err := st.readSecret(f)
		if err == nil {
			err = fsutil.WriteFile(st.file(f), b, 0o600)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// newKey makes the SSH key, and a file with its public half.
func (st Store) newKey() error {
	key, err := sshsig.NewPrivateKey()
	if err != nil {
		return err
	}
	const comment = "cirrusux-backup-copy"
	pub := strings.TrimSpace(sshsig.PublicKey(key.Public().(ed25519.PublicKey))) + " " + comment + "\n"
	if err := st.writeSecret(keyFile, sshsig.MarshalPrivateKey(key, comment)); err != nil {
		return err
	}
	return fsutil.WriteFile(st.file(keyFile+".pub"), []byte(pub), 0o644)
}

// Plain are the files that hold a secret in the open.
func (st Store) Plain() []string {
	var out []string
	for f := range secretNames {
		if b, err := os.ReadFile(st.file(f)); err == nil && len(b) > 0 && !seal.Sealed(string(b)) {
			out = append(out, st.file(f))
		}
	}
	slices.Sort(out)
	return out
}
