package gateway

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testPassword = "correct horse battery"

func init() { pbkdf2Iter = 100_000 } // the least verifyLocalPassword takes: quick tests

// localServer serves the local address. httptest's requests come from
// 192.0.2.1, which the allow list covers.
func localServer(t *testing.T, withPassword bool) (*Server, http.Handler) {
	t.Helper()
	cfg := testConfig()
	cfg.DataDir = t.TempDir()
	cfg.Local = LocalConfig{Listen: ":8443", User: "local", Allow: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}}
	if withPassword {
		if err := SetLocalPassword(cfg.DataDir, testPassword); err != nil {
			t.Fatal(err)
		}
	}
	s, _ := newTestServerWith(t, cfg)
	return s, s.LocalHandler()
}

func signIn(t *testing.T, h http.Handler, pw string) *httptest.ResponseRecorder {
	t.Helper()
	return do(h, "POST", "/signin", url.Values{"password": {pw}}.Encode(), map[string]string{
		"Content-Type": "application/x-www-form-urlencoded", "Origin": "http://example.com",
	})
}

func sessionOf(t *testing.T, w *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie && c.Value != "" {
			if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" {
				t.Fatalf("cookie flags: %+v", c)
			}
			return map[string]string{"Cookie": sessionCookie + "=" + c.Value}
		}
	}
	t.Fatalf("no session cookie: %d %s", w.Code, w.Body)
	return nil
}

