// Package restore opens an encrypted system backup with the owner's key:
// to check that it opens, or to take one app's folder out of it. The key is
// passed to age on its standard input and kept nowhere.
package restore

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/store"
)

const (
	Check = "check"
	App   = "restore"
)

// Request is what the agent leaves for the helper.
type Request struct {
	Job    string `json:"job"`
	Action string `json:"action"` // check or restore
	File   string `json:"file"`   // the archive's name in the backup folder
	App    string `json:"app,omitempty"`
	Key    string `json:"key"`
}

var (
	// FileRe is an encrypted archive's name.
	FileRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,200}\.tar\.zst\.age$`)
	keyRe  = regexp.MustCompile(`^AGE-SECRET-KEY-[A-Z0-9-]{40,900}$`)
)

// Key finds the secret key in what the owner pasted: the key itself, or the
// whole file age-keygen made. Its errors never quote what was pasted.
func Key(pasted string) (string, error) {
	var found []string
	for _, l := range strings.Fields(pasted) {
		if keyRe.MatchString(l) {
			found = append(found, l)
		}
	}
	switch {
	case len(found) == 1:
		return found[0], nil
	case len(found) > 1:
		return "", errors.New("paste one key only")
	case strings.Contains(pasted, "age-encryption.org") || strings.Contains(pasted, "BEGIN AGE ENCRYPTED"):
		return "", errors.New("that key file has a passphrase. Open it with age first, then paste the key inside")
	case strings.Contains(pasted, "age1"):
		return "", errors.New("that is the public key. Paste the secret one, which starts with AGE-SECRET-KEY-")
	}
	return "", errors.New("paste the key that starts with AGE-SECRET-KEY-")
}

// Parse reads and checks a request.
func Parse(b []byte, job string) (Request, error) {
	var q Request
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&q); err != nil {
		return q, errors.New("the request can't be read") // never quote it: it holds the key
	}
	switch {
	case q.Job != job || !helperapi.JobRe.MatchString(q.Job):
		return q, errors.New("the request is for another job")
	case q.Action != Check && q.Action != App:
		return q, fmt.Errorf("unknown action %q", q.Action)
	case !FileRe.MatchString(q.File):
		return q, errors.New("that isn't an encrypted backup")
	case q.Action == App && !store.ValidName(q.App), q.Action == Check && q.App != "":
		return q, errors.New("name one app to restore, and none for a check")
	case !keyRe.MatchString(q.Key):
		return q, errors.New("that isn't an age key")
	}
	return q, nil
}

// open decrypts and unpacks an archive into use, as a tar stream. A file
// that fails half way is an error, also if use was happy.
func open(ctx context.Context, file, key string, use func(io.Reader) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	age := exec.CommandContext(ctx, "age", "--decrypt", "--identity", "-", "--", file)
	age.Stdin = strings.NewReader(key + "\n")
	zstd := exec.CommandContext(ctx, "zstd", "-q", "-d", "-c")
	var ageSaid, zstdSaid bytes.Buffer
	age.Stderr, zstd.Stderr = &ageSaid, &zstdSaid
	mid, err := age.StdoutPipe()
	if err != nil {
		return err
	}
	zstd.Stdin = mid
	out, err := zstd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := age.Start(); err != nil {
		return err
	}
	if err := zstd.Start(); err != nil {
		cancel()
		age.Wait()
		return err
	}
	useErr := use(out)
	if useErr != nil {
		cancel() // nobody reads the rest
	} else {
		_, useErr = io.Copy(io.Discard, out) // tar stops at its end mark; age still checks the last block
	}
	zstdErr := zstd.Wait()
	ageErr := age.Wait()
	switch said := ageSaid.String(); {
	case strings.Contains(said, "no identity matched"):
		return errors.New("this key doesn't open that backup")
	case strings.Contains(said, "malformed secret key"), strings.Contains(said, "unknown identity type"), strings.Contains(said, "reading \"-\""):
		return errors.New("that isn't a working age key. Check that all of it was pasted")
	case useErr != nil:
		return useErr
	case ageErr != nil:
		return errors.New("the backup is damaged: age can't open all of it")
	case zstdErr != nil:
		return errors.New("the backup is damaged: zstd can't unpack all of it")
	}
	return nil
}

// Contents is what a check found.
type Contents struct {
	Files int
	Bytes int64
	// Apps are the app folders inside, by name.
	Apps []string
}

// Look reads a whole archive and says what is in it. It writes nothing.
func Look(ctx context.Context, file, key, appsDir string) (Contents, error) {
	var c Contents
	prefix := strings.TrimPrefix(path.Clean(appsDir), "/") + "/"
	apps := map[string]bool{}
	err := open(ctx, file, key, func(r io.Reader) error {
		t := tar.NewReader(r)
		for {
			h, err := t.Next()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return errors.New("the backup is damaged: its list of files can't be read")
			}
			c.Files++
			c.Bytes += h.Size
			if rest, ok := strings.CutPrefix(strings.TrimPrefix(h.Name, "./"), prefix); ok && appsDir != "" {
				if app, _, _ := strings.Cut(rest, "/"); store.ValidName(app) {
					apps[app] = true
				}
			}
		}
	})
	for a := range apps {
		c.Apps = append(c.Apps, a)
	}
	slices.Sort(c.Apps)
	return c, err
}

// absent is a folder a backup doesn't hold.
type absent string

func (a absent) Error() string        { return string(a) + " isn't in that backup" }
func (a absent) Is(target error) bool { return target == fs.ErrNotExist }

// Folder unpacks one folder of an archive under into, which must exist, and
// returns where it is now. Owners, modes and links come back as they were.
func Folder(ctx context.Context, file, key, folder, into string) (string, error) {
	name := strings.TrimPrefix(path.Clean(folder), "/")
	err := open(ctx, file, key, func(r io.Reader) error {
		cmd := exec.CommandContext(ctx, "tar", "--extract", "--file=-", "--directory="+into, "--numeric-owner", "--same-owner", "--same-permissions", "--no-wildcards", "--", name)
		cmd.Stdin = r
		var said bytes.Buffer
		cmd.Stderr = &said
		if err := cmd.Run(); err != nil {
			if strings.Contains(said.String(), "Not found in archive") {
				return absent(folder)
			}
			lines := strings.Split(strings.TrimSpace(said.String()), "\n")
			return fmt.Errorf("unpacking: %v: %s", err, lines[0])
		}
		return nil
	})
	return filepath.Join(into, name), err
}
