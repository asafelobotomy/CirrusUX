package gateway

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"cirrusux/internal/fsutil"
	"cirrusux/internal/seal"
)

// The secrets the gateway keeps are locked with its own key (package seal,
// docs/SECRETS.md): in memory they are plain, in its files never. Each
// store that has some lists them with a function that calls each with a
// secret's name and where it is.

type eachSecret func(name string, v *string)

// readSealed reads a store's file and opens its secrets. Secrets from
// before they were locked are locked in the file at once. One that can't be
// opened reads as empty, is logged, and stays in the file.
func readSealed[T any](box *seal.Box, path string, doc *T, secrets func(*T, eachSecret)) error {
	if err := readFileJSON(path, doc); err != nil {
		return err
	}
	plain := false
	secrets(doc, func(name string, v *string) {
		plain = plain || *v != "" && !seal.Sealed(*v)
		s, err := box.Open(name, *v)
		if err != nil {
			slog.Error("a stored secret can't be used until its key is back or it is entered again", "file", filepath.Base(path), "err", err)
		}
		*v = s
	})
	if plain && box.Ready() {
		if err := writeSealed(box, path, *doc, secrets); err != nil {
			slog.Error("stored secrets couldn't be locked", "file", filepath.Base(path), "err", err)
		}
	}
	return nil
}

// writeSealed writes a store's file with its secrets locked.
func writeSealed[T any](box *seal.Box, path string, doc T, secrets func(*T, eachSecret)) error {
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	var out T // a copy: the store goes on using doc
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	var bad error
	secrets(&out, func(name string, v *string) {
		s, err := box.Seal(name, *v)
		bad, *v = errors.Join(bad, err), s
	})
	if bad != nil {
		return bad
	}
	return fsutil.WriteJSON(path, out, 0o600)
}

// noBox is the box of a server that was given none. Tests give it a key.
var noBox = func() *seal.Box { return &seal.Box{} }

// DevBox is a box for development, where no setup has made a key: its key
// is in the data folder, beside what it locks.
func DevBox(dataDir string) (*seal.Box, error) {
	path := filepath.Join(dataDir, "dev-key")
	key, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		key = make([]byte, seal.KeySize)
		_, _ = rand.Read(key)
		err = fsutil.WriteFile(path, key, 0o600)
	}
	if err != nil {
		return nil, err
	}
	return seal.New(key)
}

// The gateway's secrets that have a file of their own.
const (
	secretBuildKey    = "build-signing-key"
	secretTerminalKey = "terminal-key"
	secretLocalTLS    = "local-tls-key"
)

// checkSecrets locks the keys in files of their own that are still plain,
// and tells the owner of anything that can't be opened. NewServer calls it
// when everything else is read.
func (s *Server) checkSecrets() {
	if s.git == nil {
		// Git hosting is off, but may have been on. Opening them locks them.
		openSecrets(filepath.Join(s.cfg.DataDir, "build-secrets.json"), s.box)
		openMirror(filepath.Join(s.cfg.DataDir, "git-mirror.json"), s.box)
		openWebhooks(filepath.Join(s.cfg.DataDir, "git-webhooks.json"), s.box)
	}
	for name, path := range map[string]string{
		secretBuildKey:    filepath.Join(s.cfg.DataDir, "build-signing-key"),
		secretTerminalKey: s.terminalKeyFile(),
		secretLocalTLS:    filepath.Join(s.cfg.DataDir, "local-tls", "key.pem"),
	} {
		if _, err := s.box.ReadFile(path, name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.Error("a stored key can't be used", "file", filepath.Base(path), "err", err)
		}
	}
	if !s.box.Ready() {
		slog.Warn("no key to lock stored secrets with, so new ones can't be saved. Run sudo cirrusux-setup apply")
	}
	if lost := s.box.Lost(); len(lost) > 0 {
		s.notice(NoticeSecurity, "", "Some saved keys and tokens can't be opened",
			fmt.Sprintf("%d were locked with another key. Bring that key back from a backup, or enter them again.", len(lost)), "")
	}
}
