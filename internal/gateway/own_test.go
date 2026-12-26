package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/registry"
	"cirrusux/internal/snapshot"
	"cirrusux/internal/store"
)

func TestOwnApp(t *testing.T) {
	s, h := newTestServer(t)
	def, err := os.ReadFile("../../docs/examples/immich.json")
	if err != nil {
		t.Fatal(err)
	}
	opts := `{"media":{"photos":"/srv/media/photos"}}`
	act := func(args map[string]string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]any{"action": "app_own", "args": args})
		return do(h, "POST", "/api/actions", string(b), actor)
	}
	good := map[string]string{"app": "immich", "definition": string(def), "options": opts}
	snap := awakeSnap()
	snap.AppsHost = &helperapi.AppsInfo{Runtime: "docker", AppsDir: "/srv/apps", MediaRoots: []string{"/srv/media"}, TZ: "UTC"}
	_ = s.store.SaveSnapshot(snap)
	if w := act(good); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "APPS_OWN=yes") {
		t.Fatalf("not allowed by root: %d %s", w.Code, w.Body)
	}
	snap.AppsHost.OwnApps = true
	_ = s.store.SaveSnapshot(snap)
	for name, args := range map[string]map[string]string{
		"another id":  {"app": "photos", "definition": string(def)},
		"built-in id": {"app": "jellyfin", "definition": strings.Replace(string(def), `"id": "immich"`, `"id": "jellyfin"`, 1)},
		"privileged":  {"app": "immich", "definition": strings.Replace(string(def), `{`, `{"privileged":true,`, 1)},
	} {
		if w := act(args); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	w := act(good)
	if w.Code != http.StatusAccepted {
		t.Fatalf("own app: %d %s", w.Code, w.Body)
	}
	var id struct{ ID string }
	json.Unmarshal(w.Body.Bytes(), &id)
	c, ok := s.queue.Get(id.ID)
	if !ok || c.Action != "app_install" || c.Args["store"] != store.Own || c.Undo == nil || c.Undo.Action != "app_remove" {
		t.Fatalf("queued %+v", c)
	}
	var f store.Signed
	json.Unmarshal([]byte(c.Args["signed"]), &f)
	if a, err := store.OpenOwn("immich", f, 1); err != nil || len(a.Def.Services) != 3 {
		t.Errorf("the definition it carries: %v", err)
	}

	// Installed, it's listed like any other app and isn't looked up in a
	// registry; the same action changes it.
	a, _ := store.Recorded("immich", f)
	snap.Apps = append(snap.Apps, snapshot.App{ID: "immich", Name: "Immich", Tag: a.Def.Tag, Digest: a.Def.Digest, Image: a.Def.Image, Source: store.Own, Serial: a.Serial, Services: []string{"database"}, Own: &a.Def})
	_ = s.store.SaveSnapshot(snap)
	if x, ok := s.findStoreApp("", "immich"); !ok || x.Source != store.Own {
		t.Errorf("listed as %+v", x)
	}
	if u := s.checkApp(t.Context(), snap.Apps[len(snap.Apps)-1]); u.Latest != "" || u.Error != "" {
		t.Errorf("checked for a version: %+v", u)
	}
	q, err := (&Server{}).ownAction(ActionReq{Action: "app_own", Args: good}, &snap)
	if err != nil || q.Action != "app_update" || q.Args["tag"] != "v4.0.1" {
		t.Errorf("changing it: %+v %v", q, err)
	}
	var g store.Signed
	json.Unmarshal([]byte(q.Args["signed"]), &g)
	if b, _ := store.Recorded("immich", g); b.Serial <= a.Serial {
		t.Errorf("serial %d after %d", b.Serial, a.Serial)
	}
}

func TestPinImage(t *testing.T) {
	digest := "sha256:" + strings.Repeat("ab", 32)
	var asked string
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path
		w.Header().Set("Docker-Content-Digest", digest)
	}))
	defer reg.Close()
	s, h := newTestServer(t)
	s.registry = &registry.Client{Base: func(string) string { return reg.URL }}
	w := do(h, "POST", "/api/apps/pin", `{"image":"nginx","tag":"1.31.0"}`, actor)
	if w.Code != 200 || !strings.Contains(w.Body.String(), digest) || !strings.Contains(w.Body.String(), "docker.io/library/nginx") || asked != "/v2/library/nginx/manifests/1.31.0" {
		t.Errorf("pin: %d %s (asked %s)", w.Code, w.Body, asked)
	}
	for _, bad := range []string{`{"image":"nginx","tag":"latest"}`, `{"image":"nginx:1","tag":"1"}`, `{"image":"../x","tag":"1"}`, `{"image":"a b","tag":"1"}`, `{"image":"nginx","tag":""}`} {
		if w := do(h, "POST", "/api/apps/pin", bad, actor); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
}
