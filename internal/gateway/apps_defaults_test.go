package gateway

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/storage"
)

// The owner's folders and disks are kept, and fill in what an install
// leaves out.
func TestAppDefaults(t *testing.T) {
	s, h := newTestServer(t)
	get := func() (v defaultsView) {
		t.Helper()
		w := do(h, "GET", "/api/apps/defaults", "", actor)
		if err := json.Unmarshal(w.Body.Bytes(), &v); w.Code != http.StatusOK || err != nil {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return v
	}
	folder := func(v defaultsView, key string) defaultFolder {
		for _, f := range v.Folders {
			if f.Key == key {
				return f
			}
		}
		return defaultFolder{}
	}
	snap := awakeSnap()
	snap.AppsHost = nil
	_ = s.store.SaveSnapshot(snap)
	if w := do(h, "GET", "/api/apps/defaults", "", actor); w.Code != http.StatusConflict {
		t.Errorf("without the apps module: %d", w.Code)
	}
	snap.AppsHost = &helperapi.AppsInfo{AppsDir: "/srv/apps", MediaRoots: []string{"/srv/media"}, Places: []helperapi.Place{{Path: "/srv/apps"}, {Path: "/mnt/big/apps"}}}
	snap.Storage = &storage.Result{Roots: []storage.Root{{Path: "/srv/media", Children: []storage.Child{{Name: "Music"}}}}}
	_ = s.store.SaveSnapshot(snap)
	if v := get(); folder(v, "music") != (defaultFolder{"music", "Music", "/srv/media/Music", false}) || v.Data != "/srv/apps" || len(v.Places) != 2 {
		t.Errorf("to start with: %+v", v)
	}
	for name, body := range map[string]string{
		"outside": `{"folders":{"music":"/etc"}}`, "no such place": `{"data":"/mnt/other"}`, "unknown field": `{"x":1}`,
	} {
		if w := do(h, "PUT", "/api/apps/defaults", body, actor); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if w := do(h, "PUT", "/api/apps/defaults", `{"folders":{"music":"/srv/media/songs","books":""},"data":"/mnt/big/apps","cache":"/srv/apps"}`, actor); w.Code != http.StatusOK {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	if v := get(); !folder(v, "music").Set || folder(v, "books").Set || v.Data != "/mnt/big/apps" {
		t.Errorf("saved: %+v", v)
	}

	w := do(h, "POST", "/api/actions", `{"action":"app_install","args":{"app":"navidrome"}}`, actor)
	if w.Code != http.StatusAccepted {
		t.Fatalf("install: %d %s", w.Code, w.Body)
	}
	var made struct{ ID string }
	_ = json.Unmarshal(w.Body.Bytes(), &made)
	c, _ := s.queue.Get(made.ID)
	o, err := catalogue.ParseOptions(c.Args["options"])
	if err != nil || o.Media["music"] != "/srv/media/songs" || o.Places["data"] != "/mnt/big/apps" {
		t.Errorf("installs with %q (%v)", c.Args["options"], err)
	}

	// The place is taken away in host.env: back to the usual one.
	snap.AppsHost.Places = nil
	_ = s.store.SaveSnapshot(snap)
	if v := get(); v.Data != "/srv/apps" || v.Places == nil {
		t.Errorf("a place that's gone: %+v", v)
	}
	if again := openAppDefaults(strings.TrimSuffix(s.appDefaults.path, "/app-defaults.json")); again.get().Folders["music"] != "/srv/media/songs" {
		t.Error("not kept")
	}
}
