package gateway

import (
	"bufio"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/githost"
)

// Every kind a code can have is given an HTTP status.
func TestGitKindsHaveAStatus(t *testing.T) {
	for _, k := range []githost.Kind{githost.Invalid, githost.SignIn, githost.Denied, githost.NotFound, githost.Exists, githost.Busy,
		githost.TooLarge, githost.Unavailable, githost.Timeout, githost.Failed, githost.Internal} {
		if gitKindStatus[k] < 400 {
			t.Errorf("%s: no status", k)
		}
	}
	if code, msg := gitStatus(os.ErrPermission); code != http.StatusBadGateway || msg != "git failed (CG-904)" {
		t.Errorf("a failure without a code: %d %q", code, msg)
	}
}

func wantOutput(t *testing.T, what, out string, ok bool, want ...string) {
	t.Helper()
	if ok {
		t.Errorf("%s went through: %s", what, out)
	}
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("%s: git doesn't show %q:\n%s", what, w, out)
		}
	}
}

// What a person sees in their terminal when git's first request is
// refused, with the real git.
func TestGitShowsCodesOnConnecting(t *testing.T) {
	s, h := newGitServer(t)
	if err := s.git.Create(t.Context(), "notes", ""); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	read, _, _ := s.gitTokens.Create("owner@example.com", "reader", "read", "", 0)
	gone, _, _ := s.gitTokens.Create("gone@example.com", "old", "read", "", 0)
	address := func(token, path string) string {
		u, _ := url.Parse(srv.URL + "/git/" + path)
		u.User = url.UserPassword("git", token)
		return u.String()
	}
	work := t.TempDir()
	runGit(t, work, "init", "-q", "-b", "main")
	runGit(t, work, "commit", "-q", "--allow-empty", "-m", "one")

	for _, c := range []struct {
		what string
		args []string
		want string
	}{
		{"a wrong token", []string{"ls-remote", address("cxg_wrong", "notes.git")}, "CG-102"},
		{"a token whose owner was removed", []string{"ls-remote", address(gone, "notes.git")}, "CG-103"},
		{"a push with a read token", []string{"push", address(read, "notes.git"), "main"}, "remote: This token can only read (CG-104)"},
		{"a missing repository", []string{"ls-remote", address(read, "nope.git")}, "remote: There's no repository called nope (CG-301)"},
		{"an address without .git", []string{"ls-remote", address(read, "notes")}, "CG-909"},
	} {
		out, ok := tryGit(t, work, c.args...)
		wantOutput(t, c.what, out, ok, c.want)
	}
}

