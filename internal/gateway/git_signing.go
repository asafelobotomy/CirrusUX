package gateway

import (
	"crypto/ed25519"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"

	"cirrusux/internal/fsutil"
	"cirrusux/internal/githost"
	"cirrusux/internal/people"
	"cirrusux/internal/sshsig"
)

// Signing keys (docs/GIT.md "Signed commits"): the owner's public keys.
// A commit signed with one of them shows as verified. Public keys only:
// nothing here is secret.

const maxSigningKeys = 10

// SigningKey is one key as the panel shows it.
type SigningKey struct {
	// Line is the key as pasted, tidied: its kind, the key, a comment.
	Line        string `json:"line"`
	Fingerprint string `json:"fingerprint"`
}

type signingKeys struct {
	path string
	mu   sync.Mutex
	list []SigningKey
}

func openSigningKeys(path string) *signingKeys {
	st := &signingKeys{path: path}
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &st.list); err != nil {
			slog.Warn("signing keys: starting empty", "err", err)
			st.list = nil
		}
	}
	return st
}

func (st *signingKeys) view() []SigningKey {
	st.mu.Lock()
	defer st.mu.Unlock()
	return append([]SigningKey{}, st.list...)
}

func (st *signingKeys) keys() []ed25519.PublicKey {
	var out []ed25519.PublicKey
	for _, k := range st.view() {
		if pub, err := sshsig.ParsePublicKey(k.Line); err == nil {
			out = append(out, pub)
		}
	}
	return out
}

// cleanSigningKeys reads pasted lines: one key a line, blank lines skipped.
func cleanSigningKeys(lines []string) ([]SigningKey, error) {
	out := []SigningKey{}
	for _, line := range lines {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		pub, err := sshsig.ParsePublicKey(line)
		if err != nil {
			return nil, githost.Errf(githost.CodeSetting, "%q isn't a public key this server can check. Paste the one line of an ssh-ed25519 key, from a file such as ~/.ssh/id_ed25519.pub", cut(line, 40))
		}
		k := SigningKey{Line: cut(sshsig.PublicKey(pub)+" "+strings.Join(f[2:], " "), 400), Fingerprint: sshsig.Fingerprint(pub)}
		k.Line = strings.TrimSpace(k.Line)
		dup := false
		for _, have := range out {
			dup = dup || have.Fingerprint == k.Fingerprint
		}
		if !dup {
			out = append(out, k)
		}
	}
	if len(out) > maxSigningKeys {
		return nil, githost.Errf(githost.CodeSetting, "up to %d signing keys", maxSigningKeys)
	}
	return out, nil
}

func (s *Server) signingRoutes(api routes, on func(http.HandlerFunc) http.HandlerFunc) {
	api.HandleFunc("GET /api/git/signing-keys", on(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{"list": s.signing.view()})
	}))
	api.HandleFunc("PUT /api/git/signing-keys", on(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Keys []string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
			gitError(w, errBadBody())
			return
		}
		list, err := cleanSigningKeys(body.Keys)
		if err != nil {
			gitError(w, err)
			return
		}
		st := s.signing
		st.mu.Lock()
		err = fsutil.WriteJSON(st.path, list, 0o600)
		if err == nil {
			st.list = list
		}
		st.mu.Unlock()
		if err != nil {
			gitError(w, errSave("the signing keys", err))
			return
		}
		s.record(AuditEntry{Who: userOf(r), Area: people.Code, What: "Changed the keys that signed commits are checked against" + via(r.Context())})
		writeJSON(w, map[string]any{"list": list})
	}))
}
