package gateway

import (
	"net/http/httptest"
	"strings"
	"testing"

	"cirrusux/internal/githost"
)

func TestPullRequestsWithAToken(t *testing.T) {
	p := newPushRepo(t)
	p.push("main", map[string]string{"a.txt": "1"})
	p.push("work", map[string]string{"b.txt": "2"})
	basic := func(scope string) map[string]string {
		secret, _, err := p.s.gitTokens.Create("owner@example.com", scope, scope, "notes", 0)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", "/", nil)
		r.SetBasicAuth("x", secret)
		return map[string]string{"Authorization": r.Header.Get("Authorization")}
	}
	write, read := basic("read-write"), basic("read")
	asJSON := []string{"Content-Type", "application/json"}
	const at = "/git/notes/pulls"
	for _, c := range []struct {
		what, method, path, body string
		hdr                      map[string]string
		code                     int
		says                     string
	}{
		{"none yet", "GET", at, "", read, 200, "[]"},
		{"reading token opens", "POST", at, `{"title":"Add b","head":"work"}`, with(read, asJSON...), 403, "CG-104"},
		{"a form", "POST", at, `{"title":"Add b","head":"work"}`, with(write, "Content-Type", "text/plain"), 400, "CG-908"},
		{"another site's page", "PUT", at + "/1", `{"state":"closed"}`, with(write, append(asJSON, "Sec-Fetch-Site", "cross-site")...), 400, "CG-908"},
		{"open", "POST", at, `{"title":"Add b","head":"work"}`, with(write, asJSON...), 201, `"number":1`},
		{"open again", "POST", at, `{"title":"Add b","head":"work"}`, with(write, asJSON...), 409, "CG-705"},
		{"list", "GET", at, "", read, 200, `"title":"Add b"`},
		{"one, by the clone address", "GET", "/git/notes.git/pulls/1", "", read, 200, `"changes"`},
		{"none such", "GET", at + "/7", "", read, 404, "CG-701"},
		{"not a number", "GET", at + "/x", "", read, 404, "CG-701"},
		{"note", "POST", at + "/1/notes", `{"body":"Checked on the server."}`, with(write, asJSON...), 201, "Checked on the server."},
		{"reading token notes", "POST", at + "/1/notes", `{"body":"x"}`, with(read, asJSON...), 403, "CG-104"},
		{"edit", "PUT", at + "/1", `{"title":"Add b, at last"}`, with(write, asJSON...), 200, "Add b, at last"},
		{"close", "PUT", at + "/1", `{"state":"closed"}`, with(write, asJSON...), 200, `"state":"closed"`},
		{"merging isn't offered", "POST", at + "/1/merge", `{}`, with(write, asJSON...), 405, ""},
		{"nor deleting", "DELETE", at + "/1", "", write, 405, ""},
	} {
		w := do(p.h, c.method, c.path, c.body, c.hdr)
		if w.Code != c.code || !strings.Contains(w.Body.String(), c.says) {
			t.Errorf("%s: %d %s, want %d %q", c.what, w.Code, w.Body, c.code, c.says)
		}
	}
	if e := lastAudit(p.s); !strings.Contains(e.Who, "token") || !strings.HasPrefix(e.What, "Closed pull request 1 of notes") {
		t.Errorf("audit: %+v", e)
	}
	got, _ := p.s.git.Pull(t.Context(), "notes", 1)
	if len(got.Notes) != 1 || !strings.Contains(got.Notes[0].Who, "token") {
		t.Errorf("note: %+v", got.Notes)
	}
	// In the panel a note can be deleted too.
	if w := do(p.h, "DELETE", "/api/git/repos/notes/pulls/1/notes/1", "", actor); w.Code != 200 || strings.Contains(w.Body.String(), "Checked") {
		t.Errorf("delete a note: %d %s", w.Code, w.Body)
	}
	if w := do(p.h, "DELETE", "/api/git/repos/notes/pulls/1/notes/1", "", actor); w.Code != 404 || !strings.Contains(w.Body.String(), "CG-720") {
		t.Errorf("delete it twice: %d %s", w.Code, w.Body)
	}
}

