package gateway

import (
	"net/http"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	if _, got := b.api("GET", "/api/me/signin", ""); !strings.Contains(got, `"canMake":true`) || !strings.Contains(got, `"needsCode":true`) {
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
	// An app connected with the home network password goes with it.
	if code, got := b.api("PUT", "/api/mcp", `{"on":true}`); code != 200 {
		t.Fatal(code, got)
	}
	if code, got := b.api("POST", "/api/mcp/apps", `{"name":"Desk","may":"look","days":30}`); code != http.StatusCreated {
		t.Fatal(code, got)
	}
	// So does a Git token.
	if s.gitTokens == nil {
		s.gitTokens = openGitTokens(filepath.Join(s.cfg.DataDir, "git-tokens.json"))
	}
	token, _, err := s.gitTokens.Create("local", "laptop", "read-write", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	page := b.want(b.do("GET", "/signin/next", "", nil).Body.String(), "Set up sign-in codes")
	// What the app is, and a way back that keeps the session they have.
	b.want(b.want(page, "An authenticator app is"), `<a href="/">Not now</a>`)
	if code, got := b.api("GET", "/api/me", ""); code != 200 || !strings.Contains(got, `"user":"local"`) {
		t.Fatalf("the way back: %d %s", code, got)
	}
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
	if n := len(s.mcp.read().Apps); n != 0 {
		t.Errorf("%d apps still connected", n)
	}
	if _, ok := s.gitTokens.Check(token); ok {
		t.Error("the home network password's Git token is still there")
	}
	// The home network password went off with that first sign-in.
	b = newBrowser(t, h)
	if code, _ := b.post("/signin", "shared", "1", "username", "local", "password", testPassword); code == 200 {
		t.Error("the home network password still opens the panel")
	}
	// Root's new one works, and can't make another account.
	if err := SetLocalPassword(s.cfg.DataDir, "a new home password"); err != nil {
		t.Fatal(err)
	}
	b = newBrowser(t, h)
	if _, got := b.post("/signin", "shared", "1", "username", "local", "password", "a new home password"); got != "signed in" {
		t.Fatal(got)
	}
	if code, _ := b.api("POST", "/api/me/account", `{"id":"bo","password":"`+samPassword+`"}`); code != http.StatusConflict {
		t.Errorf("a second account: %d", code)
	}
}

// Two logins in the settings: the second one's header, password, token and
// old invitation all open nothing.
func TestSecondLoginOpensNothing(t *testing.T) {
	cfg := testConfig()
	cfg.DataDir, cfg.AllowedUsers = t.TempDir(), []string{"ana@example.com", "bo@example.com"}
	st := people.Load(filepath.Join(cfg.DataDir, "people.json"), noBox(), cfg.AllowedUsers, false) // as 0.14.0 left it
	hash, err := HashLocalPassword(samPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Update("bo@example.com", func(p *people.Person) error {
		p.Password, p.Invite = hash, &people.Invite{Hash: hashToken("old-link"), Expires: time.Now().Add(time.Hour)}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	cfg.ManyPeople, cfg.Local = false, LocalConfig{Listen: ":8443", User: "local", Allow: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}}
	s, h := newTestServerWith(t, cfg)
	for login, want := range map[string]int{"ana@example.com": 200, "bo@example.com": 403} {
		if w := do(h, "GET", "/api/me", "", map[string]string{"Tailscale-User-Login": login}); w.Code != want {
			t.Errorf("%s: %d", login, w.Code)
		}
	}
	if _, ok := s.accessNow("bo@example.com"); ok {
		t.Error("the second login's tokens would still work")
	}
	if err := s.mcp.change(func(d *mcpDoc) error { d.On = true; return nil }); err != nil {
		t.Fatal(err)
	}
	key, _, err := s.mcp.addKey("bo@example.com", "Desk", mcpLook, 30)
	if err != nil {
		t.Fatal(err)
	}
	if w := do(h, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, bearer(key)); w.Code != http.StatusUnauthorized {
		t.Errorf("their app: %d", w.Code)
	}
	b := newBrowser(t, s.LocalHandler())
	if code, got := b.post("/signin", "username", "bo@example.com", "password", samPassword); code != http.StatusForbidden {
		t.Error(code, got)
	}
	if code, _ := b.post("/join/old-link", "new", "another long password", "again", "another long password"); code != http.StatusNotFound {
		t.Errorf("an old invitation: %d", code)
	}
}

// The panel makes no login accounts on the server, and offers no undo that would.
func TestNoNewServerAccounts(t *testing.T) {
	s, h := onePanel(t, "owner@example.com")
	if err := s.store.SaveSnapshot(accessSnap()); err != nil {
		t.Fatal(err)
	}
	if w := do(h, "POST", "/api/actions", `{"action":"account_create","args":{"user":"dave","role":"user"}}`, actor); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "one person") {
		t.Error(w.Code, w.Body)
	}
	if w := do(h, "GET", "/api/me", "", actor); !strings.Contains(w.Body.String(), `"cannot":["account_create"]`) {
		t.Error(w.Body)
	}
	s.record(AuditEntry{Who: "x", What: "Removed the account dave", Undo: "Undo", UndoAction: &ActionReq{Action: "account_create", Args: map[string]string{"user": "dave", "role": "user"}}})
	if w := do(h, "GET", "/api/changelog", "", actor); strings.Contains(w.Body.String(), "account_create") {
		t.Error("the log offers to make an account again")
	}
}

// Tokens of the home network password show in the owner's list while they
// work, and go when it is switched off, also by an earlier version.
func TestSharedTokens(t *testing.T) {
	cfg := testConfig()
	cfg.ManyPeople, cfg.Git, cfg.AllowedUsers, cfg.DataDir = false, true, []string{"owner@example.com"}, t.TempDir()
	cfg.GitDir = filepath.Join(cfg.DataDir, "git")
	cfg.Local = LocalConfig{Listen: ":8443", User: "local", Allow: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}}
	if err := SetLocalPassword(cfg.DataDir, testPassword); err != nil {
		t.Fatal(err)
	}
	s, h := newTestServerWith(t, cfg)
	if s.gitTokens == nil {
		t.Fatal("no Git hosting")
	}
	add := func(who string) (secret, id string) {
		secret, tok, err := s.gitTokens.Create(who, "of "+who, "read", "", 0)
		if err != nil {
			t.Fatal(err)
		}
		return secret, tok.ID
	}
	mine, _ := add("owner@example.com")
	_, id := add("local")
	if w := do(h, "GET", "/api/git/tokens", "", actor); !strings.Contains(w.Body.String(), "of local") || !strings.Contains(w.Body.String(), "of owner") {
		t.Error(w.Body)
	}
	if w := do(h, "DELETE", "/api/git/tokens/"+id, "", actor); w.Code != http.StatusNoContent {
		t.Error("the owner can't revoke it:", w.Code, w.Body)
	}
	add("local")
	if w := do(h, "PUT", "/api/people/shared", `{"on":false}`, actor); w.Code != http.StatusNoContent {
		t.Fatal(w.Code, w.Body)
	}
	if n := len(s.gitTokens.List("local")); n != 0 {
		t.Errorf("%d tokens left after switching off", n)
	}
	add("local") // as an earlier version left them
	s, _ = newTestServerWith(t, cfg)
	if n := len(s.gitTokens.List("local")); n != 0 {
		t.Errorf("%d tokens left after a restart", n)
	}
	if _, ok := s.gitTokens.Check(mine); !ok {
		t.Error("the owner's own token went too")
	}
}
