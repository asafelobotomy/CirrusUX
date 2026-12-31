package gateway

import (
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"cirrusux/internal/people"
)

// newGitServer is the test server with Git hosting on.
func newGitServer(t *testing.T, tweak ...func(*Config)) (*Server, http.Handler) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git isn't installed")
	}
	dir := t.TempDir()
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg := testConfig()
	cfg.DataDir, cfg.Git, cfg.GitDir, cfg.GitMaxPush = dir, true, filepath.Join(dir, "git"), 64<<20
	for _, f := range tweak {
		f(&cfg)
	}
	foregroundGit(t, filepath.Join(cfg.DataDir, "git-home"))
	s := NewServer(cfg, store, testPower(), fstest.MapFS{"index.html": {Data: []byte("x")}})
	if s.git == nil {
		t.Fatal("git hosting didn't start")
	}
	return s, s.Handler()
}

// foregroundGit has git do its housekeeping before it finishes, for a git
// whose home is dir. In the background it could still be writing to a
// repository while the test's folder is deleted.
func foregroundGit(t *testing.T, dir string) string {
	t.Helper()
	conf := "[gc]\n\tautoDetach = false\n[maintenance]\n\tautoDetach = false\n"
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitconfig"), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// runGit runs a person's git in dir.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+foregroundGit(t, t.TempDir()), "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestGitService(t *testing.T) {
	q := func(s string) url.Values { v, _ := url.ParseQuery(s); return v }
	cases := []struct {
		rest, query, method string
		repo                string
		push, ok            bool
	}{
		{"notes.git/info/refs", "service=git-upload-pack", "GET", "notes", false, true},
		{"notes.git/info/refs", "service=git-receive-pack", "GET", "notes", true, true},
		{"notes.git/git-upload-pack", "", "POST", "notes", false, true},
		{"notes.git/git-receive-pack", "", "POST", "notes", true, true},
		{"notes.git/HEAD", "", "GET", "", false, false},
		{"notes.git/objects/info/packs", "", "GET", "", false, false},
		{"notes.git/info/refs", "", "GET", "", false, false},
		{"notes.git/info/refs", "service=git-upload-archive", "GET", "", false, false},
		{"notes.git/git-upload-pack", "", "GET", "", false, false},
		{"notes.git/info/refs", "service=git-upload-pack", "POST", "", false, false},
		{"notes/info/refs", "service=git-upload-pack", "GET", "", false, false},
	}
	for _, c := range cases {
		repo, push, ok := gitService(c.rest, q(c.query), c.method)
		if repo != c.repo || push != c.push || ok != c.ok {
			t.Errorf("%s %s?%s = %q %v %v", c.method, c.rest, c.query, repo, push, ok)
		}
	}
}

func TestGitHTTPBadPaths(t *testing.T) {
	s, h := newGitServer(t)
	if err := s.git.Create(t.Context(), "notes", ""); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/git/notes.git/HEAD", "/git/NOPE.git/info/refs?service=git-upload-pack",
		"/git/-x.git/info/refs?service=git-upload-pack", "/git/missing.git/info/refs?service=git-upload-pack"} {
		if w := do(h, "GET", p, "", owner); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	// The mux cleans dot-dot paths with a redirect away from /git/.
	if w := do(h, "GET", "/git/notes.git/../../etc/passwd", "", owner); w.Code != http.StatusTemporaryRedirect || w.Header().Get("Location") != "/etc/passwd" {
		t.Errorf("dot-dot: %d %v", w.Code, w.Header())
	}
	if w := do(h, "GET", "/git/notes.git/info/refs?service=git-upload-pack", "", owner); w.Code != http.StatusOK ||
		!strings.Contains(w.Header().Get("Content-Type"), "git-upload-pack-advertisement") {
		t.Errorf("signed-in refs: %d %v", w.Code, w.Header())
	}
}

// Tailscale names the person on every request a browser makes, so a page
// of another site must not get to post to git's own address as them.
func TestGitHTTPCrossSite(t *testing.T) {
	s, h := newGitServer(t)
	if err := s.git.Create(t.Context(), "notes", ""); err != nil {
		t.Fatal(err)
	}
	for _, service := range []string{"git-receive-pack", "git-upload-pack"} {
		for _, site := range []string{"cross-site", "same-site"} {
			hdr := map[string]string{"Tailscale-User-Login": "Owner@Example.com", "Sec-Fetch-Site": site, "Content-Type": "text/plain"}
			if w := do(h, "POST", "/git/notes.git/"+service, "0000", hdr); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "cross-site") {
				t.Errorf("%s from a %s page: %d %q", service, site, w.Code, w.Body.String())
			}
		}
	}
	// git sends no such header, and the panel's own pages are the same site.
	for _, site := range []string{"", "same-origin", "none"} {
		hdr := map[string]string{"Tailscale-User-Login": "Owner@Example.com", "Content-Type": "application/x-git-upload-pack-request"}
		if site != "" {
			hdr["Sec-Fetch-Site"] = site
		}
		if w := do(h, "POST", "/git/notes.git/git-upload-pack", "0000", hdr); w.Code == http.StatusForbidden {
			t.Errorf("git's own request (Sec-Fetch-Site %q) was refused: %q", site, w.Body.String())
		}
	}
}

