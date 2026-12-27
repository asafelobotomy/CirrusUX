package gateway

import (
	"net/http"
	"strings"
	"testing"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/snapshot"
	ts "cirrusux/internal/tailnet"
)

// An app with an HTTPS address gets every cookie of the server's tailnet
// name, so the panel's session must not be one.
func TestNoPasswordsAtANameAppsShare(t *testing.T) {
	s, h := localServer(t, true)
	at := func(host string) *http.Request {
		r, _ := http.NewRequest("GET", "/api/me", nil)
		r.Host = host
		return r
	}
	b := newBrowser(t, h) // it opens the panel at example.com
	if _, got := b.post("/signin", "password", testPassword); got != "signed in" {
		t.Fatal(got)
	}
	was := b.jar[sessionCookie]
	const name = "homeserver.example.ts.net"
	snap := snapshot.Snapshot{AppsHost: &helperapi.AppsInfo{Tailnet: &ts.Info{Name: name}}, Apps: []snapshot.App{{ID: "kavita"}}}
	_ = s.store.SaveSnapshot(snap)
	if s.sharesName(at(name + ":8443")) {
		t.Error("no app has an address, and passwords are refused")
	}
	snap.Apps[0].URL = "https://" + name + ":8444"
	_ = s.store.SaveSnapshot(snap)
	for host, shared := range map[string]bool{name + ":8443": true, name: true, "HomeServer.example.ts.net.": true, "homeserver:8443": false, "192.0.2.10:8443": false} {
		if s.sharesName(at(host)) != shared {
			t.Errorf("%s: shared is %v", host, !shared)
		}
	}
	if code, _ := b.api("GET", "/api/me", ""); code != 200 {
		t.Error("signed out at a name no app has")
	}
	snap.AppsHost.Tailnet.Name = "example.com"
	_ = s.store.SaveSnapshot(snap)
	if code, _ := b.api("GET", "/api/me", ""); code == 200 || s.local.session(was) != "" {
		t.Error("the session an app may have still works")
	}
	if code, page := b.post("/signin", "password", testPassword); code != 403 || !strings.Contains(page, "at this name") {
		t.Errorf("%d %s", code, page)
	}
}
