package gateway

import (
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"cirrusux/internal/people"
)

// onePanel is the panel as it ships: for one person.
func onePanel(t *testing.T, logins ...string) (*Server, http.Handler) {
	t.Helper()
	cfg := testConfig()
	cfg.ManyPeople, cfg.AllowedUsers, cfg.DataDir = false, logins, t.TempDir()
	cfg.Local = LocalConfig{Listen: ":8443", User: "local", Allow: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}}
	if err := SetLocalPassword(cfg.DataDir, testPassword); err != nil {
		t.Fatal(err)
	}
	return newTestServerWith(t, cfg)
}

func TestOnlyTheOwner(t *testing.T) {
	s, h := onePanel(t, "owner@example.com")
	if w := do(h, "GET", "/api/me", "", actor); w.Code != 200 || !strings.Contains(w.Body.String(), `"onePerson":true`) {
		t.Fatal(w.Code, w.Body)
	}
	for _, x := range [][3]string{
		{"POST", "/api/people", `{"id":"sam","role":"member","password":"correct horse battery"}`},
		{"POST", "/api/people", `{"id":"sam","role":"owner","password":"correct horse battery"}`},
		{"POST", "/api/people/owner@example.com/invite", ""},
		{"PUT", "/api/people/roles", `{}`},
		{"PUT", "/api/people/owner@example.com", `{"role":"admin"}`},
		{"POST", "/api/me/account", `{"id":"sam","password":"correct horse battery"}`},
	} {
		if w := do(h, x[0], x[1], x[2], actor); w.Code != http.StatusForbidden && w.Code != http.StatusConflict {
			t.Errorf("%s %s: %d %s", x[0], x[1], w.Code, w.Body)
		}
	}
	if _, err := s.AddPerson("x", PersonEdit{ID: "sam"}); err == nil {
		t.Error("someone was added past the routes")
	}
	// Someone else on the tailnet is refused, and doesn't get to ask.
	if w := do(h, "GET", "/", "", map[string]string{"Tailscale-User-Login": "kim@example.com"}); w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "asked") {
		t.Error(w.Code, w.Body)
	}
	if n := len(s.people.People()); n != 1 || len(s.people.Requests()) != 0 {
		t.Errorf("%d people, %d requests", n, len(s.people.Requests()))
	}
}

// An account from when there were roles can't sign in with its password.
func TestOldAccountsStayOut(t *testing.T) {
	s, _ := onePanel(t, "owner@example.com")
	s.people.One = false
	person(t, s, "sam", func(p *people.Person) { p.Role = people.Admin })
	s.people.One = true
	b := newBrowser(t, s.LocalHandler())
	if code, got := b.post("/signin", "username", "sam", "password", samPassword); code != http.StatusForbidden {
		t.Error(code, got)
	}
	if code, _ := b.api("GET", "/api/me", ""); code != http.StatusUnauthorized {
		t.Error(code)
	}
}

// A panel set up with only the shared password: its holder makes the one
// account, sets up codes, and can add their Tailscale login later.
func TestOwnerMakesTheirAccount(t *testing.T) {
	s, front := onePanel(t)
	h := s.LocalHandler()
	b := newBrowser(t, h)
	b.post("/signin", "password", testPassword)
	if _, got := b.api("GET", "/api/me/signin", ""); !strings.Contains(got, `"canMake":true`) {
		t.Fatal(got)
	}
	for _, bad := range []string{`{"id":"local","password":"` + samPassword + `"}`, `{"id":"ana","password":"short"}`, `{"id":"","password":"` + samPassword + `"}`} {
		if code, got := b.api("POST", "/api/me/account", bad); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", bad, code, got)
		}
	}
	if code, got := b.api("POST", "/api/me/account", `{"id":"ana","name":"Ana","password":"`+samPassword+`"}`); code != http.StatusCreated || !strings.Contains(got, "/signin/next") {
		t.Fatal(code, got)
	}
	page := b.want(b.do("GET", "/signin/next", "", nil).Body.String(), "Set up codes")
	secret := strings.ReplaceAll(secretRe.FindStringSubmatch(page)[1], " ", "")
	b.post("/signin/next", "code", codeNow(t, secret, 0))
	if _, got := b.post("/signin/next", "saved", "1"); got != "signed in" {
		t.Fatal(got)
	}
	if _, got := b.api("GET", "/api/me", ""); !strings.Contains(got, `"user":"ana"`) || !strings.Contains(got, `"role":"owner"`) {
		t.Fatal(got)
	}
	ts := map[string]string{"Tailscale-User-Login": "ana@example.com"}
	if w := do(front, "GET", "/api/me", "", ts); w.Code != http.StatusForbidden {
		t.Fatalf("before the login is added: %d", w.Code)
	}
	if code, got := b.api("PUT", "/api/people/ana", `{"tailscale":"Ana@example.com"}`); code != 200 {
		t.Fatal(code, got)
	}
	if w := do(front, "GET", "/api/me", "", ts); w.Code != 200 {
		t.Errorf("after: %d", w.Code)
	}
	// The shared password can't make another.
	b = newBrowser(t, h)
	b.post("/signin", "shared", "1", "username", "local", "password", testPassword)
	if code, _ := b.api("POST", "/api/me/account", `{"id":"bo","password":"`+samPassword+`"}`); code != http.StatusConflict {
		t.Errorf("a second account: %d", code)
	}
}