// Every answer says that no other site's page may load it.
func TestResourcePolicy(t *testing.T) {
	_, h := newGitServer(t)
	for _, p := range []string{"/", "/api/me", "/git/notes.git/info/refs?service=git-upload-pack"} {
		if got := do(h, "GET", p, "", owner).Header().Get("Cross-Origin-Resource-Policy"); got != "same-origin" {
			t.Errorf("%s: Cross-Origin-Resource-Policy %q", p, got)
		}
	}
}

func TestGitHTTPTokenRules(t *testing.T) {
	s, h := newGitServer(t)
	if err := s.git.Create(t.Context(), "notes", ""); err != nil {
		t.Fatal(err)
	}
	refs := "/git/notes.git/info/refs?service="
	basic := func(secret string) map[string]string {
		r := httptest.NewRequest("GET", "/", nil)
		r.SetBasicAuth("git", secret)
		return map[string]string{"Authorization": r.Header.Get("Authorization")}
	}
	w := do(h, "GET", refs+"git-upload-pack", "", nil)
	if w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") != `Basic realm="CirrusUX Git"` {
		t.Errorf("no credentials: %d %v", w.Code, w.Header())
	}
	if w := do(h, "GET", refs+"git-upload-pack", "", basic("cxg_wrong")); w.Code != http.StatusUnauthorized {
		t.Errorf("wrong token: %d", w.Code)
	}
	read, _, _ := s.gitTokens.Create("owner@example.com", "reader", "read", "", 0)
	if w := do(h, "GET", refs+"git-upload-pack", "", basic(read)); w.Code != http.StatusOK {
		t.Errorf("read token fetch: %d", w.Code)
	}
	if w := do(h, "GET", refs+"git-receive-pack", "", basic(read)); w.Code != http.StatusForbidden || strings.TrimSpace(w.Body.String()) != "This token can only read (CG-104)" {
		t.Errorf("read token push: %d %q", w.Code, w.Body.String())
	}
	rw, _, _ := s.gitTokens.Create("owner@example.com", "ci", "read-write", "", 0)
	if w := do(h, "GET", refs+"git-receive-pack", "", basic(rw)); w.Code != http.StatusOK {
		t.Errorf("read-write push refs: %d", w.Code)
	}
	if err := s.people.Add(people.Person{ID: "someone", Role: people.Owner, Tailscale: "someone@example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := s.people.Update("owner@example.com", func(p *people.Person) error { p.Off = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if w := do(h, "GET", refs+"git-upload-pack", "", basic(rw)); w.Code != http.StatusUnauthorized {
		t.Errorf("owner no longer allowed: %d", w.Code)
	}
	// The identity header only counts from a trusted proxy and for an
	// allowed user.
	if w := do(h, "GET", refs+"git-upload-pack", "", owner); w.Code != http.StatusUnauthorized {
		t.Errorf("header of a user who isn't allowed: %d", w.Code)
	}
}

func TestGitCloneAndPush(t *testing.T) {
	s, h := newGitServer(t)
	if err := s.git.Create(t.Context(), "notes", ""); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h) // from 127.0.0.1, which isn't a trusted proxy: the token signs in
	defer srv.Close()
	secret, _, _ := s.gitTokens.Create("owner@example.com", "ci", "read-write", "", 0)
	u, _ := url.Parse(srv.URL + "/git/notes.git")
	u.User = url.UserPassword("git", secret)

	work := t.TempDir()
	runGit(t, work, "-c", "init.defaultBranch=main", "clone", "-q", u.String(), ".")
	if err := os.WriteFile(filepath.Join(work, "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Over 1 MiB, so git sends the push chunked.
	big := make([]byte, 3<<20)
	_, _ = rand.Read(big)
	if err := os.WriteFile(filepath.Join(work, "big.bin"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, work, "add", "-A")
	runGit(t, work, "commit", "-q", "-m", "First")
	runGit(t, work, "push", "-q", "origin", "HEAD:main")
	sha := runGit(t, work, "rev-parse", "HEAD")

	r, err := s.git.Info(t.Context(), "notes")
	if err != nil || len(r.Branches) != 1 || r.Branches[0].Commit != sha {
		t.Fatalf("after push: %+v %v", r.Branches, err)
	}
	found := false
	for _, e := range s.store.RecentAudit(5) {
		found = found || e.What == "Pushed to notes: new branch main" && e.Who == `token "ci" of owner@example.com`
	}
	if !found {
		t.Errorf("no push in the audit log: %+v", s.store.RecentAudit(5))
	}
	// A second clone fetches it back.
	again := t.TempDir()
	runGit(t, again, "clone", "-q", u.String(), ".")
	if got := runGit(t, again, "rev-parse", "HEAD"); got != sha {
		t.Errorf("clone got %s, want %s", got, sha)
	}
}

// A flood of requests from one address pushes out its own, not the one a
// person elsewhere is about to answer.
func TestPendingAsksFlood(t *testing.T) {
	var m map[string]mcpAsk
	putAsk(&m, "mine", mcpAsk{from: "100.64.0.2"}, time.Minute)
	for i := range 3 * maxMCPPending {
		putAsk(&m, "flood"+strconv.Itoa(i), mcpAsk{from: "100.64.0.9"}, time.Minute)
	}
	if _, ok := m["mine"]; !ok || len(m) > maxMCPPending {
		t.Errorf("the real request was pushed out, or the list grew: %d kept", len(m))
	}
}
