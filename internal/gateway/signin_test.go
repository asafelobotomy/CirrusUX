package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/people"
)

// browser keeps cookies between forms, as one would.
type browser struct {
	t    *testing.T
	h    http.Handler
	jar  map[string]string
	addr string
}

func newBrowser(t *testing.T, h http.Handler) *browser {
	return &browser{t: t, h: h, jar: map[string]string{}, addr: "192.0.2.1:1234"}
}

func (b *browser) do(method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = b.addr
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	for k, v := range b.jar {
		r.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	w := httptest.NewRecorder()
	b.h.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		if b.jar[c.Name] = c.Value; c.MaxAge < 0 {
			delete(b.jar, c.Name)
		}
	}
	return w
}

// post sends a form and follows where it leads.
func (b *browser) post(path string, form ...string) (int, string) {
	b.t.Helper()
	v := url.Values{}
	for i := 0; i+1 < len(form); i += 2 {
		v.Set(form[i], form[i+1])
	}
	w := b.do("POST", path, v.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Origin": "http://example.com"})
	for i := 0; w.Code == http.StatusSeeOther && i < 5; i++ {
		if w.Header().Get("Location") == "/" {
			return 200, "signed in"
		}
		w = b.do("GET", w.Header().Get("Location"), "", nil)
	}
	return w.Code, w.Body.String()
}

func (b *browser) api(method, path, body string) (int, string) {
	w := b.do(method, path, body, map[string]string{"X-Cirrus-Request": "1", "Origin": "http://example.com"})
	return w.Code, w.Body.String()
}

func (b *browser) want(in, what string) string {
	b.t.Helper()
	if !strings.Contains(in, what) {
		b.t.Fatalf("no %q in:\n%s", what, in[strings.Index(in, "<body>")+1:])
	}
	return in
}

const samPassword = "correct horse battery"

func person(t *testing.T, s *Server, id string, change func(*people.Person)) {
	t.Helper()
	h, err := HashLocalPassword(samPassword)
	if err != nil {
		t.Fatal(err)
	}
	p := people.Person{ID: id, Role: people.Member, Password: h}
	if change != nil {
		change(&p)
	}
	if err := s.people.Add(p); err != nil {
		t.Fatal(err)
	}
}

func setRules(t *testing.T, s *Server, f func(*people.Rules)) {
	t.Helper()
	r := s.people.Rules()
	f(&r)
	if err := s.people.SetRules(r); err != nil {
		t.Fatal(err)
	}
}

var secretRe = regexp.MustCompile(`<code>([A-Z2-7 ]+)</code>`)

// codeNow is what an authenticator app shows for a secret, now or later.
func codeNow(t *testing.T, secret string, later time.Duration) string {
	t.Helper()
	for n := range 1_000_000 {
		c := []byte("000000")
		for i, x := 5, n; i >= 0; i, x = i-1, x/10 {
			c[i] = byte('0' + x%10)
		}
		if people.CheckCode(secret, string(c), time.Now().Add(later).Unix()/30-1, time.Now().Add(later)) == time.Now().Add(later).Unix()/30 {
			return string(c)
		}
	}
	t.Fatal("no code")
	return ""
}

// From an owner's link to a session: a password, an app, recovery codes.
func TestJoinByLink(t *testing.T) {
	_, h := localServer(t, true)
	boss := newBrowser(t, h)
	boss.post("/signin", "password", testPassword)
	if code, b := boss.api("POST", "/api/people", `{"id":"sam","name":"Sam","role":"member"}`); code != http.StatusCreated {
		t.Fatal(code, b)
	}
	code, b := boss.api("POST", "/api/people/sam/invite", "")
	var inv struct{ Path, Base string }
	if code != 200 || json.Unmarshal([]byte(b), &inv) != nil || inv.Base != "https://example.com" {
		t.Fatal(code, b)
	}
	if _, list := boss.api("GET", "/api/people", ""); strings.Contains(list, strings.TrimPrefix(inv.Path, "/join/")) || strings.Contains(list, "pbkdf2") || !strings.Contains(list, `"invited":"20`) {
		t.Errorf("the list: %s", list)
	}

	sam := newBrowser(t, h)
	sam.want(sam.do("GET", inv.Path, "", nil).Body.String(), "Hello Sam")
	if _, b := sam.post(inv.Path, "new", samPassword, "again", "something else"); !strings.Contains(b, "The two passwords") {
		t.Error(b)
	}
	_, page := sam.post(inv.Path, "new", samPassword, "again", samPassword)
	sam.want(page, "Set up codes")
	if code, _ := sam.api("GET", "/api/me", ""); code != http.StatusUnauthorized {
		t.Fatalf("in before the codes were set up: %d", code)
	}
	secret := strings.ReplaceAll(secretRe.FindStringSubmatch(page)[1], " ", "")
	_, page = sam.post("/signin/next", "code", "000000")
	sam.want(page, "right")
	_, page = sam.post("/signin/next", "code", codeNow(t, secret, 0))
	sam.want(page, "Keep these recovery codes")
	recovery := regexp.MustCompile(`<li>([a-z0-9-]+)</li>`).FindAllStringSubmatch(page, -1)
	if len(recovery) != people.RecoveryCodes {
		t.Fatal(page)
	}
	if _, b := sam.post("/signin/next", "saved", "1"); b != "signed in" {
		t.Fatal(b)
	}
	if code, b := sam.api("GET", "/api/me", ""); code != 200 || !strings.Contains(b, `"user":"sam"`) || !strings.Contains(b, `"role":"member"`) {
		t.Error(code, b)
	}
	if code, _ := sam.api("GET", "/api/people", ""); code != http.StatusForbidden {
		t.Errorf("a member reads the People page: %d", code)
	}
	// The link worked once.
	if w := newBrowser(t, h).do("GET", inv.Path, "", nil); w.Code != http.StatusNotFound {
		t.Errorf("the link again: %d", w.Code)
	}

	// Elsewhere, the password alone isn't enough, a recovery code works once.
	for i, want := range []string{"signed in", "right"} {
		b := newBrowser(t, h)
		_, page := b.post("/signin", "username", " Sam ", "password", samPassword)
		b.want(page, "Enter your code")
		if code, _ := b.api("GET", "/api/me", ""); code != http.StatusUnauthorized {
			t.Error("in without a code")
		}
		if _, got := b.post("/signin/next", "code", recovery[0][1]); !strings.Contains(got, want) {
			t.Errorf("recovery code, use %d: %s", i+1, got)
		}
	}

	// Switched off: out at once, everywhere.
	if code, b := boss.api("PUT", "/api/people/sam", `{"off":true}`); code != 200 {
		t.Fatal(code, b)
	}
	if code, _ := sam.api("GET", "/api/me", ""); code != http.StatusUnauthorized {
		t.Errorf("switched off and still in: %d", code)
	}
}

func TestTemporaryPassword(t *testing.T) {
	s, h := localServer(t, true)
	setRules(t, s, func(r *people.Rules) { r.TwoStep = "admins" })
	person(t, s, "sam", func(p *people.Person) { p.MustChange = true })
	b := newBrowser(t, h)
	_, page := b.post("/signin", "username", "sam", "password", samPassword)
	b.want(page, "Choose a password of your own")
	_, page = b.post("/signin/next", "new", samPassword, "again", samPassword)
	b.want(page, "choose another")
	if _, got := b.post("/signin/next", "new", "a brand new password", "again", "a brand new password"); got != "signed in" {
		t.Fatal(got)
	}
	if p, _ := s.people.Get("sam"); p.MustChange {
		t.Error("asked again next time")
	}
	// A password an owner sets later signs them out.
	if _, err := s.AddPerson("x", PersonEdit{ID: "local"}); err == nil {
		t.Error("an account took the shared password's name")
	}
	boss := newBrowser(t, h)
	boss.post("/signin", "password", testPassword)
	boss.api("PUT", "/api/people/sam", `{"password":"yet another password"}`)
	if code, _ := b.api("GET", "/api/me", ""); code != http.StatusUnauthorized {
		t.Errorf("after a reset: %d", code)
	}
}

func TestRulesHoldForOpenSessions(t *testing.T) {
	s, h := localServer(t, true)
	setRules(t, s, func(r *people.Rules) { r.TwoStep = "optional" })
	person(t, s, "sam", nil)
	in := func(addr string, form ...string) *browser {
		b := newBrowser(t, h)
		b.addr = addr
		if _, got := b.post("/signin", append(form, "username", "sam", "password", samPassword)...); got != "signed in" {
			t.Fatal(got)
		}
		return b
	}
	ok := func(b *browser) bool { code, _ := b.api("GET", "/api/me", ""); return code == 200 }
	b, trusted := in("192.0.2.7:1"), in("192.0.2.7:1", "trust", "1")
	if !ok(b) || !ok(trusted) {
		t.Fatal("not signed in")
	}
	now := time.Now().Add(13 * time.Hour)
	s.local.now = func() time.Time { return now }
	if ok(b) || !ok(trusted) {
		t.Error("only the device to remember stays longer than 12 hours")
	}
	now = now.Add(7 * 24 * time.Hour)
	if ok(trusted) {
		t.Error("a trusted device outstayed the rule")
	}
	s.local.now = time.Now
	b = in("192.0.2.7:1")
	setRules(t, s, func(r *people.Rules) { r.TwoStep = "everyone" })
	if ok(b) {
		t.Error("a session without a code outlived the rule that asks for one")
	}
	setRules(t, s, func(r *people.Rules) { r.TwoStep = "optional"; r.Where = "home" })
	b = in("192.0.2.7:1")
	s.cfg.Local.Allow = append(s.cfg.Local.Allow, tailnet...)
	b.addr = "100.100.1.2:1"
	if ok(b) {
		t.Error("a password session works from the tailnet")
	}
	if _, page := b.post("/signin", "username", "sam", "password", samPassword); !strings.Contains(page, "at home only") {
		t.Error(page)
	}
	b.addr = "192.0.2.7:1"
	setRules(t, s, func(r *people.Rules) { r.Password = false })
	if ok(b) {
		t.Error("passwords are off and one still works")
	}
	if _, page := b.post("/signin", "username", "sam", "password", samPassword); page == "signed in" {
		t.Error("signed in with passwords off")
	}
}

func TestWrongTries(t *testing.T) {
	s, h := localServer(t, true)
	setRules(t, s, func(r *people.Rules) { r.TwoStep = "optional"; r.Wrong = "lock" })
	person(t, s, "sam", nil)
	boss := newBrowser(t, h)
	boss.post("/signin", "password", testPassword)
	// From five places, so it is the account that is counted.
	for i := range failsFree {
		b := newBrowser(t, h)
		b.addr = "192.0.2." + string(rune('1'+i)) + "0:1"
		if code, _ := b.post("/signin", "username", "sam", "password", "nope nope nope"); code != http.StatusUnauthorized {
			t.Fatal(i, code)
		}
	}
	if p, _ := s.people.Get("sam"); !p.Locked {
		t.Fatal("not locked")
	}
	b := newBrowser(t, h)
	if code, _ := b.post("/signin", "username", "sam", "password", samPassword); code == 200 {
		t.Error("a locked account let someone in")
	}
	if code, _ := boss.api("POST", "/api/people/sam/reset", `{}`); code != 200 {
		t.Fatal(code)
	}
	if _, got := b.post("/signin", "username", "sam", "password", samPassword); got != "signed in" {
		t.Errorf("after unlocking: %s", got)
	}
	// A name there isn't looks just like a wrong password.
	_, one := newBrowser(t, h).post("/signin", "username", "zed", "password", "nope nope nope")
	_, two := newBrowser(t, h).post("/signin", "username", "sam", "password", "nope nope nope")
	if strings.ReplaceAll(one, "zed", "sam") != two {
		t.Error("the page tells which names there are")
	}
}

func TestTheOnlyOwnerIsNeverLocked(t *testing.T) {
	s, h := localServer(t, false)
	person(t, s, "ana", func(p *people.Person) { p.Role = people.Owner })
	if err := s.people.Remove("owner@example.com"); err != nil {
		t.Fatal(err)
	}
	setRules(t, s, func(r *people.Rules) { r.Wrong = "lock" })
	for range failsFree {
		newBrowser(t, h).post("/signin", "username", "ana", "password", "nope nope nope")
	}
	if p, _ := s.people.Get("ana"); p.Locked {
		t.Error("the only owner was locked out")
	}
	if wait := s.local.waiting(remoteAddr(httptest.NewRequest("GET", "/", nil)), "ana"); wait < 59*time.Minute {
		t.Errorf("waits %v", wait)
	}
}

func TestSharedPasswordOff(t *testing.T) {
	s, h := localServer(t, true)
	boss := newBrowser(t, h)
	boss.post("/signin", "password", testPassword)
	if code, b := boss.api("PUT", "/api/people/shared", `{"on":false}`); code != http.StatusNoContent {
		t.Fatal(code, b)
	}
	if code, _ := boss.api("GET", "/api/me", ""); code != http.StatusUnauthorized {
		t.Error("its sessions go on")
	}
	if code, _ := newBrowser(t, h).post("/signin", "password", testPassword); code == 200 {
		t.Error("it still signs in")
	}
	// Root sets a new one on the server: the way back.
	if err := SetLocalPassword(s.cfg.DataDir, "a new shared password"); err != nil {
		t.Fatal(err)
	}
	if _, got := newBrowser(t, h).post("/signin", "password", "a new shared password"); got != "signed in" {
		t.Error(got)
	}
}

func TestOwnSignIn(t *testing.T) {
	s, h := localServer(t, true)
	setRules(t, s, func(r *people.Rules) { r.TwoStep = "optional" })
	person(t, s, "sam", nil)
	b, other := newBrowser(t, h), newBrowser(t, h)
	b.post("/signin", "username", "sam", "password", samPassword)
	other.post("/signin", "username", "sam", "password", samPassword)
	if code, _ := b.api("PUT", "/api/me/password", `{"current":"wrong","new":"my next password"}`); code != http.StatusForbidden {
		t.Errorf("without the current one: %d", code)
	}
	if code, got := b.api("PUT", "/api/me/password", `{"current":"`+samPassword+`","new":"my next password"}`); code != http.StatusNoContent {
		t.Fatal(code, got)
	}
	if code, _ := b.api("GET", "/api/me", ""); code != 200 {
		t.Error("signed out where the password was changed")
	}
	if code, _ := other.api("GET", "/api/me", ""); code != http.StatusUnauthorized {
		t.Error("still signed in elsewhere")
	}
	_, got := b.api("POST", "/api/me/totp", "")
	var start struct{ Secret, QR string }
	if json.Unmarshal([]byte(got), &start) != nil || !strings.HasPrefix(start.QR, "<svg") {
		t.Fatal(got)
	}
	code, got := b.api("PUT", "/api/me/totp", `{"secret":"`+start.Secret+`","code":"`+codeNow(t, start.Secret, 0)+`","password":"my next password"}`)
	var on struct{ Codes []string }
	if code != 200 || json.Unmarshal([]byte(got), &on) != nil || len(on.Codes) != people.RecoveryCodes {
		t.Fatal(code, got)
	}
	if code, _ := b.api("GET", "/api/me", ""); code != 200 {
		t.Error("turning codes on signed this browser out")
	}
	if code, got = b.api("POST", "/api/me/recovery", `{"code":"`+on.Codes[0]+`"}`); code != 200 || strings.Contains(got, on.Codes[1]) {
		t.Error(code, got)
	}
	if code, _ = b.api("DELETE", "/api/me/totp", `{"code":"`+on.Codes[1]+`"}`); code != http.StatusForbidden {
		t.Errorf("an old recovery code turned codes off: %d", code)
	}
	// The shared password has no sign-in of its own to change.
	boss := newBrowser(t, h)
	boss.post("/signin", "password", testPassword)
	if code, _ := boss.api("PUT", "/api/me/password", `{"new":"my next password"}`); code != http.StatusConflict {
		t.Errorf("shared: %d", code)
	}
}

func TestAskingToBeLetIn(t *testing.T) {
	s, h := newTestServer(t)
	zoe := map[string]string{"Tailscale-User-Login": "Zoe@Example.com", "Tailscale-User-Name": "=?utf-8?q?Zo=C3=AB?="}
	if w := do(h, "GET", "/api/state", "", zoe); w.Code != http.StatusForbidden || len(s.people.Requests()) != 0 {
		t.Errorf("an API call asked: %d", w.Code)
	}
	if w := do(h, "GET", "/", "", zoe); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "asked to be let in") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	if r := s.people.Requests(); len(r) != 1 || r[0].Login != "zoe@example.com" || r[0].Name != "Zoë" {
		t.Errorf("%+v", r)
	}
	if w := do(h, "GET", "/", "", nil); strings.Contains(w.Body.String(), "asked") {
		t.Error("nobody at all asked")
	}
	s.tailscaleStatus = func(context.Context) ([]byte, error) {
		return []byte(`{"User":{"1":{"LoginName":"Zoe@example.com","DisplayName":"Zoë"},"2":{"LoginName":"tagged-devices"}}}`), nil
	}
	if w := do(h, "GET", "/api/people", "", actor); !strings.Contains(w.Body.String(), `"tailnet":[{"login":"zoe@example.com"`) || strings.Contains(w.Body.String(), "tagged") {
		t.Error(w.Body)
	}
	if w := do(h, "POST", "/api/people", `{"id":"zoe","role":"viewer","tailscale":"Zoe@example.com"}`, actor); w.Code != http.StatusCreated {
		t.Fatal(w.Code, w.Body)
	}
	if w := do(h, "GET", "/api/me", "", zoe); w.Code != 200 || !strings.Contains(w.Body.String(), `"user":"zoe"`) {
		t.Error(w.Code, w.Body)
	}
	// Nobody can take the last owner away.
	if w := do(h, "DELETE", "/api/people/owner@example.com", "", actor); w.Code != http.StatusConflict {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}
