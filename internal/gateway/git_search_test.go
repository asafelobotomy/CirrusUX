package gateway

import (
	"net/http"
	"strings"
	"testing"

	"cirrusux/internal/githost"
)

func TestGitSearchAndBlame(t *testing.T) {
	s, h := newGitServer(t)
	if err := s.git.Create(t.Context(), "notes", ""); err != nil {
		t.Fatal(err)
	}
	seedCommit(t, s, "notes")
	var found githost.Found
	if code := getJSON(t, h, "/api/git/search?q=ONE", &found); code != http.StatusOK || len(found.Repos) != 1 ||
		len(found.Repos[0].Matches) != 1 || found.Repos[0].Matches[0].Path != "a.txt" || found.Repos[0].Matches[0].Line != 1 {
		t.Fatalf("search: %d %+v", code, found)
	}
	if w := do(h, "GET", "/api/git/search?q=x", "", actor); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "CG-305") {
		t.Errorf("one letter: %d %s", w.Code, w.Body.String())
	}
	var b githost.Blame
	if code := getJSON(t, h, "/api/git/repos/notes/blame?path=a.txt", &b); code != http.StatusOK || len(b.Spans) != 1 || b.Spans[0].Lines != 1 || b.Commits[b.Spans[0].SHA].Subject != "first" {
		t.Fatalf("blame: %d %+v", code, b)
	}
	if w := do(h, "GET", "/api/git/search?q=one", "", nil); w.Code != http.StatusForbidden {
		t.Errorf("search without signing in: %d", w.Code)
	}
}
