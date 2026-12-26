package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/store"
)

// The official catalogue is read from a second address when its own gives
// nothing, a copy signed by someone else is no use, and the Sources card
// says until when the catalogue is signed.
func TestStoreSecondAddress(t *testing.T) {
	root := t.TempDir()
	ts := httptest.NewTLSServer(http.FileServer(http.Dir(root)))
	defer ts.Close()
	key, sec, _ := store.GenerateKey("cirrusstore", nil)
	_, other, _ := store.GenerateKey("cirrusstore", nil)
	jelly := builtInDef(t, "jellyfin", func(s string) string { return strings.Replace(s, `"description": "`, `"description": "Updated. `, 1) })
	defs, serials := map[string][]byte{"jellyfin": jelly}, map[string]int64{"jellyfin": 2}
	publish(t, filepath.Join(root, "forged"), other, "cirrusstore", 5, defs, serials)
	publish(t, filepath.Join(root, "copy"), sec, "cirrusstore", 1, defs, serials)

	official := store.Source{URL: ts.URL + "/gone/", Keys: []store.Key{key}}
	defer store.OverrideOfficialForTest(official)()
	cfg := testConfig()
	var err error
	if cfg.StoreMirrors, err = mirrorList(ts.URL + "/forged/, " + ts.URL + "/copy"); err != nil {
		t.Fatal(err)
	}
	s, h := newTestServerWith(t, cfg)
	s.storeClient = ts.Client()
	snap := awakeSnap()
	official.Name, official.Official = "cirrusstore", true
	snap.AppsHost = &helperapi.AppsInfo{Runtime: "podman", AppsDir: "/srv/cirrusux/apps", TZ: "UTC", UID: 990, GID: 990, Sources: []store.Info{official.Info()}}
	_ = s.store.SaveSnapshot(snap)

	w := do(h, "POST", "/api/store/refresh", "", actor)
	var v StoreView
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	if len(v.Sources) != 1 || v.Sources[0].Status != "ok" || v.Sources[0].Apps != 1 || v.Sources[0].Via != ts.URL+"/copy/" {
		t.Fatalf("refresh: %s", w.Body)
	}
	exp := v.Sources[0].Expires
	if exp == nil || time.Until(*exp) < 23*time.Hour || time.Until(*exp) > 25*time.Hour {
		t.Errorf("expires: %v", exp)
	}
	// A day left is inside the warning: the digest says so.
	lines := s.storeDigestLines(time.Now())
	if len(lines) != 1 || !strings.Contains(lines[0], "signed until") {
		t.Errorf("digest: %v", lines)
	}
	if got := s.storeDigestLines(time.Now().Add(-60 * 24 * time.Hour)); len(got) != 0 {
		t.Errorf("digest with two months left: %v", got)
	}

	// With no copy that verifies, the first address's reason stands.
	s.cfg.StoreMirrors = []string{ts.URL + "/forged/"}
	w = do(h, "POST", "/api/store/refresh", "", actor)
	v = StoreView{}
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	if v.Sources[0].Status != "unreachable" || !strings.Contains(v.Sources[0].Detail, "/gone/") || v.Sources[0].Via != "" {
		t.Errorf("no good copy: %s", w.Body)
	}

	// A third-party source has its one address.
	if got := s.addresses(store.Source{Name: "extra", URL: "https://example.org/"}); len(got) != 1 {
		t.Errorf("third-party addresses: %v", got)
	}
	// The built-in second address goes with the real official address only.
	if got := s.addresses(store.Source{Name: "cirrusstore", URL: store.OfficialURL, Official: true}); got[len(got)-1] != officialMirror {
		t.Errorf("official addresses: %v", got)
	}
}

func TestMirrorList(t *testing.T) {
	for _, bad := range []string{"http://example.org/", "example.org", "https://u:p@example.org/", "https://example.org/?x=1"} {
		if _, err := mirrorList(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	if got, err := mirrorList(""); err != nil || len(got) != 0 {
		t.Errorf("empty: %v %v", got, err)
	}
}
