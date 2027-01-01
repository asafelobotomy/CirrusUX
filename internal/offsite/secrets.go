package offsite

import (
	"crypto/ed25519"
	"strings"

	"cirrusux/internal/fsutil"
	"cirrusux/internal/sshsig"
)

// secretNames are the files that hold a secret, and what each is locked as.
var secretNames = map[string]string{SecretFile: "backup-copy/secret", KeyFile: "backup-copy/ssh-key"}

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

// newKey makes the SSH key, and a file with its public half.
func (st Store) newKey() error {
	key, err := sshsig.NewPrivateKey()
	if err != nil {
		return err
	}
	const comment = "cirrusux-backup-copy"
	pub := strings.TrimSpace(sshsig.PublicKey(key.Public().(ed25519.PublicKey))) + " " + comment + "\n"
	if err := st.writeSecret(KeyFile, sshsig.MarshalPrivateKey(key, comment)); err != nil {
		return err
	}
	return fsutil.WriteFile(st.file(KeyFile+".pub"), []byte(pub), 0o644)
}