// Refusals git itself makes during a push get their code, in the
// terminal and in the Changelog.
func TestGitShowsCodesOnPush(t *testing.T) {
	s, work, remote := pushedRepo(t)
	first := runGit(t, work, "rev-parse", "main~1")

	out, ok := tryGit(t, work, "push", "--force", remote, first+":refs/heads/main", first+":refs/heads/other")
	wantOutput(t, "a forced push", out, ok, "non-fast-forward", "remote: CirrusUX CG-201: ", "/#/git/-/errors/CG-201")
	if strings.Count(out, "CirrusUX CG-") != 1 {
		t.Errorf("more than the one code: %s", out)
	}
	if got := lastAudit(s).What; got != "Pushed to notes: main (refused, CG-201), new branch other" {
		t.Errorf("audit: %q", got)
	}

	out, ok = tryGit(t, work, "push", remote, ":main")
	wantOutput(t, "deleting the default branch", out, ok, "remote: CirrusUX CG-202: ")

	out, ok = tryGit(t, work, "push", remote, "main:refs/heads/other/x")
	wantOutput(t, "a branch inside a branch", out, ok, "remote: CirrusUX CG-206: ")

	tree := runGit(t, work, "rev-parse", "main^{tree}")
	raw := filepath.Join(t.TempDir(), "commit")
	if err := os.WriteFile(raw, []byte("tree "+tree+"\ncommitter Test <test@example.com> 1700000000 +0000\n\nbroken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bad := runGit(t, work, "hash-object", "-t", "commit", "-w", "--literally", raw)
	out, ok = tryGit(t, work, "push", remote, bad+":refs/heads/bad")
	wantOutput(t, "a damaged commit", out, ok, "remote: CirrusUX CG-204: ")
	if got := lastAudit(s).What; got != "Pushed to notes: bad (refused, CG-204)" {
		t.Errorf("audit: %q", got)
	}

	// A push that works says nothing.
	runGit(t, work, "commit", "-q", "--allow-empty", "-m", "three")
	if out, ok := tryGit(t, work, "push", remote, "main"); !ok || strings.Contains(out, "CirrusUX") {
		t.Errorf("an ordinary push: %v %s", ok, out)
	}
}

// Failures after git's first request, of which it would show only an HTTP
// status, reach the terminal too.
func TestGitShowsCodesAfterConnecting(t *testing.T) {
	// Set before the server starts: it reads the limit on every request.
	s, work, remote := pushedRepo(t, func(c *Config) { c.GitMaxPush = 50 << 10 })
	junk := make([]byte, 200<<10)
	_, _ = rand.Read(junk)
	if err := os.WriteFile(filepath.Join(work, "junk"), junk, 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, work, "add", "-A")
	runGit(t, work, "commit", "-q", "-m", "junk")
	// Its size stated up front, then in chunks.
	out, ok := tryGit(t, work, "push", remote, "main")
	wantOutput(t, "a push over the limit", out, ok, "CIRRUS_GIT_MAX_PUSH_MB allows (CG-203)")
	out, ok = tryGit(t, work, "-c", "http.postBuffer=65536", "push", remote, "main")
	wantOutput(t, "a chunked push over the limit", out, ok, "CIRRUS_GIT_MAX_PUSH_MB allows (CG-203)")

	// A fetch: the repository goes away between git's requests.
	for _, protocol := range []string{"0", "2"} {
		away := false
		h := s.Handler()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost && !away {
				away = true
				if _, err := s.git.Delete(r.Context(), "notes"); err != nil {
					t.Error(err)
				}
			}
			h.ServeHTTP(w, r)
		}))
		out, ok = tryGit(t, t.TempDir(), "-c", "protocol.version="+protocol, "clone", srv.URL+"/git/notes.git", "c")
		srv.Close()
		wantOutput(t, "a clone of a deleted repository", out, ok, "There's no repository called notes (CG-301)")
		list, err := s.git.ListTrash()
		if err != nil || len(list) != 1 {
			t.Fatalf("trash: %v %v", list, err)
		}
		if _, err := s.git.Restore(t.Context(), list[0].ID); err != nil {
			t.Fatal(err)
		}
	}
}

// An answer that isn't what git sends is passed on unchanged.
func TestPushReportPassesOddAnswers(t *testing.T) {
	note := func([]githost.Code) []string { return []string{"note"} }
	refused := pktLine("\x01" + pktLine("unpack ok\n") + pktLine("ng refs/heads/x some new reason\n") + "0000")
	for in, want := range map[string]string{
		"":                              "",
		"00":                            "00",
		"not git at all":                "not git at all",
		"0003abc":                       "0003abc",
		"00ffshort":                     "00ffshort",
		pktLine("unpack ok\n") + "0000": pktLine("unpack ok\n") + "0000", // a client without a side channel
		refused + "0000":                refused + pktLine("\x02note\n") + "0000",
		refused + "0000more":            refused + pktLine("\x02note\n") + "0000more",
	} {
		w := httptest.NewRecorder()
		var p pushReport
		p.copy(w, bufio.NewReader(strings.NewReader(in)), note)
		if w.Body.String() != want {
			t.Errorf("%q came out as %q, want %q", in, w.Body.String(), want)
		}
	}
}

// Git words its reasons differently from version to version.
func TestRefuseCodeOfEveryGit(t *testing.T) {
	for why, want := range map[string]githost.Code{
		"failed to update ref": githost.CodeRefUpdate, "refname conflict": githost.CodeRefUpdate,
		"non-fast-forward": githost.CodeRewrite, "funny refname": githost.CodePushName, "hook declined": githost.CodePushRefused,
	} {
		if got := refuseCode(why); got != want {
			t.Errorf("%s: %s, want %s", why, got, want)
		}
	}
}
