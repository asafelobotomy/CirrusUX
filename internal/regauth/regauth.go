// Package regauth keeps root's sign-ins to container registries, for images
// that aren't public (docs/APPS.md "Private images"). Each is for one image,
// or the images under one name, so somebody in the panel can't use a token
// for anything else it could read. The token is locked with root's key
// (internal/seal); the registry's token service is noted when the sign-in is
// added, and the token goes nowhere else.
package regauth

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"cirrusux/internal/fsutil"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/registry"
	"cirrusux/internal/seal"
)

// File holds the sign-ins, for root only.
const File = "/var/lib/cirrusux/registries.json"

// Entry is one sign-in as it is stored.
type Entry struct {
	helperapi.Registry
	Token string `json:"token"` // locked
	// Service is the registry's token service; "" for a registry that takes
	// the name and token itself.
	Service string `json:"service,omitempty"`
}

// Store is the file. Box opens root's box.
type Store struct {
	File string
	// RunDir is where a sign-in is while an image arrives: a folder for
	// root in /run, which is memory.
	RunDir string
	Box    func() (*seal.Box, error)
	// Client looks at registries; tests point it at a fake one.
	Client registry.Client
	Now    func() time.Time
}

var (
	// A registry and at least one name after it.
	imageRe = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(?::[0-9]{1,5})?(?:/[a-z0-9]+(?:[._-]+[a-z0-9]+)*)+$`)
	userRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@$+-]{0,127}$`)
	tokenRe = regexp.MustCompile(`^[!-~]+$`)
)

// ErrRefused: the registry didn't take the name and token.
var ErrRefused = registry.ErrRefused

func (s Store) read() ([]Entry, error) {
	b, err := os.ReadFile(s.File)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Entry
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("%s: %w", s.File, err)
	}
	return out, nil
}

func (s Store) write(all []Entry) error {
	if err := os.MkdirAll(filepath.Dir(s.File), 0o755); err != nil {
		return err
	}
	return fsutil.WriteJSON(s.File, all, 0o600)
}

// List is every sign-in, without its token.
func (s Store) List() ([]helperapi.Registry, error) {
	all, err := s.read()
	var out []helperapi.Registry
	for _, e := range all {
		out = append(out, e.Registry)
	}
	return out, err
}

func secretName(image string) string { return "registry/" + image }

// find is the sign-in for an image, the closest one if there are several.
func find(all []Entry, image string) int {
	best := -1
	for i, e := range all {
		if e.Covers(image) && (best < 0 || len(e.Image) > len(all[best].Image)) {
			best = i
		}
	}
	return best
}

// For is the sign-in for an image, opened; nil when there is none.
func (s Store) For(image string) (*registry.SignIn, error) {
	all, err := s.read()
	if err != nil {
		return nil, err
	}
	i := find(all, image)
	if i < 0 {
		return nil, nil
	}
	box, err := s.Box()
	if err != nil {
		return nil, err
	}
	token, err := box.Open(secretName(all[i].Image), all[i].Token)
	if err != nil {
		return nil, fmt.Errorf("the sign-in for %s can't be opened, so add it again: %w", all[i].Image, err)
	}
	return &registry.SignIn{User: all[i].User, Token: token, Service: all[i].Service}, nil
}

// Note keeps how a sign-in went, for the panel.
func (s Store) Note(image, problem string) {
	all, err := s.read()
	if i := find(all, image); err == nil && i >= 0 && all[i].Problem != problem {
		all[i].Problem = problem
		_ = s.write(all)
	}
}
