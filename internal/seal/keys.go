package seal

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"cirrusux/internal/fsutil"
)

// Dir is where root keeps the parts' keys.
const Dir = "/var/lib/cirrusux-keys"

// How a part's key is itself protected, best first. Which one it is shows
// in its file's name.
const (
	// ByTPM: encrypted by systemd with this machine's security chip and its
	// own host key, so a disk taken out of the machine gives nothing away.
	ByTPM = "tpm.cred"
	// ByHost: encrypted by systemd with this machine's host key, a file for
	// root only in /var/lib/systemd.
	ByHost = "cred"
	// ByRoot: a file for root only, where systemd is too old or missing.
	ByRoot = "key"
)

var protections = []string{ByTPM, ByHost, ByRoot}

// Keys is root's folder of keys.
type Keys struct {
	Dir string
	// creds runs systemd-creds; nil where it can't be used.
	creds func(ctx context.Context, in []byte, args ...string) ([]byte, error)
}

// OpenKeys is the folder of keys under root (/ when empty).
func OpenKeys(root string) *Keys {
	k := &Keys{Dir: filepath.Join("/", root, Dir)}
	// With another root (tests, an image being made) this machine's own
	// chip and host key have no part in it.
	if root == "" && hasCreds() {
		k.creds = systemdCreds
	}
	return k
}

// ForRoot is the box of root's own part, with its key made the first time.
func ForRoot(ctx context.Context) (*Box, error) { return OpenKeys("").Box(ctx, Root) }

const credsTool = "systemd-creds"

func hasCreds() bool {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return false // systemd isn't what runs this machine
	}
	_, err := exec.LookPath(credsTool)
	return err == nil
}

func systemdCreds(ctx context.Context, in []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, credsTool, args...)
	cmd.Stdin = bytes.NewReader(in)
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s %s: %v %s", credsTool, args[0], err, strings.TrimSpace(said.String()))
	}
	return out.Bytes(), nil
}

// Find is a part's key file and how it is protected; "" when it has none.
func (k *Keys) Find(part string) (path, by string) {
	for _, p := range protections {
		f := filepath.Join(k.Dir, part+"."+p)
		if fi, err := os.Lstat(f); err == nil && fi.Mode().IsRegular() {
			return f, p
		}
	}
	return "", ""
}

// Box opens a part's key, and makes one if it has none.
func (k *Keys) Box(ctx context.Context, part string) (*Box, error) {
	key, err := k.key(ctx, part)
	if err != nil {
		return nil, err
	}
	return New(key)
}

func (k *Keys) key(ctx context.Context, part string) ([]byte, error) {
	if !slices.Contains(Parts, part) {
		return nil, fmt.Errorf("there is no part called %q", part)
	}
	key, err := k.read(ctx, part)
	if !errors.Is(err, fs.ErrNotExist) {
		return key, err
	}
	unlock, err := k.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	// Another process may have made it meanwhile.
	if key, err := k.read(ctx, part); !errors.Is(err, fs.ErrNotExist) {
		return key, err
	}
	key = make([]byte, KeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	return key, k.store(ctx, part, key)
}

func (k *Keys) read(ctx context.Context, part string) ([]byte, error) {
	path, by := k.Find(part)
	if path == "" {
		return nil, fs.ErrNotExist
	}
	key, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if by != ByRoot {
		if k.creds == nil {
			return nil, fmt.Errorf("%s needs %s to be opened, which isn't here", path, credsTool)
		}
		if key, err = k.creds(ctx, key, "decrypt", "--name="+Credential(part), "-", "-"); err != nil {
			return nil, fmt.Errorf("the key in %s can't be opened on this machine (docs/SECRETS.md says how to put it back from a backup): %w", path, err)
		}
	}
	if len(key) != KeySize {
		return nil, fmt.Errorf("%s doesn't hold a key", path)
	}
	return key, nil
}

func (k *Keys) lock() (func(), error) {
	if err := os.MkdirAll(k.Dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(k.Dir, ".lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}

// store protects a key as well as this machine can. Each way is tried out
// before it is relied on.
func (k *Keys) store(ctx context.Context, part string, key []byte) error {
	if k.creds != nil {
		ways := []string{ByTPM, ByHost}
		if _, err := k.creds(ctx, nil, "has-tpm2", "--quiet"); err != nil {
			ways = ways[1:]
		}
		for _, by := range ways {
			args := []string{"encrypt", "--name=" + Credential(part)}
			if by == ByTPM {
				// Bound to the chip, not to the state it is in: some versions
				// bind to PCR 7 unless told not to, and a firmware or Secure
				// Boot update would then lock every secret for good.
				args = append(args, "--with-key=host+tpm2", "--tpm2-pcrs=")
			} else {
				args = append(args, "--with-key=host")
			}
			cred, err := k.creds(ctx, key, append(args, "-", "-")...)
			if err != nil {
				continue
			}
			if back, err := k.creds(ctx, cred, "decrypt", "--name="+Credential(part), "-", "-"); err != nil || !bytes.Equal(back, key) {
				continue
			}
			return k.put(part, by, cred)
		}
	}
	return k.put(part, ByRoot, key)
}

func (k *Keys) put(part, by string, b []byte) error {
	if err := fsutil.WriteFile(filepath.Join(k.Dir, part+"."+by), b, 0o600); err != nil {
		return err
	}
	for _, p := range protections {
		if p != by {
			_ = os.Remove(filepath.Join(k.Dir, part+"."+p))
		}
	}
	return nil
}

// AsFile keeps a part's key as a file for root only, for a machine whose
// systemd can't hand a credential to a service (some containers).
func (k *Keys) AsFile(ctx context.Context, part string) error {
	unlock, err := k.lock()
	if err != nil {
		return err
	}
	defer unlock()
	key, err := k.read(ctx, part)
	if err != nil {
		return err
	}
	return k.put(part, ByRoot, key)
}

// Export writes the keys there are to a folder in memory (/run), for an
// encrypted backup to take along: this machine's chip and host key don't
// exist on the machine a backup is brought back to.
func (k *Keys) Export(ctx context.Context, dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for _, part := range Parts {
		key, err := k.read(ctx, part)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, part+"."+ByRoot), key, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// Import takes keys from a backup in place of this machine's own.
func (k *Keys) Import(ctx context.Context, dir string) (parts []string, err error) {
	unlock, err := k.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	found := map[string][]byte{}
	for _, part := range Parts {
		key, err := os.ReadFile(filepath.Join(dir, part+"."+ByRoot))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if len(key) != KeySize {
			return nil, fmt.Errorf("%s.%s doesn't hold a key", part, ByRoot)
		}
		found[part], parts = key, append(parts, part)
	}
	if len(parts) == 0 {
		return nil, fmt.Errorf("there are no keys in %s", dir)
	}
	for _, part := range parts {
		if err := k.store(ctx, part, found[part]); err != nil {
			return nil, err
		}
	}
	return parts, nil
}
