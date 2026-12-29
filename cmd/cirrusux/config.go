package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"cirrusux/internal/fsutil"
)

// The servers this computer is signed in to, in cirrusux/config.json in
// the person's own settings folder. The keys are in the password store
// (keys.go); earlier versions could leave one here.

type server struct {
	URL string `json:"url"`
	// Name is what the server called itself when this computer signed in.
	Name string `json:"name,omitempty"`
	Key  string `json:"key,omitempty"`
	// Keep is inSystem when the password store has the key.
	Keep string `json:"keep,omitempty"`
	// Fingerprint is the certificate to accept, when it is one no
	// authority vouches for.
	Fingerprint string `json:"fingerprint,omitempty"`
	// Git is where its clones come from, when that isn't URL.
	Git string `json:"git,omitempty"`
}

type settings struct {
	Use     string            `json:"use"` // the usual server
	Servers map[string]server `json:"servers"`
}

func (t *tool) file() string { return filepath.Join(t.dir, "cirrusux", "config.json") }

func (t *tool) load() (settings, error) {
	s := settings{Servers: map[string]server{}}
	if t.dir == "" {
		return s, errors.New("there is no home folder to keep settings in. Use CIRRUSUX_URL and CIRRUSUX_TOKEN")
	}
	b, err := os.ReadFile(t.file())
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if fi, err := os.Stat(t.file()); err == nil && runtime.GOOS != "windows" && fi.Mode().Perm()&0o077 != 0 {
		return s, fmt.Errorf("others can read your keys in %s. Run chmod 600 on it", t.file())
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return s, fmt.Errorf("%s isn't readable: %w", t.file(), err)
	}
	if s.Servers == nil {
		s.Servers = map[string]server{}
	}
	return s, nil
}

func (t *tool) save(s settings) error {
	if err := os.MkdirAll(filepath.Dir(t.file()), 0o700); err != nil {
		return err
	}
	return fsutil.WriteJSON(t.file(), s, 0o600)
}

var errNoServer = exitError{exitSignin, "you aren't signed in. Run cirrusux login with the panel's address"}

// pick is the server to use: the environment's, --server's, or the usual.
func (t *tool) pick() (string, server, error) {
	if key := t.getenv("CIRRUSUX_TOKEN"); key != "" && !t.flags.on("server") {
		addr, err := panelURL(t.getenv("CIRRUSUX_URL"))
		if err != nil {
			return "", server{}, usagef("CIRRUSUX_TOKEN needs the panel's address in CIRRUSUX_URL: %v", err)
		}
		return addr.Host, server{URL: addr.String(), Key: key, Fingerprint: t.getenv("CIRRUSUX_FINGERPRINT")}, nil
	}
	s, err := t.load()
	if err != nil {
		return "", server{}, err
	}
	name := s.Use
	if t.flags.on("server") {
		name = t.flags["server"]
		if _, ok := s.Servers[name]; !ok {
			return "", server{}, usagef("you aren't signed in to %q. cirrusux servers lists yours", name)
		}
	}
	v, ok := s.Servers[name]
	if !ok {
		return "", server{}, errNoServer
	}
	if v.Key != "" {
		t.fromFile(s, name)
	}
	v, err = t.withKey(v)
	return name, v, err
}

func servers(t *tool, args []string) error {
	s, err := t.load()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 2 && args[0] == "use":
		if _, ok := s.Servers[args[1]]; !ok {
			return usagef("you aren't signed in to %q. cirrusux servers lists yours", args[1])
		}
		s.Use = args[1]
		return t.save(s)
	case len(args) != 0:
		return usagef("use it as: cirrusux servers [use NAME]")
	}
	type row struct {
		Name   string `json:"name"`
		Server string `json:"server,omitempty"`
		URL    string `json:"url"`
		Use    bool   `json:"use"`
	}
	list := []row{}
	for _, name := range slices.Sorted(maps.Keys(s.Servers)) {
		list = append(list, row{name, s.Servers[name].Name, s.Servers[name].URL, name == s.Use})
	}
	if t.flags.on("json") {
		return t.printJSON(list)
	}
	rows := [][]string{}
	for _, x := range list {
		mark := ""
		if x.Use {
			mark = "usual"
		}
		rows = append(rows, []string{x.Name, x.Server, x.URL, mark})
	}
	t.table([]string{"SERVER", "NAME", "ADDRESS", ""}, rows)
	return nil
}
