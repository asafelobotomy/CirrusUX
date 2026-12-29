package gateway

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// ---- signing in ----

const verifier = "a-verifier-that-is-long-enough-for-the-rules-0123456789"

func challenge() string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func register(t *testing.T, h http.Handler, redirect string) string {
	t.Helper()
	w := do(h, "POST", "/oauth/register", `{"client_name":"Desk <b>","redirect_uris":["`+redirect+`"]}`, nil)
	var v struct {
		ID string `json:"client_id"`
	}
	if _ = json.Unmarshal(w.Body.Bytes(), &v); w.Code != http.StatusCreated {
		t.Fatalf("register %s: %d %s", redirect, w.Code, w.Body)
	}
	return v.ID
}

func authorizeURL(client, redirect string, more ...string) string {
	q := url.Values{"response_type": {"code"}, "client_id": {client}, "redirect_uri": {redirect}, "state": {"st&1"}, "code_challenge": {challenge()}, "code_challenge_method": {"S256"}, "resource": {"https://example.com/mcp"}}
	for i := 0; i+1 < len(more); i += 2 {
		q.Set(more[i], more[i+1])
	}
	return "/oauth/authorize?" + q.Encode()
}

var refreshRe = regexp.MustCompile(`http-equiv="refresh" content="0;url=([^"]+)"`)

// answer has the owner answer an app, and returns where the app is sent.
func answer(t *testing.T, h http.Handler, at, form string) url.Values {
	t.Helper()
	w := do(h, "GET", at, "", owner)
	loc := w.Header().Get("Location")
	if w.Code != http.StatusSeeOther || !strings.HasPrefix(loc, "/oauth/approve?request=") {
		t.Fatalf("authorize: %d %q %s", w.Code, loc, w.Body)
	}
	if w = do(h, "GET", loc, "", owner); w.Code != 200 || !strings.Contains(w.Body.String(), "Connect Desk &lt;b&gt; to atlas?") {
		t.Fatalf("the page: %d %s", w.Code, w.Body)
	}
	// View only is picked to begin with, wherever the app runs.
	if page := w.Body.String(); !strings.Contains(page, `value="look" checked>`) || strings.Contains(page, `value="full" checked`) {
		t.Errorf("the page doesn't begin on View only: %s", page)
	}
	w = do(h, "POST", "/oauth/approve", "request="+strings.TrimPrefix(loc, "/oauth/approve?request=")+"&"+form, formOf(owner))
	m := refreshRe.FindStringSubmatch(w.Body.String())
	if w.Code != 200 || m == nil {
		t.Fatalf("the answer: %d %s", w.Code, w.Body)
	}
	u, err := url.Parse(strings.ReplaceAll(m[1], "&amp;", "&"))
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}

func formOf(h map[string]string) map[string]string {
	out := map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Origin": "https://example.com"}
	for k, v := range h {
		out[k] = v
	}
	return out
}

type tokenAnswer struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Scope   string `json:"scope"`
	Error   string `json:"error"`
}

func tokens(h http.Handler, form url.Values) (int, tokenAnswer) {
	w := do(h, "POST", "/oauth/token", form.Encode(), formOf(nil))
	var v tokenAnswer
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

func TestMCPSignIn(t *testing.T) {
	s, h := mcpOn(t, testConfig())
	const back = "http://127.0.0.1:33389/cb"
	id := register(t, h, back)
	// A program picks its port as it starts.
	got := answer(t, h, authorizeURL(id, "http://127.0.0.1:40000/cb"), "answer=allow&may=full")
	if got.Get("state") != "st&1" || got.Get("iss") != "https://example.com" || got.Get("code") == "" {
		t.Fatalf("sent back with %v", got)
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {got.Get("code")}, "client_id": {id}, "redirect_uri": {"http://127.0.0.1:40000/cb"}, "code_verifier": {verifier}}
	code, tok := tokens(h, form)
	if code != 200 || tok.Scope != "server:read server:full" {
		t.Fatalf("tokens: %d %+v", code, tok)
	}
	if code, _ := tokens(h, form); code != http.StatusBadRequest {
		t.Errorf("the code worked twice: %d", code)
	}
	if got := toolNames(t, h, tok.Access); !strings.Contains(got, "restart_container") {
		t.Errorf("tools: %s", got)
	}
	// An hour on, the token has to be renewed.
	now := time.Now().Add(2 * time.Hour)
	s.mcp.now = func() time.Time { return now }
	if _, ok := s.mcp.check(tok.Access); ok {
		t.Error("the token still works after its hour")
	}
	renew := func(r string) (int, tokenAnswer) {
		return tokens(h, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {r}, "client_id": {id}})
	}
	code, next := renew(tok.Refresh)
	if _, ok := s.mcp.check(next.Access); code != 200 || !ok {
		t.Fatalf("renew: %d", code)
	}
	if other := register(t, h, back); true {
		if code, _ := tokens(h, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {next.Refresh}, "client_id": {other}}); code != http.StatusBadRequest {
			t.Errorf("another client renewed it: %d", code)
		}
	}
	// An old renewal used again later ends the connection.
	now = now.Add(time.Minute)
	if code, _ := renew(tok.Refresh); code != http.StatusBadRequest {
		t.Errorf("a spent renewal: %d", code)
	}
	if _, ok := s.mcp.check(next.Access); ok || len(s.mcp.read().Apps) != 0 {
		t.Error("the connection outlived a stolen renewal")
	}
}

