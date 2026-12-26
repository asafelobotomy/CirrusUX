package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/registry"
	"cirrusux/internal/snapshot"
)

// Changing an installed app's settings is an action of its own, undone by
// going back to the choices it ran with.
func TestConfigureAction(t *testing.T) {
	s, h := newTestServer(t)
	snap := awakeSnap()
	snap.Apps = []snapshot.App{{ID: "navidrome", Name: "Navidrome", Tag: "0.64.2", Digest: oldDigest,
		Options: &catalogue.Options{Media: map[string]string{"music": "/srv/media/music"}}}}
	_ = s.store.SaveSnapshot(snap)
	post := func(app, options string) *httptest.ResponseRecorder {
		return do(h, "POST", "/api/actions", fmt.Sprintf(`{"action":"app_configure","args":{"app":%q,"options":%q}}`, app, options), actor)
	}
	for name, w := range map[string]*httptest.ResponseRecorder{
		"not installed": post("jellyfin", `{"ports":{"web":8097}}`),
		"no options":    post("navidrome", ``),
		"bad options":   post("navidrome", `{"privileged":true}`),
	} {
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	w := post("navidrome", `{"ports":{"web":4600},"media":{"music":"/srv/media/music"}}`)
	if w.Code != http.StatusAccepted {
		t.Fatalf("configure: %d %s", w.Code, w.Body)
	}
	var created struct{ ID string }
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	c, _ := s.queue.Get(created.ID)
	if c.Label != "Started changing Navidrome's settings" || c.Undo == nil || c.Undo.Action != "app_configure" || !strings.Contains(c.Undo.Args["options"], "/srv/media/music") || strings.Contains(c.Undo.Args["options"], "4600") {
		t.Errorf("command = %+v undo %+v", c, c.Undo)
	}
}

// A newer definition never moves an app back to an older version than the
// one it runs.
func TestDefinitionPin(t *testing.T) {
	def := StoreApp{App: catalogue.App{Image: "docker.io/deluan/navidrome", Tag: "0.64.2", Digest: oldDigest}}
	for name, c := range map[string]struct {
		app  snapshot.App
		want string
	}{
		"older installed":  {snapshot.App{Tag: "0.63.0", Digest: newDigest}, "0.64.2"},
		"same":             {snapshot.App{Tag: "0.64.2", Digest: oldDigest}, "0.64.2"},
		"newer installed":  {snapshot.App{Tag: "0.66.0", Digest: newDigest}, "0.66.0"},
		"another image":    {snapshot.App{Tag: "0.66.0", Digest: newDigest, Image: "docker.io/other/navidrome"}, "0.64.2"},
		"another shape":    {snapshot.App{Tag: "0.66.0-alpine", Digest: newDigest}, "0.64.2"},
		"no digest on rec": {snapshot.App{Tag: "0.66.0"}, "0.64.2"},
	} {
		if tag, _ := definitionPin(c.app, def); tag != c.want {
			t.Errorf("%s: %s, want %s", name, tag, c.want)
		}
	}
}

// An installed app no catalogue lists any more is still checked for
// updates, from the image its own definition names.
func TestUpdateCheckWithoutCatalogue(t *testing.T) {
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/acme/gone/tags/list"):
			fmt.Fprint(w, `{"tags":["1.0.0","1.1.0"]}`)
		case strings.HasSuffix(r.URL.Path, "/acme/gone/manifests/1.1.0"):
			w.Header().Set("Docker-Content-Digest", newDigest)
		default:
			http.NotFound(w, r)
		}
	}))
	defer reg.Close()
	s, h := newTestServer(t)
	s.registry = &registry.Client{Base: func(string) string { return reg.URL }}
	snap := awakeSnap()
	snap.Apps = []snapshot.App{
		{ID: "gone", Name: "Gone", Tag: "1.0.0", Digest: oldDigest, Source: "cirrusstore", Serial: 3, Image: "docker.io/acme/gone"},
		{ID: "older-agent", Name: "Older", Tag: "1.0.0", Digest: oldDigest, Source: "cirrusstore", Serial: 3},
	}
	_ = s.store.SaveSnapshot(snap)
	w := do(h, "POST", "/api/updates/check", "", actor)
	var u Updates
	_ = json.Unmarshal(w.Body.Bytes(), &u)
	if len(u.Apps) != 2 || u.Apps[0].Latest != "1.1.0" || u.Apps[0].Digest != newDigest || u.Apps[0].Error != "" {
		t.Fatalf("check: %d %s", w.Code, w.Body)
	}
	if u.Apps[1].Latest != "" || !strings.Contains(u.Apps[1].Error, "catalogue") {
		t.Errorf("without an image: %+v", u.Apps[1])
	}
	if w := do(h, "POST", "/api/actions", fmt.Sprintf(`{"action":"app_update","args":{"app":"gone","tag":"1.1.0","digest":%q}}`, newDigest), actor); w.Code != http.StatusAccepted {
		t.Errorf("update: %d %s", w.Code, w.Body)
	}
}