func TestPushSaysWhereThePullRequestIs(t *testing.T) {
	p := newPushRepo(t)
	p.push("main", map[string]string{"a.txt": "1"})
	commit := func(branch, file string) {
		t.Helper()
		runGit(t, p.work, "checkout", "-q", "-B", branch)
		writeFile(t, p.work+"/"+file, file)
		runGit(t, p.work, "add", "-A")
		runGit(t, p.work, "commit", "-q", "-m", "Add "+file)
	}
	push := func(args ...string) string {
		t.Helper()
		out, ok := tryGit(t, p.work, append([]string{"push", "origin"}, args...)...)
		if !ok {
			t.Fatalf("push: %s", out)
		}
		return out
	}
	// A new branch is told where to open one.
	commit("fix/login", "b.txt")
	if out := push("HEAD:fix/login"); !strings.Contains(out, "Open a pull request for fix/login:") || !strings.Contains(out, "/#/git/notes/pulls/new/fix%2Flogin") {
		t.Errorf("a new branch: %s", out)
	}
	// Pushing more to it says nothing: there is still no pull request.
	commit("fix/login", "c.txt")
	if out := push("HEAD:fix/login"); strings.Contains(out, "pull request") {
		t.Errorf("a second push: %s", out)
	}
	// -o pr opens one, titled by the newest commit.
	commit("fix/login", "d.txt")
	if out := push("-o", "pr", "HEAD:fix/login"); !strings.Contains(out, "Opened pull request #1 for fix/login (Add d.txt):") || !strings.Contains(out, "/#/git/notes/pull/1") {
		t.Errorf("-o pr: %s", out)
	}
	got, err := p.s.git.Pull(t.Context(), "notes", 1)
	if err != nil || got.State != githost.PullOpen || got.Base != "main" || got.Head != "fix/login" || got.Title != "Add d.txt" {
		t.Fatalf("opened: %+v %v", got, err)
	}
	if e := lastAuditWith(p.s, "Opened pull request"); !strings.Contains(e, "with a push") {
		t.Errorf("audit: %q", e)
	}
	// From then on every push to it is told where it is, asked or not.
	commit("fix/login", "e.txt")
	if out := push("-o", "pr", "HEAD:fix/login"); !strings.Contains(out, "Pull request #1 for fix/login (Add d.txt):") || strings.Contains(out, "Opened") {
		t.Errorf("a push to a branch with one: %s", out)
	}
	// A title and a target can be given; main itself never gets one.
	runGit(t, p.work, "checkout", "-q", "main")
	commit("next", "f.txt")
	commit("more", "g.txt")
	out := push("-o", "pr.title=More for next", "-o", "pr.base=next", "next", "more")
	if !strings.Contains(out, "Opened pull request #2 for more (More for next)") || strings.Contains(out, "for next (") {
		t.Errorf("title and base: %s", out)
	}
	if got, _ := p.s.git.Pull(t.Context(), "notes", 2); got.Base != "next" || got.Head != "more" {
		t.Errorf("second: %+v", got)
	}
	// What can't be opened says why, and the push still stands.
	commit("same", "h.txt")
	runGit(t, p.work, "push", "-q", "origin", "same:main")
	if out := push("-o", "pr", "same"); !strings.Contains(out, "No pull request was opened for same") || !strings.Contains(out, "CG-704") {
		t.Errorf("nothing to merge: %s", out)
	}
}

// lastAuditWith is the newest Activity line that has part in it.
func lastAuditWith(s *Server, part string) string {
	entries := s.store.RecentAudit(50)
	for _, e := range entries {
		if strings.Contains(e.What, part) {
			return e.What
		}
	}
	return ""
}