func TestLocalSignIn(t *testing.T) {
	s, h := localServer(t, true)
	// Without a session: the app loads, the API says to sign in.
	if w := do(h, "GET", "/", "", nil); w.Code != 200 {
		t.Errorf("app shell: %d", w.Code)
	}
	w := do(h, "GET", "/api/state", "", nil)
	if w.Code != http.StatusUnauthorized || w.Header().Get("X-Cirrus-Signin") != "/signin" {
		t.Errorf("api without a session: %d %v", w.Code, w.Header())
	}
	// An identity header means nothing here, even from a trusted address.
	if w := do(h, "GET", "/api/state", "", owner); w.Code != http.StatusUnauthorized {
		t.Errorf("identity header on the local address: %d", w.Code)
	}
	if w := do(h, "GET", "/signin", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `name="password"`) {
		t.Errorf("sign-in page: %d", w.Code)
	}
	if w := signIn(t, h, "wrong password!"); w.Code != http.StatusUnauthorized || len(w.Result().Cookies()) != 0 {
		t.Errorf("wrong password: %d", w.Code)
	}
	w = signIn(t, h, testPassword)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" {
		t.Fatalf("sign in: %d %v", w.Code, w.Header())
	}
	sess := sessionOf(t, w)
	w = do(h, "GET", "/api/me", "", sess)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"user":"local"`) || !strings.Contains(w.Body.String(), `"local":true`) || !strings.Contains(w.Body.String(), `"ownCert":true`) {
		t.Errorf("me: %d %s", w.Code, w.Body)
	}
	// git can't sign in with the password, so the panel says a token is needed.
	if !strings.Contains(w.Body.String(), `"gitToken":true`) {
		t.Errorf("me, signed in with a password: %s", w.Body)
	}
	// State changes still need the CSRF header and the same origin.
	post := map[string]string{"Cookie": sess["Cookie"], "X-Cirrus-Request": "1", "Origin": "http://evil.example"}
	if w := do(h, "POST", "/api/wake", "", post); w.Code != http.StatusForbidden {
		t.Errorf("cross-site post: %d", w.Code)
	}
	post["Origin"] = "http://example.com"
	if w := do(h, "POST", "/api/wake", "", post); w.Code != http.StatusAccepted {
		t.Errorf("wake when signed in: %d %s", w.Code, w.Body)
	}
	if got := whats(s); !strings.Contains(got, "Signed in on the local address") || !strings.Contains(got, "Refused a sign-in with the home network password") {
		t.Errorf("audit: %+v", got)
	}
	// Signing out ends the session and clears what the browser saved.
	w = do(h, "POST", "/signout", "", post)
	if w.Code != http.StatusNoContent || w.Header().Get("Clear-Site-Data") == "" {
		t.Errorf("sign out: %d %v", w.Code, w.Header())
	}
	if w := do(h, "GET", "/api/me", "", sess); w.Code != http.StatusUnauthorized {
		t.Errorf("after sign out: %d", w.Code)
	}
}

func TestLocalRefusesOthers(t *testing.T) {
	s, h := localServer(t, true)
	// The agent's routes aren't on the local address, token or not.
	if w := do(h, "GET", "/agent/commands", "", map[string]string{"Authorization": "Bearer " + token}); w.Code != http.StatusNotFound {
		t.Errorf("agent route: %d", w.Code)
	}
	// Addresses outside CIRRUS_LOCAL_ALLOW get nothing, not even the page.
	s.cfg.Local.Allow = []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	if w := do(h, "GET", "/signin", "", nil); w.Code != http.StatusForbidden {
		t.Errorf("outside the allow list: %d", w.Code)
	}
	// A cross-site form can't sign a browser in.
	s.cfg.Local.Allow = []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	w := do(h, "POST", "/signin", "password="+url.QueryEscape(testPassword), map[string]string{
		"Content-Type": "application/x-www-form-urlencoded", "Origin": "http://evil.example",
	})
	if w.Code != http.StatusForbidden {
		t.Errorf("cross-site sign in: %d", w.Code)
	}
	// A browser that sends Origin: null says where the form was in Sec-Fetch-Site.
	for site, want := range map[string]int{"cross-site": http.StatusForbidden, "same-origin": http.StatusSeeOther} {
		w := do(h, "POST", "/signin", "password="+url.QueryEscape(testPassword), map[string]string{
			"Content-Type": "application/x-www-form-urlencoded", "Origin": "null", "Sec-Fetch-Site": site,
		})
		if w.Code != want {
			t.Errorf("Origin null, %s: %d", site, w.Code)
		}
	}
}

func TestLocalNoPasswordYet(t *testing.T) {
	_, h := localServer(t, false)
	if w := do(h, "GET", "/signin", "", nil); !strings.Contains(w.Body.String(), "cirrusux-setup panel-passwd") {
		t.Errorf("no password: %s", w.Body)
	}
	if w := signIn(t, h, "anything at all"); w.Code != http.StatusServiceUnavailable {
		t.Errorf("sign in with no password set: %d", w.Code)
	}
}

func TestLocalWrongPasswordsWait(t *testing.T) {
	s, h := localServer(t, true)
	for i := 0; i < failsFree; i++ {
		signIn(t, h, "not the password")
	}
	w := signIn(t, h, testPassword)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("after %d wrong passwords: %d", failsFree, w.Code)
	}
	// Once the wait is over, the right password works and clears the count.
	now := time.Now().Add(time.Minute)
	s.local.now = func() time.Time { return now }
	if w := signIn(t, h, testPassword); w.Code != http.StatusSeeOther {
		t.Fatalf("after the wait: %d", w.Code)
	}
	if w := signIn(t, h, "not the password"); w.Code != http.StatusUnauthorized {
		t.Errorf("count not cleared: %d", w.Code)
	}
}

func TestLocalSessionsLastAndEnd(t *testing.T) {
	s, h := localServer(t, true)
	sess := sessionOf(t, signIn(t, h, testPassword))
	cookie := strings.TrimPrefix(sess["Cookie"], sessionCookie+"=")
	// Kept across a restart, as a hash only.
	b, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, sessionsFile))
	if strings.Contains(string(b), cookie) || len(b) == 0 {
		t.Errorf("sessions file: %s", b)
	}
	again := newLocalAuth(s.cfg.Local, s.cfg.DataDir, s.people)
	if again.session(cookie) != "local" {
		t.Error("session lost on restart")
	}
	// Unused for longer than sessionIdle, it ends.
	later := time.Now().Add(sessionIdle + time.Hour)
	again.now = func() time.Time { return later }
	if again.session(cookie) != "" {
		t.Error("idle session still works")
	}
	// A new password signs everyone out.
	if err := SetLocalPassword(s.cfg.DataDir, "another long password"); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(filepath.Join(s.cfg.DataDir, localPasswordFile), time.Now(), time.Now().Add(time.Second))
	if w := do(h, "GET", "/api/me", "", sess); w.Code != http.StatusUnauthorized {
		t.Errorf("session after a new password: %d", w.Code)
	}
}

func TestLocalPasswordRules(t *testing.T) {
	for _, pw := range []string{"short", "has a\nnewline in it", strings.Repeat("x", 1100)} {
		if _, err := HashLocalPassword(pw); err == nil {
			t.Errorf("accepted %q", pw)
		}
	}
	h, err := HashLocalPassword(testPassword)
	if err != nil || !verifyLocalPassword(h, testPassword) || verifyLocalPassword(h, testPassword+"!") {
		t.Fatalf("hash %q: %v", h, err)
	}
	for _, bad := range []string{"", "plain", "pbkdf2-sha256:1000:AAAA:AAAA", strings.Replace(h, "pbkdf2-sha256", "md5", 1)} {
		if verifyLocalPassword(bad, testPassword) {
			t.Errorf("verified against %q", bad)
		}
	}
}

func TestLocalConfig(t *testing.T) {
	base := map[string]string{"CIRRUS_AGENT_TOKEN": token + "xx", "CIRRUS_DATA_DIR": t.TempDir()}
	set := func(kv map[string]string) {
		for _, k := range []string{"CIRRUS_LOCAL_LISTEN", "CIRRUS_LOCAL_ALLOW", "CIRRUS_LOCAL_TLS_CERT", "CIRRUS_LOCAL_TLS_KEY", "CIRRUS_ALLOWED_USERS"} {
			t.Setenv(k, "")
		}
		for k, v := range base {
			t.Setenv(k, v)
		}
		for k, v := range kv {
			t.Setenv(k, v)
		}
	}
	// No Tailscale logins needed once the local address is on.
	set(map[string]string{"CIRRUS_LOCAL_LISTEN": ":8443"})
	c, err := ConfigFromEnv()
	if err != nil || !c.Local.On() || c.Local.User != "local" || len(c.Local.Allow) == 0 {
		t.Fatalf("local on: %+v %v", c.Local, err)
	}
	set(nil)
	if _, err := ConfigFromEnv(); err == nil {
		t.Error("neither logins nor a local address: accepted")
	}
	for name, kv := range map[string]map[string]string{
		"no port":       {"CIRRUS_LOCAL_LISTEN": "0.0.0.0"},
		"same as main":  {"CIRRUS_LOCAL_LISTEN": "127.0.0.1:8064"},
		"cert, no key":  {"CIRRUS_LOCAL_LISTEN": ":8443", "CIRRUS_LOCAL_TLS_CERT": "/x.pem"},
		"bad allow":     {"CIRRUS_LOCAL_LISTEN": ":8443", "CIRRUS_LOCAL_ALLOW": "everyone"},
		"off, no users": {"CIRRUS_LOCAL_LISTEN": "off"},
	} {
		set(kv)
		if _, err := ConfigFromEnv(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestLocalSelfSigned(t *testing.T) {
	cfg := testConfig()
	cfg.DataDir, cfg.Box = t.TempDir(), testBox()
	tc, fp, err := LocalTLS(cfg)
	if err != nil || tc.MinVersion != tls.VersionTLS12 || len(fp) != 95 {
		t.Fatalf("LocalTLS: %v %q", err, fp)
	}
	certFile := filepath.Join(cfg.DataDir, "local-tls", "cert.pem")
	fi, err := os.Stat(filepath.Join(cfg.DataDir, "local-tls", "key.pem"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v %v", fi, err)
	}
	b, _ := os.ReadFile(certFile)
	blk, _ := pem.Decode(b)
	c, err := x509.ParseCertificate(blk.Bytes)
	if err != nil || c.VerifyHostname("localhost") != nil || c.VerifyHostname("127.0.0.1") != nil || c.VerifyHostname("gw.local") != nil {
		t.Fatalf("certificate names: %v %v %v", c.DNSNames, c.IPAddresses, err)
	}
	// Kept while current, so the fingerprint people accepted stays.
	if _, fp2, _ := LocalTLS(cfg); fp2 != fp {
		t.Error("certificate replaced although current")
	}
	// Replaced a month before it runs out.
	dns, ips := localNames(cfg)
	if err := ensureSelfSigned(cfg.Box, certFile, filepath.Join(cfg.DataDir, "local-tls", "key.pem"), dns, ips, time.Now().Add(selfSignedFor-selfSignedRenew+time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, fp3, _ := LocalTLS(cfg); fp3 == fp {
		t.Error("certificate near its end not replaced")
	}
}
