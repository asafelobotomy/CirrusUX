package applink

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const key = "0123456789abcdef0123456789abcdef"

func TestKey(t *testing.T) {
	for _, c := range []struct{ id, file, want string }{
		{"sonarr", "<Config>\n  <Port>8989</Port>\n  <ApiKey>" + key + "</ApiKey>\n</Config>", key},
		{"bazarr", "addic7ed:\n  apikey: wrongwrongwrongwrong\nauth:\n  apikey: '" + key + "'\n  type: null\n", key},
		{"sabnzbd", "__version__ = 19\n[misc]\nnzb_key = wrongwrongwrongwrong\napi_key = " + key + "\n[servers]\n[[x]]\napi_key = no\n", key},
		{"qbittorrent", "[Preferences]\nAPIKey=wrongwrongwrongwrong\n\n[WebUI]\nAPIKey=qbt_abcdefghijklmnopqrstuvwxyzAB\n", "qbt_abcdefghijklmnopqrstuvwxyzAB"},
		{"seerr", `{"main":{"apiKey":"MTc5ODc3MDQyMzI2Nw=="}}`, "MTc5ODc3MDQyMzI2Nw=="},
		{"sonarr", "<Config><ApiKey>two\nlines and more of them</ApiKey></Config>", ""},
		{"sonarr", "not xml", ""},
		{"bazarr", "auth:\n  type: null\n", ""},
	} {
		if got := Key(c.id, []byte(c.file)); got != c.want {
			t.Errorf("%s: %q, want %q", c.id, got, c.want)
		}
	}
}

func TestPairs(t *testing.T) {
	if got := fmt.Sprint(Pairs("sonarr")); got != "[sonarr:qbittorrent sonarr:sabnzbd prowlarr:sonarr bazarr:sonarr seerr:sonarr]" {
		t.Error(got)
	}
	if len(Pairs("navidrome")) != 0 {
		t.Error("an app with no part in this")
	}
}

// arr is an app of the Sonarr family, as far as this package asks.
type arr struct {
	t    *testing.T
	list map[string][]resource
	log  []string
	fail string
}

func (a *arr) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.log = append(a.log, r.Method+" "+r.URL.String())
	if r.Header.Get("X-Api-Key") != key {
		w.WriteHeader(401)
		return
	}
	b, _ := io.ReadAll(r.Body)
	path := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/api/v3/"), "/api/v1/")
	kind, id, _ := strings.Cut(path, "/")
	switch {
	case id == "schema":
		json.NewEncoder(w).Encode([]resource{
			{"implementation": "Other", "fields": []any{}},
			{"implementation": "QBittorrent", "presets": []any{}, "fields": []any{map[string]any{"name": "host", "value": "localhost"}, map[string]any{"name": "port", "value": 8080}, map[string]any{"name": "apiKey"}, map[string]any{"name": "tvCategory", "value": "tv-sonarr"}}},
		})
	case r.Method == "GET":
		json.NewEncoder(w).Encode(append([]resource{}, a.list[kind]...))
	case r.Method == "POST" && a.fail != "":
		w.WriteHeader(400)
		io.WriteString(w, a.fail)
	case r.Method == "DELETE":
		a.list[kind] = nil
	default:
		var in resource
		if err := json.Unmarshal(b, &in); err != nil {
			a.t.Error(err)
		}
		if r.Method == "POST" {
			in["id"] = 7
			a.list[kind] = append(a.list[kind], in)
		} else {
			a.list[kind][0] = in
		}
	}
}

