package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/registry"
	"cirrusux/internal/snapshot"
)

// A private image is looked up by the server, which has the sign-in; the
// gateway never asks its registry.
func TestPrivateImages(t *testing.T) {
	asked := 0
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		http.Error(w, "no", http.StatusUnauthorized)
	}))
	defer reg.Close()
	s, h := newTestServer(t)
	s.registry = &registry.Client{Base: func(string) string { return reg.URL }}
	snap := awakeSnap()
	snap.AppsHost = &helperapi.AppsInfo{OwnApps: true, Registries: []helperapi.Registry{{Image: "ghcr.io/me", User: "me"}}}
	snap.Apps = []snapshot.App{{ID: "app", Name: "App", Image: "ghcr.io/me/app", Tag: "1.0.0", Digest: oldDigest}}
	_ = s.store.SaveSnapshot(snap)

	answer := func(ok bool, out []string, msg string) chan map[string]string {
		got := make(chan map[string]string, 1)
		go func() {
			c := s.queue.Next(t.Context())
			if c == nil || c.Action != "image_look" {
				got <- nil
				return
			}
			s.queue.Complete(c.ID, ok, out, msg)
			got <- c.Args
		}()
		return got
	}

	got := answer(true, []string{"1.0.0", newDigest}, "")
	w := do(h, "POST", "/api/apps/pin", `{"image":"ghcr.io/me/app","tag":"1.0.0"}`, actor)
	if a := <-got; w.Code != http.StatusOK || !strings.Contains(w.Body.String(), newDigest) || a["image"] != "ghcr.io/me/app" || a["newest"] != "false" {
		t.Errorf("pin: %d %s (asked for %v)", w.Code, w.Body, a)
	}

	for _, c := range []struct {
		ok           bool
		out          []string
		msg          string
		latest, fail string
	}{
		{ok: true, out: []string{"1.1.0", newDigest}, latest: "1.1.0"},
		{ok: true},
		{ok: true, out: []string{"latest", "x"}, fail: "isn't a version"},
		{msg: "ghcr.io refused the sign-in", fail: "refused the sign-in"},
	} {
		got := answer(c.ok, c.out, c.msg)
		w := do(h, "POST", "/api/updates/check", "", actor)
		<-got
		var u Updates
		_ = json.Unmarshal(w.Body.Bytes(), &u)
		if len(u.Apps) != 1 || u.Apps[0].Latest != c.latest || (c.fail == "") != (u.Apps[0].Error == "") || !strings.Contains(u.Apps[0].Error, c.fail) {
			t.Errorf("%+v: %s", c, w.Body)
		}
	}
	if asked > 0 {
		t.Error("the gateway asked about a private image itself")
	}

	// Without a sign-in for it, the answer says what to do.
	w = do(h, "POST", "/api/apps/pin", `{"image":"ghcr.io/you/app","tag":"1.0.0"}`, actor)
	if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "registry add ghcr.io/you/app") {
		t.Errorf("no sign-in: %d %s", w.Code, w.Body)
	}
	// Nobody can ask for it as an action of their own.
	if w := do(h, "POST", "/api/actions", `{"action":"image_look","args":{}}`, actor); w.Code != http.StatusBadRequest {
		t.Errorf("as an action: %d", w.Code)
	}
}
