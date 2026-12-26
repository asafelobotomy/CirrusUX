package gateway

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Another website can't start a download or read the API; the panel, a
// typed address and a program that isn't a browser can.
func TestReadsFromAnotherSite(t *testing.T) {
	s, h := newGitServer(t, func(c *Config) { c.Dev = true })
	if err := s.git.Create(t.Context(), "notes", ""); err != nil {
		t.Fatal(err)
	}
	code := func(path, site string) int {
		r := httptest.NewRequest("GET", path, nil)
		if site != "" {
			r.Header.Set("Sec-Fetch-Site", site)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for _, path := range []string{"/api/files/download?path=/srv/a", "/api/files/view?path=/srv/a.jpg", "/api/files/thumb?path=/srv/a.jpg", "/api/git/repos/notes/archive", "/api/me"} {
		for _, site := range []string{"cross-site", "same-site"} {
			if got := code(path, site); got != http.StatusForbidden {
				t.Errorf("%s from %s: %d", path, site, got)
			}
		}
		for _, site := range []string{"same-origin", "none", ""} {
			if got := code(path, site); got == http.StatusForbidden {
				t.Errorf("%s from %q was refused", path, site)
			}
		}
	}
	if got := code("/", "cross-site"); got != http.StatusOK {
		t.Errorf("a link to the panel: %d", got)
	}
}
