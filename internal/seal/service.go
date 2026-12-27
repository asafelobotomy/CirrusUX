package seal

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

// The parts, each with a key of its own.
const (
	Root    = "root"
	Gateway = "gateway"
	Agent   = "agent"
)

// Parts are all of them.
var Parts = []string{Root, Gateway, Agent}

// Credential is what a part's key is called as a systemd credential.
func Credential(part string) string { return "cirrusux-" + part + "-key" }

// keyFD names the open file a part without systemd gets its key from.
const keyFD = "CIRRUS_KEY_FD"

// FromService is the box of a part that isn't root, with the key it was
// started with: a systemd credential, or an open file that root's run
// script left it (runit). Without either the box has no key. The programs
// it starts are not told where the key is.
func FromService(part string) (*Box, error) {
	dir, fd := os.Getenv("CREDENTIALS_DIRECTORY"), os.Getenv(keyFD)
	os.Unsetenv("CREDENTIALS_DIRECTORY")
	os.Unsetenv(keyFD)
	var key []byte
	var err error
	switch {
	case fd != "":
		n, aerr := strconv.Atoi(fd)
		if aerr != nil || n < 3 {
			return &Box{}, fmt.Errorf("%s must be the number of an open file", keyFD)
		}
		f := os.NewFile(uintptr(n), "key")
		if f == nil {
			return &Box{}, fmt.Errorf("%s: there is no such open file", keyFD)
		}
		key, err = io.ReadAll(io.LimitReader(f, KeySize+1))
		f.Close()
	case dir != "":
		key, err = os.ReadFile(filepath.Join(dir, Credential(part)))
		if errors.Is(err, fs.ErrNotExist) {
			return &Box{}, nil
		}
	default:
		return &Box{}, nil
	}
	if err != nil {
		return &Box{}, fmt.Errorf("reading the key for stored secrets: %w", err)
	}
	b, err := New(key)
	if err != nil {
		return &Box{}, err
	}
	return b, nil
}
