package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/githost"
)

// pullServer is a gateway with a repository "notes" whose branch "work"
// is one commit ahead of main, and a clone of it to push from.
func pullServer(t *testing.T) (s *Server, h http.Handler, work, remote string) {
	t.Helper()
	s, h = newGitServer(t, func(c *Config) { c.Dev = true })
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	if err := s.git.Create(t.Context(), "notes", ""); err != nil {
		t.Fatal(err)
	}
	work = t.TempDir()
	remote = srv.URL + "/git/notes.git"
	runGit(t, work, "init", "-q", "-b", "main")
	commit := func(file, msg string) {
		if err := os.WriteFile(filepath.Join(work, file), []byte(msg+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit(t, work, "add", "-A")
		runGit(t, work, "commit", "-q", "-m", msg)
	}
	commit("one", "one")
	runGit(t, work, "push", "-q", remote, "main")
	runGit(t, work, "checkout", "-q", "-b", "work")
	commit("two", "two")
	runGit(t, work, "push", "-q", remote, "work")
	return s, h, work, remote
}

func sendJSON(t *testing.T, h http.Handler, method, path, body string, v any) int {
	t.Helper()
	w := do(h, method, path, body, actor)
	if w.Code < 300 && v != nil {
		if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return w.Code
}

func TestPullRequestRoutes(t *testing.T) {
	s, h, _, _ := pullServer(t)
	const pulls = "/api/git/repos/notes/pulls"

	var cmp githost.Comparison
	if code := getJSON(t, h, "/api/git/repos/notes/compare?base=main&head=work", &cmp); code != http.StatusOK || cmp.Ahead != 1 || len(cmp.Files) != 1 {
		t.Fatalf("compare: %d %+v", code, cmp)
	}
	var list []githost.Pull
	if code := getJSON(t, h, pulls, &list); code != http.StatusOK || list == nil || len(list) != 0 {
		t.Fatalf("empty list: %d %v", code, list)
	}

	var p pullView
	if code := sendJSON(t, h, "POST", pulls, `{"title":"Add two","body":"Because.","head":"work"}`, &p); code != http.StatusCreated {
		t.Fatalf("open: %d", code)
	}
	if p.Number != 1 || p.Base != "main" || p.Author == "" || p.Changes.Ahead != 1 || len(p.Changes.Commits) != 1 {
		t.Errorf("opened: %+v", p)
	}
	if got := lastAudit(s).What; got != "Opened pull request 1 of notes (Add two), to bring work into main" {
		t.Errorf("audit: %q", got)
	}
	// Failures carry their code and a fitting status.
	for body, want := range map[string]int{
		`{"title":"Again","head":"work"}`: http.StatusConflict,
		`{"title":"","head":"work"}`:      http.StatusBadRequest,
		`{"title":"x","head":"gone"}`:     http.StatusNotFound,
		`not json`:                        http.StatusBadRequest,
	} {
		if w := do(h, "POST", pulls, body, actor); w.Code != want || !strings.Contains(w.Body.String(), "(CG-") {
			t.Errorf("%s: %d %s", body, w.Code, w.Body.String())
		}
	}
	if w := do(h, "GET", pulls+"/7", "", owner); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "CG-701") {
		t.Errorf("no such number: %d %s", w.Code, w.Body.String())
	}
	if w := do(h, "GET", pulls+"/x", "", owner); w.Code != http.StatusNotFound {
		t.Errorf("not a number: %d", w.Code)
	}

	// Edit, close, reopen: each is written down once.
	if code := sendJSON(t, h, "PUT", pulls+"/1", `{"title":"Add the second file"}`, &p); code != http.StatusOK || p.Title != "Add the second file" {
		t.Fatalf("edit: %d %+v", code, p)
	}
	if got := lastAudit(s).What; got != "Edited pull request 1 of notes (Add the second file)" {
		t.Errorf("audit: %q", got)
	}
	n := len(s.store.RecentAudit(50))
	if code := sendJSON(t, h, "PUT", pulls+"/1", `{"title":"Add the second file"}`, &p); code != http.StatusOK || len(s.store.RecentAudit(50)) != n {
		t.Errorf("an edit that changes nothing: %d", code)
	}
	if code := sendJSON(t, h, "PUT", pulls+"/1", `{"state":"closed"}`, &p); code != http.StatusOK || p.State != githost.PullClosed {
		t.Fatalf("close: %d %+v", code, p)
	}
	if got := lastAudit(s).What; got != "Closed pull request 1 of notes (Add the second file) without merging" {
		t.Errorf("audit: %q", got)
	}
	if code := sendJSON(t, h, "PUT", pulls+"/1", `{"state":"open"}`, &p); code != http.StatusOK || p.State != githost.PullOpen {
		t.Fatalf("reopen: %d %+v", code, p)
	}
	if w := do(h, "PUT", pulls+"/1", `{"state":"merged"}`, actor); w.Code != http.StatusConflict {
		t.Errorf("merging by state: %d", w.Code)
	}
	if code := getJSON(t, h, pulls, &list); code != http.StatusOK || len(list) != 1 || list[0].Events != nil {
		t.Errorf("list: %d %+v", code, list)
	}
}

func TestPullRequestFollowsPushes(t *testing.T) {
	s, h, work, remote := pullServer(t)
	const pulls = "/api/git/repos/notes/pulls"
	var p pullView
	if code := sendJSON(t, h, "POST", pulls, `{"title":"Add two","head":"work"}`, &p); code != http.StatusCreated {
		t.Fatalf("open: %d", code)
	}
	// More commits on the branch show up.
	runGit(t, work, "commit", "-q", "--allow-empty", "-m", "three")
	runGit(t, work, "push", "-q", remote, "work")
	if code := getJSON(t, h, pulls+"/1", &p); code != http.StatusOK || p.Changes.Ahead != 2 || p.State != githost.PullOpen {
		t.Fatalf("after a push: %d %+v", code, p.Pull)
	}
	// Merged on the computer and pushed: the pull request is merged, and
	// Activity says so by itself, in the pusher's name.
	runGit(t, work, "checkout", "-q", "main")
	runGit(t, work, "merge", "-q", "--no-ff", "-m", "merge work", "work")
	runGit(t, work, "push", "-q", remote, "main")
	const want = "Merged pull request 1 of notes (Add two): main now holds work"
	waitFor(t, "the merge in Activity", func() bool {
		for _, a := range s.store.RecentAudit(5) {
			if a.What == want && a.Who != "" {
				return true
			}
		}
		return false
	})
	if code := getJSON(t, h, pulls+"/1", &p); code != http.StatusOK || p.State != githost.PullMerged || p.Changes.Ahead != 2 || len(p.Changes.Files) != 1 {
		t.Errorf("merged: %d %+v", code, p)
	}
	if w := do(h, "PUT", pulls+"/1", `{"state":"closed"}`, actor); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "CG-707") {
		t.Errorf("closing a merged one: %d %s", w.Code, w.Body.String())
	}
}

func TestPullRequestMergeAndUndo(t *testing.T) {
	s, h, work, remote := pullServer(t)
	const pulls = "/api/git/repos/notes/pulls"
	var p pullView
	if code := sendJSON(t, h, "POST", pulls, `{"title":"Add two","head":"work"}`, &p); code != http.StatusCreated {
		t.Fatalf("open: %d", code)
	}
	if p.Merge == nil || !p.Merge.Clean || !p.Merge.Forward {
		t.Fatalf("merge check: %+v", p.Merge)
	}
	merge := func(method string) (int, Command) {
		return postGit(t, h, ActionReq{Action: "git_pull_merge", Args: map[string]string{"name": "notes", "number": "1", "method": method, "by": "someone-else"}})
	}
	if code, c := merge("rebase"); code != http.StatusBadRequest || !strings.Contains(c.Error, "CG-716") {
		t.Errorf("unknown way: %d %+v", code, c)
	}
	if w := do(h, "PUT", "/api/git/me", `{"name":"Sam Smith","emails":["sam@example.com"]}`, actor); w.Code >= 300 {
		t.Fatalf("profile: %d %s", w.Code, w.Body.String())
	}
	base := runGit(t, work, "rev-parse", "main")
	code, c := merge("merge")
	if code != http.StatusAccepted || c.State != "done" || c.Undo == nil || c.Undo.Action != "git_pull_unmerge" {
		t.Fatalf("merge: %d %+v", code, c)
	}
	a := lastAudit(s)
	if a.What != "Merged pull request 1 of notes with a merge commit" || a.UndoAction == nil || a.Who == "someone-else" {
		t.Errorf("audit: %+v", a)
	}
	p = pullView{}
	if code := getJSON(t, h, pulls+"/1", &p); code != http.StatusOK || p.State != githost.PullMerged || p.Method != githost.MergeCommit || p.Merge != nil {
		t.Fatalf("merged: %d %+v", code, p.Pull)
	}
	// The merge is in the name on the profile, never one the request gave.
	if ev := p.Events[len(p.Events)-1]; ev.Who == "someone-else" || ev.Kind != "merged" {
		t.Errorf("event: %+v", ev)
	}
	runGit(t, work, "fetch", "-q", remote, "main")
	if got := runGit(t, work, "log", "-1", "--format=%an <%ae> %s", "FETCH_HEAD"); got != "Sam Smith <sam@example.com> Merge pull request #1: Add two" {
		t.Errorf("merge commit as cloned: %s", got)
	}

	// Undo, from what Activity kept.
	if code, c := postGit(t, h, *a.UndoAction); code != http.StatusAccepted || c.State != "done" {
		t.Fatalf("undo: %d %+v", code, c)
	}
	if got := lastAudit(s).What; got != "Undid the merge of pull request 1 of notes" {
		t.Errorf("audit: %q", got)
	}
	if r, _ := s.git.Refs(t.Context(), "notes"); r["refs/heads/main"] != base {
		t.Errorf("main after undo: %v", r)
	}
	p = pullView{}
	if code := getJSON(t, h, pulls+"/1", &p); code != http.StatusOK || p.State != githost.PullOpen {
		t.Fatalf("after undo: %d %+v", code, p.Pull)
	}

	// Merged again as one commit; once it has been copied to GitHub the
	// undo is refused.
	if _, c := merge("squash"); c.State != "done" {
		t.Fatalf("squash: %+v", c)
	}
	r, _ := s.git.Refs(t.Context(), "notes")
	s.mirror.mu.Lock()
	s.mirror.f.Repos = map[string]MirrorRepo{"notes": {URL: "https://github.com/sam/notes"}}
	s.mirror.mu.Unlock()
	s.mirrorSave("notes", func(m *mirrorState) { m.Pushed = map[string]string{"refs/heads/main": r["refs/heads/main"]} })
	if _, c := postGit(t, h, ActionReq{Action: "git_pull_unmerge", Args: map[string]string{"name": "notes", "number": "1"}}); c.State != "failed" || !strings.Contains(c.Error, "CG-717") {
		t.Errorf("undo after a copy: %+v", c)
	}
	if _, c := merge("merge"); c.State != "failed" || !strings.Contains(c.Error, "CG-707") {
		t.Errorf("merging a merged one: %+v", c)
	}
}

func TestPullRequestClash(t *testing.T) {
	_, h, work, remote := pullServer(t)
	// main changes the file the branch added.
	runGit(t, work, "checkout", "-q", "main")
	if err := os.WriteFile(filepath.Join(work, "two"), []byte("another two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, work, "add", "-A")
	runGit(t, work, "commit", "-q", "-m", "main adds two as well")
	runGit(t, work, "push", "-q", remote, "main")
	var p pullView
	if code := sendJSON(t, h, "POST", "/api/git/repos/notes/pulls", `{"title":"Add two","head":"work"}`, &p); code != http.StatusCreated {
		t.Fatalf("open: %d", code)
	}
	if p.Merge == nil || p.Merge.Clean || len(p.Merge.Clashes) != 1 || p.Merge.Clashes[0] != "two" {
		t.Errorf("merge check: %+v", p.Merge)
	}
}
