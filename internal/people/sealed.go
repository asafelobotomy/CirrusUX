package people

import (
	"encoding/json"

	"cirrusux/internal/fsutil"
	"cirrusux/internal/seal"
)

// The secret an authenticator app shares is the one thing in the accounts
// file that can't be kept as a hash, so it is stored locked (package seal).

func secretName(p Person) string { return "two-step/" + p.ID }

// openSecrets opens them in place, and reports whether any was plain. One
// that can't be opened makes the whole file unusable: without it, that
// person's second step would have to be skipped.
func openSecrets(box *seal.Box, d *doc) (plain bool, err error) {
	for _, p := range d.People {
		if p.TOTP == nil {
			continue
		}
		plain = plain || !seal.Sealed(p.TOTP.Secret)
		if p.TOTP.Secret, err = box.Open(secretName(p), p.TOTP.Secret); err != nil {
			return false, err
		}
	}
	return plain, nil
}

// write saves the accounts with those secrets locked.
func (st *Store) write(d doc) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	var out doc // a copy: d stays in use
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	for _, p := range out.People {
		if p.TOTP == nil {
			continue
		}
		if p.TOTP.Secret, err = st.box.Seal(secretName(p), p.TOTP.Secret); err != nil {
			return err
		}
	}
	return fsutil.WriteJSON(st.path, out, 0o600)
}
