package appjob

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"cirrusux/internal/applink"
	"cirrusux/internal/catalogue"
)

// The library folder of Sonarr, Radarr and Lidarr, by the names it goes by.
// The first is the one that is made.
var libraryNames = map[string][]string{
	"sonarr": {"series", "tv", "tv shows", "tv-shows", "tvshows", "shows"},
	"radarr": {"films", "movies"},
	"lidarr": {"music"},
}

// folder gives an app that has none its library folder: the one that is
// there, or a new one while everything beside it is a name CirrusUX knows.
// Otherwise the owner has their own way of naming them, and picks it.
func (l *linker) folder(ctx context.Context, s side) error {
	names := libraryNames[s.ID]
	i := slices.IndexFunc(s.plan.Mounts, func(m catalogue.Mount) bool { return m.Media && m.Container == "/data" })
	if names == nil || i < 0 {
		return nil
	}
	var lib applink.Library
	if err := l.try(ctx, func() (err error) { lib, err = l.c.Library(ctx, s.App); return err }); err != nil || lib.Folder != "" {
		return err
	}
	data := s.plan.Mounts[i].Host
	name, err := libraryFolder(data, names)
	if err != nil || name == "" {
		return err
	}
	if _, err := os.Lstat(filepath.Join(data, name)); errors.Is(err, fs.ErrNotExist) {
		if err := l.e.makeInside(data, name); err != nil {
			return err
		}
	}
	return l.try(ctx, func() error { return l.c.SetFolder(ctx, s.App, path.Join("/data", name)) })
}

func libraryFolder(data string, names []string) (string, error) {
	have, err := os.ReadDir(data)
	if err != nil {
		return "", err
	}
	found, strange := []string{}, false
	for _, d := range have {
		n := strings.ToLower(d.Name())
		switch {
		case !d.IsDir() || strings.HasPrefix(n, ".") || n == "lost+found":
		case slices.Contains(names, n):
			found = append(found, d.Name())
		case !knownFolder(n):
			strange = true
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	if len(found) > 1 || strange {
		return "", nil
	}
	return names[0], nil
}

func knownFolder(n string) bool {
	if n == "downloads" || catalogue.SuggestedFolder(n) {
		return true
	}
	for _, names := range libraryNames {
		if slices.Contains(names, n) {
			return true
		}
	}
	return false
}
