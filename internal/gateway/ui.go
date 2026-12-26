package gateway

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"cirrusux/internal/fsutil"
)

// Each person has their own panel settings, boards and wallpaper: a page's
// own CSS and links come from there, so nobody may choose them for someone
// else. Everyone starts from the ones in the data folder itself, which are
// from before there were accounts.

// uiDir is where a person's settings are.
func (s *Store) uiDir(who string) string {
	sum := sha256.Sum256([]byte(who))
	return filepath.Join(s.dir, "ui-people", hex.EncodeToString(sum[:12]))
}

// UIOf is a person's settings.
func (s *Store) UIOf(who string) UIDoc {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.uiOf(who)
}

func (s *Store) uiOf(who string) UIDoc {
	var doc UIDoc
	if err := readFileJSON(filepath.Join(s.uiDir(who), "ui.json"), &doc); err != nil {
		return s.ui
	}
	return doc
}

// SaveUIOf stores a person's settings if base matches their current
// version, keeping the versions before it for going back.
func (s *Store) SaveUIOf(who string, base int, data json.RawMessage) (UIDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, dir := s.uiOf(who), s.uiDir(who)
	if base != old.Version {
		return old, ErrConflict
	}
	hist := filepath.Join(dir, "history")
	if err := os.MkdirAll(hist, 0o700); err != nil {
		return old, err
	}
	if old.Version > 0 {
		_ = fsutil.WriteJSON(filepath.Join(hist, fmt.Sprintf("%06d.json", old.Version)), old, 0o600)
		past, _ := filepath.Glob(filepath.Join(hist, "*.json"))
		slices.Sort(past)
		for _, f := range past[:max(0, len(past)-uiHistory)] {
			_ = os.Remove(f)
		}
	}
	doc := UIDoc{Version: old.Version + 1, SavedAt: time.Now(), Data: data}
	if err := fsutil.WriteJSON(filepath.Join(dir, "ui.json"), doc, 0o600); err != nil {
		return old, err
	}
	return doc, nil
}

// DropUI deletes a removed person's settings.
func (s *Store) DropUI(who string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = os.RemoveAll(s.uiDir(who))
}

func (s *Server) getUI(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.store.UIOf(userOf(r)))
}

func (s *Server) putUI(w http.ResponseWriter, r *http.Request) {
	var body struct {
		BaseVersion int             `json:"baseVersion"`
		Data        json.RawMessage `json:"data"`
	}
	// Settings and boards only; the wallpaper image has its own endpoint.
	// The limit still allows a wallpaper inlined by an older version.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&body); err != nil || !json.Valid(body.Data) {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	doc, err := s.store.SaveUIOf(userOf(r), body.BaseVersion, body.Data)
	if errors.Is(err, ErrConflict) {
		writeJSONStatus(w, http.StatusConflict, doc)
		return
	}
	if err != nil {
		http.Error(w, "save failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]int{"version": doc.Version})
}
