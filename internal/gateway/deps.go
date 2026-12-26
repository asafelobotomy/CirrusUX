package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"cirrusux/internal/deps"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/githost"
	"cirrusux/internal/people"
)

// The dependency check (docs/GIT.md "Dependency check"): at the owner's
// word, the gateway reads the lock files at the top of a repository's
// default branch and asks the public database OSV whether anything is
// known against those versions. Only package names and versions leave
// the server, and only then: nothing runs by the clock.

const (
	maxDepPackages = 5000
	maxDepFile     = 16 << 20
)

// DepsResult is how a repository's last check went.
type DepsResult struct {
	At     time.Time `json:"at"`
	Commit string    `json:"commit"`
	// Files are the lock files that were read, and Packages how many
	// packages they named.
	Files    []string       `json:"files"`
	Packages int            `json:"packages"`
	Found    []deps.Finding `json:"found"`
	// Left is how many packages weren't asked about: over the limit.
	Left int `json:"left,omitempty"`
}

type depsStore struct {
	path string
	mu   sync.Mutex
	m    map[string]DepsResult
	// addr is the database's address, and client what asks it.
	addr   string
	client *http.Client
}

func openDeps(path string) *depsStore {
	st := &depsStore{path: path, m: map[string]DepsResult{}, addr: deps.OSV, client: &http.Client{Timeout: 30 * time.Second}}
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &st.m); err != nil {
			slog.Warn("dependency checks: starting empty", "err", err)
			st.m = map[string]DepsResult{}
		}
	}
	return st
}

func (st *depsStore) get(repo string) (DepsResult, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	r, ok := st.m[repo]
	return r, ok
}

func (st *depsStore) put(repo string, r DepsResult) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.m[repo] = r
	if err := fsutil.WriteJSON(st.path, st.m, 0o600); err != nil {
		slog.Error("dependency checks: saving failed", "err", err)
	}
}

// move renames a repository's result, or with to "" forgets it.
func (st *depsStore) move(from, to string) {
	if st == nil {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	r, ok := st.m[from]
	if !ok {
		return
	}
	delete(st.m, from)
	if to != "" {
		st.m[to] = r
	}
	_ = fsutil.WriteJSON(st.path, st.m, 0o600)
}

// capBuffer keeps what is written up to n bytes and says if there was more.
type capBuffer struct {
	bytes.Buffer
	n    int
	over bool
}

func (b *capBuffer) Write(p []byte) (int, error) {
	if room := b.n - b.Len(); len(p) > room {
		b.over = true
		b.Buffer.Write(p[:max(room, 0)])
		return len(p), nil
	}
	return b.Buffer.Write(p)
}

// depsCheck reads the lock files and asks the database.
func (s *Server) depsCheck(ctx context.Context, name string) (DepsResult, error) {
	res := DepsResult{At: time.Now().UTC(), Files: []string{}, Found: []deps.Finding{}}
	sha, err := s.git.Commit(ctx, name, "")
	if err != nil {
		return res, err
	}
	res.Commit = sha
	var pkgs []deps.Package
	for _, file := range deps.Files {
		buf := &capBuffer{n: maxDepFile}
		err := s.git.Raw(ctx, name, sha, file, buf)
		var gerr *githost.Error
		if errors.As(err, &gerr) && gerr.Kind == githost.NotFound {
			continue
		}
		if err != nil {
			return res, err
		}
		if buf.over {
			continue
		}
		res.Files = append(res.Files, file)
		pkgs = append(pkgs, deps.Parse(file, buf.Bytes())...)
	}
	if len(res.Files) == 0 {
		return res, githost.Errf(githost.CodeDepsNone, "%s has none of the files this reads at its top: %s", name, "go.mod, package-lock.json, requirements.txt, Cargo.lock")
	}
	if len(pkgs) > maxDepPackages {
		res.Left, pkgs = len(pkgs)-maxDepPackages, pkgs[:maxDepPackages]
	}
	res.Packages = len(pkgs)
	found, err := deps.Check(ctx, s.deps.client, s.deps.addr, pkgs)
	if err != nil {
		slog.Info("dependency check: asking failed", "repo", name, "err", err)
		return res, githost.Errf(githost.CodeDepsAsk, "The check couldn't be made: %s", err.Error())
	}
	res.Found = found
	return res, nil
}

func (s *Server) depsRoutes(api routes, on func(http.HandlerFunc) http.HandlerFunc) {
	api.HandleFunc("GET /api/git/repos/{name}/deps", on(func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if !s.git.Exists(name) {
			gitError(w, errNoRepo(name))
			return
		}
		res, ok := s.deps.get(name)
		if !ok {
			writeJSON(w, map[string]any{})
			return
		}
		writeJSON(w, map[string]any{"last": res})
	}))
	api.HandleFunc("POST /api/git/repos/{name}/deps/check", on(func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
		defer cancel()
		res, err := s.depsCheck(ctx, name)
		if err != nil {
			gitError(w, err)
			return
		}
		s.deps.put(name, res)
		what := "Checked the dependencies of " + name + " with osv.dev: nothing known against them"
		if n := len(res.Found); n > 0 {
			what = "Checked the dependencies of " + name + " with osv.dev: something is known against " + plural(n, "package")
		}
		s.record(AuditEntry{Who: userOf(r), Area: people.Code, What: what + via(r.Context())})
		writeJSON(w, map[string]any{"last": res})
	}))
}
