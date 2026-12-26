package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGitHubList(t *testing.T) {
	p := newPushRepo(t) // has a repository called notes
	var asked []string
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path+"|"+r.Header.Get("Authorization"))
		if strings.HasPrefix(r.URL.Path, "/users/nobody/") {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode([]map[string]any{
			{"name": "Notes", "full_name": "me/Notes", "size": 12},
			{"name": "secret", "full_name": "me/secret", "private": true, "description": "mine"},
			{"name": "-odd", "full_name": "me/-odd", "fork": true},
		})
	}))
	defer hub.Close()
	p.s.mirror.gitHub.api = hub.URL

	if w := do(p.h, "GET", "/api/git/github/repos", "", actor); w.Code != http.StatusBadRequest {
		t.Errorf("no owner and no token: %d", w.Code)
	}
	if w := do(p.h, "GET", "/api/git/github/repos?owner=a/b", "", actor); w.Code != http.StatusBadRequest {
		t.Errorf("an odd owner: %d", w.Code)
	}
	if w := do(p.h, "GET", "/api/git/github/repos?owner=nobody", "", actor); w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "CG-425") {
		t.Errorf("an account that isn't there: %d %s", w.Code, w.Body)
	}
	var got struct {
		Repos []GitHubRepo
		Token bool
	}
	if code := getJSON(t, p.h, "/api/git/github/repos?owner=me", &got); code != http.StatusOK || len(got.Repos) != 3 || got.Token {
		t.Fatalf("%d %+v", code, got)
	}
	if r := got.Repos[0]; r.Name != "notes" || !r.Here || r.URL != "https://github.com/me/Notes" || r.KB != 12 {
		t.Errorf("%+v", r)
	}
	if r := got.Repos[2]; !r.Odd || !r.Fork || r.Here {
		t.Errorf("%+v", r)
	}
	if asked[len(asked)-1] != "/users/me/repos|" {
		t.Errorf("asked %q", asked[len(asked)-1])
	}
	// With the token set, one's own are listed, private ones too, and the
	// token goes to GitHub only as a header.
	do(p.h, "PUT", "/api/git/mirror/token", tokenBody, actor)
	if code := getJSON(t, p.h, "/api/git/github/repos", &got); code != http.StatusOK || !got.Token {
		t.Fatalf("%d %+v", code, got)
	}
	if last := asked[len(asked)-1]; !strings.HasPrefix(last, "/user/repos|Bearer github_pat_") {
		t.Errorf("asked %q", last)
	}
	for _, bad := range []string{
		`{"action":"git_import_github","args":{"name":"x","url":"https://example.com/me/x"}}`,
		`{"action":"git_import_github","args":{"name":"x","url":"https://github.com/me/x","copy":"yes"}}`,
	} {
		if w := do(p.h, "POST", "/api/actions", bad, actor); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
}
