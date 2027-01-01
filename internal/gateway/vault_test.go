package gateway

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/seal"
	"cirrusux/internal/snapshot"
)

// Every secret in the gateway's folder is in the Vault, and no value is.
func TestVaultListsEverything(t *testing.T) {
	for _, n := range seal.EnvNames {
		t.Setenv(n, "")
	}
	t.Setenv("ASSISTANT_API_KEY", "PLAIN-assistant")
	dir := t.TempDir()
	putSecrets(t, dir)
	s := sealedServer(t, dir, testBox())
	snap := awakeSnap()
	snap.Vault = []helperapi.VaultSecret{{Kind: helperapi.VaultProton, Name: "token"}}
	_ = s.store.SaveSnapshot(snap)
	w := do(s.Handler(), "GET", "/api/vault", "", actor)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "PLAIN") || strings.Contains(w.Body.String(), "sealed:") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var got struct {
		Secrets       []VaultItem
		Server, Locks bool
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	var have []string
	for _, v := range got.Secrets {
		have = append(have, v.Kind+":"+v.For+":"+v.Name)
		if v.Lost {
			t.Errorf("%+v isn't lost", v)
		}
	}
	for _, want := range []string{
		"build:site:DEPLOY", "github::token", "github:site:token", "webhook:site:url", "webhook:site:secret", "notices::url",
		"key::mcp", "key::build-signing-key", "key::terminal-key", "setting:gateway.env:ASSISTANT_API_KEY", "proton::token",
	} {
		if !slices.Contains(have, want) {
			t.Errorf("%s isn't listed in %v", want, have)
		}
	}
	if slices.ContainsFunc(have, func(x string) bool { return strings.HasPrefix(x, "other:") }) {
		t.Errorf("a secret without a description: %v", have)
	}
	if !got.Server || !got.Locks {
		t.Errorf("server %v, locks %v", got.Server, got.Locks)
	}

	// With another key they are still there, and said to be lost.
	other, _ := seal.New([]byte(strings.Repeat("z", seal.KeySize)))
	w = do(sealedServer(t, dir, other).Handler(), "GET", "/api/vault", "", actor)
	if !strings.Contains(w.Body.String(), `"lost":true`) {
		t.Errorf("lost: %s", w.Body)
	}
}

func loginSnap() snapshot.Snapshot {
	snap := awakeSnap()
	snap.Apps = []snapshot.App{{ID: "picard", Name: "Picard"}, {ID: "navidrome", Name: "Navidrome"}}
	snap.Vault = []helperapi.VaultSecret{
		{Kind: helperapi.VaultApp, App: "picard", Name: "web", Login: true, User: "admin"},
		{Kind: helperapi.VaultApp, App: "navidrome", Name: "db"},
	}
	return snap
}

