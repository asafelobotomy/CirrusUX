package gateway

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"cirrusux/internal/fsutil"
	"cirrusux/internal/githost"
	"cirrusux/internal/people"
	"cirrusux/internal/sshsig"
)

// The server's own key for the AUR: made here when the owner asks, for
// nothing else, and only its public half is ever shown. The private half
// is encrypted on the disk and opened to memory only. Its folder,
// <data>/aur, is left out of the system backup (deploy/host/files/
// cirrusux-backup): a lost key is replaced, not restored.

// AurKey is the key as the panel shows it.
type AurKey struct {
	// Line is the public half, to paste into the AUR account.
	Line        string    `json:"line"`
	Fingerprint string    `json:"fingerprint"`
	Created     time.Time `json:"created"`
}

// aurSeed holds the private half, sealed.
const (
	aurSeed    = "key.sealed"
	aurKeyName = "aur-key"
)

// sealer writes and opens files that are encrypted with a key kept
// elsewhere (internal/seal). A file is bound to its name.
type sealer interface {
	WriteFile(path, name string, plain []byte) error
	ReadFile(path, name string) ([]byte, error)
}

type aurKeyStore struct {
	dir string
	// box seals the private half. Without one no key is made: it is
	// never written plain.
	box sealer
	mu  sync.Mutex
}

func (st *aurKeyStore) path(name string) string { return filepath.Join(st.dir, name) }

// view is the key there is, nil for none.
func (st *aurKeyStore) view() *AurKey {
	st.mu.Lock()
	defer st.mu.Unlock()
	var k AurKey
	raw, err := os.ReadFile(st.path("key.json"))
	if err != nil || json.Unmarshal(raw, &k) != nil {
		return nil
	}
	if _, err := os.Stat(st.path(aurSeed)); err != nil {
		return nil
	}
	return &k
}

func (st *aurKeyStore) there() bool { return st.view() != nil }

// open reads the private half into memory, where ssh is answered from.
func (st *aurKeyStore) open() (ed25519.PrivateKey, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.box == nil {
		return nil, false
	}
	seed, err := st.box.ReadFile(st.path(aurSeed), aurKeyName)
	if err != nil || len(seed) != ed25519.SeedSize {
		slog.Warn("the AUR key can't be opened", "err", err)
		return nil, false
	}
	return ed25519.NewKeyFromSeed(seed), true
}

// create makes a new key in place of the one there is.
func (st *aurKeyStore) create() (*AurKey, error) {
	if st.box == nil {
		return nil, githost.Errf(githost.CodeAurNoKey, "This server can't encrypt a key yet, so none was made")
	}
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		return nil, err
	}
	k := &AurKey{Line: sshsig.PublicKey(pub) + " cirrusux-aur", Fingerprint: sshsig.Fingerprint(pub), Created: time.Now().UTC().Truncate(time.Second)}
	st.mu.Lock()
	defer st.mu.Unlock()
	if err := os.MkdirAll(st.dir, 0o700); err != nil {
		return nil, err
	}
	if err := st.box.WriteFile(st.path(aurSeed), aurKeyName, key.Seed()); err != nil {
		return nil, err
	}
	return k, fsutil.WriteJSON(st.path("key.json"), k, 0o600)
}

func (st *aurKeyStore) remove() error {
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, f := range []string{aurSeed, "key.json"} {
		if err := os.Remove(st.path(f)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (s *Server) aurKeyRoutes(api routes, on func(http.HandlerFunc) http.HandlerFunc) {
	show := func(w http.ResponseWriter) { writeJSON(w, map[string]any{"key": s.aurKey.view()}) }
	api.HandleFunc("GET /api/git/aur-key", on(func(w http.ResponseWriter, _ *http.Request) { show(w) }))
	api.HandleFunc("POST /api/git/aur-key", on(func(w http.ResponseWriter, r *http.Request) {
		what := "Created this server's key for the AUR"
		if s.aurKey.there() {
			what = "Replaced this server's key for the AUR"
		}
		k, err := s.aurKey.create()
		if err != nil {
			if !isCode(err, githost.CodeAurNoKey) {
				err = errSave("the AUR key", err)
			}
			gitError(w, err)
			return
		}
		slog.Info("aur key made", "fingerprint", k.Fingerprint)
		s.record(AuditEntry{Who: userOf(r), Area: people.Code, What: what + ", " + k.Fingerprint})
		show(w)
	}))
	api.HandleFunc("DELETE /api/git/aur-key", on(func(w http.ResponseWriter, r *http.Request) {
		if err := s.aurKey.remove(); err != nil {
			gitError(w, errSave("the AUR key", err))
			return
		}
		s.record(AuditEntry{Who: userOf(r), Area: people.Code, What: "Deleted this server's key for the AUR"})
		show(w)
	}))
}
