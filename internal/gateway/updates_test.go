package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/registry"
	"cirrusux/internal/snapshot"
)

const (
	oldDigest = "sha256:38dc2727bfcfd5ede290f8ada114fc90368146f265ae4701ddddbcbe2a44ee52"
	newDigest = "sha256:5555555555555555555555555555555555555555555555555555555555555555"
)

func TestUpdates(t *testing.T) {
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/deluan/navidrome/tags/list"):
			fmt.Fprint(w, `{"tags":["0.64.2","0.65.0","0.65.1","0.66.0-rc1","latest"]}`)
		case strings.HasSuffix(r.URL.Path, "/deluan/navidrome/manifests/0.65.1"):
			w.Header().Set("Docker-Content-Digest", newDigest)
		default:
			http.NotFound(w, r)
		}
	}))
	defer reg.Close()

	s, h := newTestServer(t)
	s.registry = &registry.Client{Base: func(string) string { return reg.URL }}
	snap := awakeSnap()
	snap.Apps = []snapshot.App{{ID: "navidrome", Name: "Navidrome", Tag: "0.64.2", Digest: oldDigest, Image: "docker.io/deluan/navidrome"}}
	_ = s.store.SaveSnapshot(snap)

	w := do(h, "POST", "/api/updates/check", "", actor)
	var u Updates
	_ = json.Unmarshal(w.Body.Bytes(), &u)
	if w.Code != http.StatusOK || len(u.Apps) != 1 || u.Apps[0].Latest != "0.65.1" || u.Apps[0].Digest != newDigest {
		t.Fatalf("check: %d %s", w.Code, w.Body)
	}
	if got := s.store.Updates(); got.Apps[0].Latest != "0.65.1" {
		t.Error("result not kept")
	}

	post := func(tag, digest string) *httptest.ResponseRecorder {
		return do(h, "POST", "/api/actions", fmt.Sprintf(`{"action":"app_update","args":{"app":"navidrome","tag":%q,"digest":%q}}`, tag, digest), actor)
	}
	if w := post("0.66.0", newDigest); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "wasn't offered") {
		t.Errorf("unoffered version: %d %s", w.Code, w.Body)
	}
	if w := post("0.65.1", oldDigest); w.Code != http.StatusBadRequest {
		t.Errorf("offered tag with another digest: %d", w.Code)
	}
	if w := post("latest", newDigest); w.Code != http.StatusBadRequest {
		t.Errorf("latest: %d", w.Code)
	}
	w = post("0.65.1", newDigest)
	if w.Code != http.StatusAccepted {
		t.Fatalf("offered update: %d %s", w.Code, w.Body)
	}
	var created struct{ ID string }
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	c, _ := s.queue.Get(created.ID)
	if c.Label != "Started updating Navidrome to 0.65.1" || c.Undo == nil || c.Undo.Args["tag"] != "0.64.2" || c.Undo.Args["digest"] != oldDigest {
		t.Errorf("command = %+v undo %+v", c, c.Undo)
	}

	// After the update, going back to the previous version is allowed.
	snap.Apps[0] = snapshot.App{ID: "navidrome", Name: "Navidrome", Tag: "0.65.1", Digest: newDigest, PreviousTag: "0.64.2", PreviousDigest: oldDigest}
	_ = s.store.SaveSnapshot(snap)
	// And the list no longer offers what is installed now, before any new check.
	var after Updates
	_ = json.Unmarshal(do(h, "GET", "/api/updates", "", actor).Body.Bytes(), &after)
	if len(after.Apps) != 1 || after.Apps[0].Current != "0.65.1" || after.Apps[0].Latest != "" || after.Apps[0].Digest != "" {
		t.Errorf("the list after the update: %+v", after.Apps)
	}
	if w := post("0.64.2", oldDigest); w.Code != http.StatusAccepted {
		t.Errorf("rollback: %d %s", w.Code, w.Body)
	}
}

func TestBackWithOldData(t *testing.T) {
	s, h := newTestServer(t)
	snap := awakeSnap()
	snap.Apps = []snapshot.App{{ID: "navidrome", Name: "Navidrome", Tag: "0.65.1", Digest: newDigest, PreviousTag: "0.64.2", PreviousDigest: oldDigest}}
	_ = s.store.SaveSnapshot(snap)
	back := func(data string) *httptest.ResponseRecorder {
		return do(h, "POST", "/api/actions", fmt.Sprintf(`{"action":"app_update","args":{"app":"navidrome","tag":"0.64.2","digest":%q,"data":%q}}`, oldDigest, data), actor)
	}
	if w := back("before"); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "no copy") {
		t.Errorf("without a copy: %d %s", w.Code, w.Body)
	}
	at := time.Now()
	snap.Apps[0].PreviousData = &at
	_ = s.store.SaveSnapshot(snap)
	if w := back("all"); w.Code != http.StatusBadRequest {
		t.Errorf("another word: %d", w.Code)
	}
	if w := back("before"); w.Code != http.StatusAccepted {
		t.Fatalf("back: %d %s", w.Code, w.Body)
	}
	c := s.queue.Next(t.Context())
	if c.Args["data"] != "before" || c.Undo.Args["data"] != "before" || c.Undo.Args["tag"] != "0.65.1" || !strings.Contains(c.Label, "back to 0.64.2 with its data") {
		t.Errorf("queued %+v, undo %+v", c, c.Undo)
	}
}

func TestTheLastCheckIsReadAgainstWhatIsInstalled(t *testing.T) {
	u := Updates{Apps: []AppUpdate{{App: "a", Current: "1", Latest: "2", Digest: newDigest}, {App: "gone", Current: "1", Latest: "2"}, {App: "back", Current: "2"}}}
	snap := &snapshot.Snapshot{Apps: []snapshot.App{{ID: "a", Tag: "1"}, {ID: "back", Tag: "1"}}}
	got := asInstalledNow(u, snap)
	if len(got.Apps) != 2 || got.Apps[0].Latest != "2" || got.Apps[1].Current != "1" {
		t.Errorf("unchanged app or one that went back: %+v", got.Apps)
	}
	if got := asInstalledNow(u, nil); len(got.Apps) != 3 {
		t.Errorf("with no report the check should stand: %+v", got.Apps)
	}
}
