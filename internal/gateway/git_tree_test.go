package gateway

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

// A repository opened on the local address says its clone address has
// the panel's own certificate; the same one through the front end doesn't.
func TestRepoSaysCloneCertificate(t *testing.T) {
	s, h := newGitServer(t, func(c *Config) {
		c.Local = LocalConfig{Listen: ":8443", User: "local", Allow: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}}
		if err := SetLocalPassword(c.DataDir, testPassword); err != nil {
			t.Fatal(err)
		}
	})
	if err := s.git.Create(t.Context(), "notes", ""); err != nil {
		t.Fatal(err)
	}
	local := s.LocalHandler()
	session := sessionOf(t, signIn(t, local, testPassword))
	if w := do(local, "GET", "/api/git/repos/notes", "", session); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"cloneOwnCert":true`) {
		t.Errorf("on the local address: %d %s", w.Code, w.Body)
	}
	if w := do(h, "GET", "/api/git/repos/notes", "", actor); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "cloneOwnCert") {
		t.Errorf("through the front end: %d %s", w.Code, w.Body)
	}
}

// The panel asks what a path is with or=file, and a file's path is no
// failure then; without it the answer is as before.
func TestTreeOrFile(t *testing.T) {
	_, h, _ := buildServer(t, testPipeline)
	if w := do(h, "GET", "/api/git/repos/notes/tree?ref=main&path=main.go", "", actor); w.Code != http.StatusBadRequest {
		t.Errorf("a file as a folder: %d %s", w.Code, w.Body)
	}
	if w := do(h, "GET", "/api/git/repos/notes/tree?ref=main&path=main.go&or=file", "", actor); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"file":true}` {
		t.Errorf("a file, asked as either: %d %s", w.Code, w.Body)
	}
	if w := do(h, "GET", "/api/git/repos/notes/tree?ref=main&path=.cirrus&or=file", "", actor); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "build.yml") {
		t.Errorf("a folder, asked as either: %d %s", w.Code, w.Body)
	}
	if w := do(h, "GET", "/api/git/repos/notes/tree?ref=main&path=nope&or=file", "", actor); w.Code != http.StatusNotFound {
		t.Errorf("a path that isn't there: %d %s", w.Code, w.Body)
	}
}

// Making and revoking a token are in Activity, by name, never the token.
func TestTokensAreInActivity(t *testing.T) {
	s, h := newGitServer(t)
	w := do(h, "POST", "/api/git/tokens", `{"name":"laptop","scope":"read"}`, actor)
	var made struct {
		Token  GitToken
		Secret string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &made); err != nil || made.Secret == "" {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	if e := lastAudit(s); e.What != `Made Git access token "laptop" (read)` || strings.Contains(e.What, made.Secret) {
		t.Errorf("making a token: %+v", e)
	}
	if w := do(h, "DELETE", "/api/git/tokens/"+made.Token.ID, "", actor); w.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d", w.Code)
	}
	if e := lastAudit(s); e.What != `Revoked Git access token "laptop"` {
		t.Errorf("revoking a token: %+v", e)
	}
}