func TestMCPSignInRefusals(t *testing.T) {
	s, h := mcpOn(t, testConfig())
	const back = "http://localhost:1/cb"
	id := register(t, h, back)
	for _, bad := range []string{"javascript:alert(1)", "data:text/html,x", "http://evil.example/cb", "https://a.example/#x", "file:///etc/passwd", "//x", "", "https://u:p@a.example/", "java\\nscript:x"} {
		if w := do(h, "POST", "/oauth/register", `{"client_name":"x","redirect_uris":["`+bad+`"]}`, nil); w.Code != http.StatusBadRequest {
			t.Errorf("registered %q: %d", bad, w.Code)
		}
	}
	register(t, h, "cursor://anysphere.cursor-mcp/oauth/callback")
	register(t, h, "https://claude.ai/api/mcp/auth_callback")
	// Shown here, not sent anywhere: the client or its address isn't right.
	for name, at := range map[string]string{
		"a forged client":   authorizeURL(id[:len(id)-2]+"aa", back),
		"another address":   authorizeURL(id, "http://localhost:1/other"),
		"another host":      authorizeURL(id, "https://evil.example/cb"),
		"no client at all":  authorizeURL("", back),
		"loopback by an IP": authorizeURL(id, "http://127.0.0.1:1/cb"),
	} {
		if w := do(h, "GET", at, "", owner); w.Code != http.StatusBadRequest || w.Header().Get("Location") != "" {
			t.Errorf("%s: %d %q", name, w.Code, w.Header().Get("Location"))
		}
	}
	for name, at := range map[string]string{
		"no PKCE":          authorizeURL(id, back, "code_challenge", ""),
		"plain PKCE":       authorizeURL(id, back, "code_challenge_method", "plain"),
		"another resource": authorizeURL(id, back, "resource", "https://other.example.org/mcp"),
		"implicit":         authorizeURL(id, back, "response_type", "token"),
	} {
		if w := do(h, "GET", at, "", owner); w.Code != http.StatusFound || !strings.HasPrefix(w.Header().Get("Location"), back+"?error=") {
			t.Errorf("%s: %d %q", name, w.Code, w.Header().Get("Location"))
		}
	}
	if got := answer(t, h, authorizeURL(id, back), "answer=deny&may=full"); got.Get("error") != "access_denied" || got.Has("code") {
		t.Errorf("a no: %v", got)
	}
	got := answer(t, h, authorizeURL(id, back), "answer=allow&may=look")
	if code, _ := tokens(h, url.Values{"grant_type": {"authorization_code"}, "code": {got.Get("code")}, "client_id": {id}, "code_verifier": {"wrong"}}); code != http.StatusBadRequest {
		t.Errorf("a wrong verifier: %d", code)
	}
	// Only the owner answers, and only from the page itself.
	loc := do(h, "GET", authorizeURL(id, back), "", owner).Header().Get("Location")
	req := "answer=allow&may=full&request=" + strings.TrimPrefix(loc, "/oauth/approve?request=")
	viewer := addPerson(t, s, "viewer", "viewer", nil)
	cross := formOf(owner)
	cross["Origin"] = "https://evil.example"
	for name, hdr := range map[string]map[string]string{"nobody": formOf(nil), "a viewer": formOf(viewer), "another site": cross} {
		if w := do(h, "POST", "/oauth/approve", req, hdr); w.Code != http.StatusForbidden {
			t.Errorf("%s answered: %d", name, w.Code)
		}
	}
	if w := do(h, "GET", loc, "", viewer); w.Code != http.StatusForbidden {
		t.Errorf("a viewer sees the page: %d", w.Code)
	}
	if len(s.mcp.read().Apps) != 0 {
		t.Error("something got connected")
	}
}

// ssh prints both lines when the key changed; the warning matters more.
func TestMCPChangedHostKey(t *testing.T) {
	why := sshProblem("WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!\nHost key verification failed.", "alice")
	if !strings.Contains(why, "isn't the one it had before") {
		t.Errorf("a changed host key: %q", why)
	}
}

// On the local address the password comes first, and leads back to the app.
func TestMCPSignInLocally(t *testing.T) {
	s, h := localServer(t, true)
	if err := s.mcp.change(func(d *mcpDoc) error { d.On, d.Secret = true, newSecret(); return nil }); err != nil {
		t.Fatal(err)
	}
	const back = "http://127.0.0.1:1/cb"
	at := authorizeURL(register(t, h, back), back, "resource", "")
	loc := do(h, "GET", at, "", nil).Header().Get("Location")
	w := do(h, "GET", loc, "", nil)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/signin" || len(w.Result().Cookies()) != 1 {
		t.Fatalf("not signed in: %d %q", w.Code, w.Header())
	}
	next := w.Result().Cookies()[0]
	w = do(h, "POST", "/signin", url.Values{"password": {testPassword}}.Encode(), map[string]string{
		"Content-Type": "application/x-www-form-urlencoded", "Origin": "http://example.com", "Cookie": next.Name + "=" + next.Value,
	})
	if got := w.Header().Get("Location"); got != loc {
		t.Fatalf("after signing in: %d, sent to %q, not %q", w.Code, got, loc)
	}
	if w = do(h, "GET", loc, "", sessionOf(t, w)); w.Code != 200 || !strings.Contains(w.Body.String(), ">Connect<") {
		t.Errorf("the page: %d", w.Code)
	}
}