func TestDownloadClient(t *testing.T) {
	a := &arr{t: t, list: map[string][]resource{}}
	srv := httptest.NewServer(a)
	defer srv.Close()
	c, ctx := Client{HTTP: srv.Client()}, context.Background()
	sonarr := App{ID: "sonarr", Name: "Sonarr", URL: srv.URL, Port: 8989, Key: key}
	qb := App{ID: "qbittorrent", Name: "qBittorrent", Port: 8090, Key: "qbt_one"}

	if err := c.Make(ctx, sonarr, qb, false); err != nil {
		t.Fatal(err)
	}
	got := a.list["downloadclient"]
	if len(got) != 1 || got[0]["name"] != "qBittorrent" || got[0]["enable"] != true || got[0].field("host") != "qbittorrent" || got[0].field("port") != 8090.0 || got[0].field("apiKey") != "qbt_one" || got[0].field("tvCategory") != "tv-sonarr" {
		t.Fatalf("%v", got)
	}

	// The owner's settings stay when the address and key are given again.
	got[0]["enable"], got[0]["name"] = false, "Mine"
	got[0].set(map[string]any{"tvCategory": "mine"})
	qb.Port, qb.Key = 8091, "qbt_two"
	if err := c.Make(ctx, sonarr, qb, true); err != nil {
		t.Fatal(err)
	}
	got = a.list["downloadclient"]
	if len(got) != 1 || got[0]["enable"] != false || got[0]["name"] != "Mine" || got[0].field("tvCategory") != "mine" || got[0].field("port") != 8091.0 || got[0].field("apiKey") != "qbt_two" {
		t.Fatalf("refreshed: %v", got)
	}

	// Another server's is never touched.
	got[0].set(map[string]any{"host": "nas"})
	if err := c.Undo(ctx, sonarr, qb); err != nil || len(a.list["downloadclient"]) != 1 {
		t.Errorf("took away the owner's own: %v", err)
	}
	got[0].set(map[string]any{"host": "qbittorrent"})
	if err := c.Undo(ctx, sonarr, qb); err != nil || len(a.list["downloadclient"]) != 0 {
		t.Errorf("still there: %v", err)
	}
	// Taken away by the owner: not made again.
	if err := c.Make(ctx, sonarr, qb, true); err != nil || len(a.list["downloadclient"]) != 0 {
		t.Errorf("made again: %v", err)
	}

	a.fail = `[{"errorMessage":"Unable to connect"}]`
	if err := c.Make(ctx, sonarr, qb, false); err == nil || err.Error() != "Sonarr answered 400: Unable to connect" {
		t.Errorf("%v", err)
	}
	srv.Close()
	if err := c.Make(ctx, sonarr, qb, false); err == nil || strings.Contains(err.Error(), key) || strings.Contains(err.Error(), "qbt_") {
		t.Errorf("no answer: %v", err)
	}
}

func TestBazarr(t *testing.T) {
	settings, posts := `{"general":{"use_sonarr":false},"sonarr":{"ip":"sonarr"},"languages":[]}`, []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			io.WriteString(w, settings)
			return
		}
		_ = r.ParseForm()
		posts = append(posts, r.PostForm.Encode())
		w.WriteHeader(204)
	}))
	defer srv.Close()
	c, ctx := Client{HTTP: srv.Client()}, context.Background()
	b, s := App{ID: "bazarr", URL: srv.URL, Key: key}, App{ID: "sonarr", Port: 8989, Key: key}
	if err := c.Make(ctx, b, s, true); err != nil || len(posts) != 0 {
		t.Errorf("turned on what the owner turned off: %v %v", posts, err)
	}
	if err := c.Make(ctx, b, s, false); err != nil || len(posts) != 1 || posts[0] != "settings-general-use_sonarr=true&settings-sonarr-apikey="+key+"&settings-sonarr-ip=sonarr&settings-sonarr-port=8989" {
		t.Errorf("%v %v", posts, err)
	}
	settings = `{"general":{"use_sonarr":true},"sonarr":{"ip":"nas"}}`
	if c.Make(ctx, b, s, false) != nil || c.Undo(ctx, b, s) != nil || len(posts) != 1 {
		t.Errorf("changed a link to another server: %v", posts)
	}
	settings = `{"general":{"use_sonarr":true},"sonarr":{"ip":"sonarr"}}`
	if err := c.Undo(ctx, b, s); err != nil || len(posts) != 2 || posts[1] != "settings-general-use_sonarr=false" {
		t.Errorf("%v %v", posts, err)
	}
}

func TestSeerrSettings(t *testing.T) {
	old := []byte(`{"vapid":"a<b","big":12345678901234567890,"radarr":[{"id":3,"hostname":"nas","isDefault":true}],"sonarr":[]}`)
	app := App{ID: "radarr", Name: "Radarr", Port: 7878, Key: key}
	now, err := SeerrSettings(old, app, Library{"/data/films", 4, "HD-1080p"}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"a<b"`, "12345678901234567890", `"hostname": "nas"`, `"id": 4`, `"activeDirectory": "/data/films"`, `"isDefault": false`, `"minimumAvailability": "released"`} {
		if !strings.Contains(string(now), want) {
			t.Errorf("no %s in %s", want, now)
		}
	}
	if same, err := SeerrSettings(now, app, Library{}, true); err != nil || string(same) != string(now) {
		t.Errorf("changed for nothing: %v", err)
	}
	app.Key = strings.Repeat("f", 32)
	if other, _ := SeerrSettings(now, app, Library{}, true); !strings.Contains(string(other), app.Key) || strings.Contains(string(other), key) || !strings.Contains(string(other), "/data/films") {
		t.Errorf("new key: %s", other)
	}
	gone, err := SeerrWithout(now, "radarr")
	if err != nil || strings.Contains(string(gone), "/data/films") || !strings.Contains(string(gone), "nas") {
		t.Errorf("%s %v", gone, err)
	}
	if again, _ := SeerrSettings(gone, app, Library{}, true); string(again) != string(gone) {
		t.Error("made again")
	}
	if _, err := SeerrSettings([]byte("{"), app, Library{}, false); err == nil {
		t.Error("half a file")
	}
}