// The password reaches the one who asked, and stays nowhere on the way.
func TestShowLoginOnce(t *testing.T) {
	s, h := newTestServer(t)
	_ = s.store.SaveSnapshot(loginSnap())
	ids := make(chan string, 1)
	answer := func(ok bool, out []string, msg string) {
		go func() {
			c := s.queue.Next(t.Context())
			if c == nil || c.Action != "vault_show" || c.Args["app"] != "picard" {
				t.Errorf("asked: %+v", c)
				return
			}
			s.queue.Complete(c.ID, ok, out, msg)
			// Another session can't read the answer off the queue.
			if w := do(h, "GET", "/api/actions/"+c.ID, "", actor); w.Code != http.StatusNotFound {
				t.Errorf("the answer is readable: %d %s", w.Code, w.Body)
			}
			ids <- c.ID
		}()
	}
	answer(true, []string{"admin", "PLAINpassword"}, "")
	w := do(h, "POST", "/api/vault/apps/picard/show", "", actor)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"password":"PLAINpassword"`) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %s %v", w.Code, w.Body, w.Header())
	}
	if _, there := s.queue.Get(<-ids); there {
		t.Error("the command is still in the queue")
	}
	log, _ := json.Marshal(s.store.RecentAudit(10))
	if strings.Contains(string(log), "PLAIN") || !strings.Contains(string(log), "Showed MusicBrainz Picard's password") {
		t.Errorf("Activity: %s", log)
	}

	answer(false, nil, "this password was shown already")
	if w := do(h, "POST", "/api/vault/apps/picard/show", "", actor); w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "shown already") {
		t.Errorf("twice: %d %s", w.Code, w.Body)
	}
	<-ids

	// Only a login's password, never another secret, and never as an action.
	if w := do(h, "POST", "/api/vault/apps/navidrome/show", "", actor); w.Code != http.StatusNotFound {
		t.Errorf("a database's password: %d", w.Code)
	}
	if w := do(h, "POST", "/api/actions", `{"action":"vault_show","args":{"app":"picard"}}`, actor); w.Code != http.StatusBadRequest {
		t.Errorf("as an action: %d", w.Code)
	}
}

func TestNewPasswordAction(t *testing.T) {
	s, h := newTestServer(t)
	_ = s.store.SaveSnapshot(loginSnap())
	if w := do(h, "POST", "/api/actions", `{"action":"app_password","args":{"app":"navidrome"}}`, actor); w.Code != http.StatusBadRequest {
		t.Errorf("an app without a login: %d", w.Code)
	}
	if w := do(h, "POST", "/api/actions", `{"action":"app_password","args":{"app":"picard"}}`, actor); w.Code != http.StatusAccepted {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	// Every page learns of the logins, and of nothing else in the Vault.
	if w := do(h, "GET", "/api/state", "", actor); !strings.Contains(w.Body.String(), `"login":true`) || strings.Contains(w.Body.String(), `"db"`) {
		t.Errorf("state: %s", w.Body)
	}
}

// An answer that comes too late is dropped, and Activity says that the
// password may have been used up.
func TestShowLoginNoAnswer(t *testing.T) {
	s, h := newTestServer(t)
	_ = s.store.SaveSnapshot(loginSnap())
	showWait = 300 * time.Millisecond
	t.Cleanup(func() { showWait = 45 * time.Second })
	sent := make(chan string, 1)
	go func() {
		if c := s.queue.Next(t.Context()); c != nil {
			sent <- c.ID
		}
	}()
	if w := do(h, "POST", "/api/vault/apps/picard/show", "", actor); w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "make a new one") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if _, ok := s.queue.Complete(<-sent, true, []string{"admin", "PLAINpassword"}, ""); ok {
		t.Error("a late answer was kept")
	}
	log, _ := json.Marshal(s.store.RecentAudit(10))
	if strings.Contains(string(log), "PLAIN") || !strings.Contains(string(log), "Asked for MusicBrainz Picard's password") {
		t.Errorf("Activity: %s", log)
	}
}

// Only what is kept for a removed app can be deleted, with its id typed.
func TestForgetAction(t *testing.T) {
	s, h := newTestServer(t)
	snap := loginSnap()
	snap.Vault = append(snap.Vault, helperapi.VaultSecret{Kind: helperapi.VaultApp, App: "immich", Name: "db", Removed: true})
	_ = s.store.SaveSnapshot(snap)
	for body, want := range map[string]int{
		`{"action":"vault_forget","args":{"app":"navidrome","confirm":"navidrome"}}`: http.StatusBadRequest, // installed
		`{"action":"vault_forget","args":{"app":"immich"}}`:                          http.StatusBadRequest, // not typed
		`{"action":"vault_forget","args":{"app":"immich","confirm":"immich"}}`:       http.StatusAccepted,
	} {
		if w := do(h, "POST", "/api/actions", body, actor); w.Code != want {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	if c := s.queue.Next(t.Context()); c == nil || c.Action != "vault_forget" || c.Args["app"] != "immich" {
		t.Errorf("sent: %+v", c)
	}
}
