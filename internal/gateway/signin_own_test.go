package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"cirrusux/internal/people"
)

// A person's own sign-in, and asking to be let in.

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
