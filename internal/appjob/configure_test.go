package appjob

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/store"
)

// sealed is Navidrome's definition as the source "extra" would publish it
// under the id music-box, changed by edit.
func sealed(t *testing.T, sec store.Secret, serial int64, expires time.Time, edit func(def map[string]any)) *store.Signed {
	t.Helper()
	b, err := os.ReadFile("../catalogue/apps/navidrome.json")
	if err != nil {
		t.Fatal(err)
	}
	var def map[string]any
	json.Unmarshal(b, &def)
	def["id"], def["name"] = "music-box", "Music Box"
	edit(def)
	raw, _ := json.Marshal(def)
	env, _, err := store.SealApp("extra", serial, expires, raw)
	if err != nil {
		t.Fatal(err)
	}
	return &store.Signed{Data: env, Sig: string(sec.Sign(env))}
}

var signups = map[string]any{"name": "SIGNUPS", "choices": []any{"true", "false"}, "default": "true", "label": "Allow new accounts"}

func signedEnv(t *testing.T) (*Env, *fakeRuntime, string, store.Secret) {
	e, rt, media := testEnv(t)
	key, sec, _ := store.GenerateKey("extra", nil)
	e.Sources = []store.Source{{Name: "extra", URL: "https://example.org/", Keys: []store.Key{key}}}
	return e, rt, media, sec
}

// An installed app's choices can be changed: it runs again with them, its
// record keeps them, and a change that doesn't start goes back by itself.
func TestConfigure(t *testing.T) {
	e, rt, media, sec := signedEnv(t)
	ctx := context.Background()
	later := e.Now().Add(24 * time.Hour)
	def := sealed(t, sec, 1, later, func(d map[string]any) { d["env"] = append(d["env"].([]any), signups) })
	music := map[string]string{"music": filepath.Join(media, "music")}
	if err := e.Run(ctx, Request{Job: "aaaa0001", Action: "install", App: "music-box", Source: "extra", Definition: def, Options: catalogue.Options{Media: music}}); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(e.Host.AppsDir, "music-box", "data", "library.db")
	os.WriteFile(data, []byte("the library"), 0o644)

	closed := catalogue.Options{Media: music, Env: map[string]string{"SIGNUPS": "false"}, Ports: map[string]int{"web": 4600}}
	for name, r := range map[string]Request{
		"same settings":   {Job: "aaaa0002", Action: "configure", App: "music-box", Options: catalogue.Options{Media: music}},
		"unknown choice":  {Job: "aaaa0002", Action: "configure", App: "music-box", Options: catalogue.Options{Media: music, Env: map[string]string{"SIGNUPS": "maybe"}}},
		"folder outside":  {Job: "aaaa0002", Action: "configure", App: "music-box", Options: catalogue.Options{Media: map[string]string{"music": "/etc"}}},
		"with a version":  {Job: "aaaa0002", Action: "configure", App: "music-box", Options: closed, Tag: "9.9.9", Digest: newDigest},
		"with definition": {Job: "aaaa0002", Action: "configure", App: "music-box", Options: closed, Source: "extra", Definition: def},
		"not installed":   {Job: "aaaa0002", Action: "configure", App: "navidrome", Options: closed},
	} {
		b, _ := json.Marshal(r)
		if _, perr := ParseRequest(b); perr == nil {
			if _, err := e.Check(r); err == nil {
				t.Errorf("%s: accepted", name)
			}
		}
	}
	taken := e.PortFree
	e.PortFree = func(port int, _ string) bool { return port != 4600 }
	if _, err := e.Check(Request{Job: "aaaa0003", Action: "configure", App: "music-box", Options: closed}); err == nil || !strings.Contains(err.Error(), "4600") {
		t.Errorf("a port in use: %v", err)
	}
	e.PortFree = taken

	rt.calls = nil
	if err := e.Run(ctx, Request{Job: "aaaa0004", Action: "configure", App: "music-box", Options: closed}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	if got := strings.Join(rt.calls, ","); got != "up music-box 0.64.2" {
		t.Errorf("calls = %v: its folders and image are left alone", rt.calls)
	}
	rec, _ := e.record("music-box")
	if rec.Options.Env["SIGNUPS"] != "false" || rec.MainPort != 4600 || rec.Tag != "0.64.2" || rec.Serial != 1 {
		t.Errorf("record = %+v", rec)
	}
	if s := status(t, e, "aaaa0004"); s.Step != "Music Box has its new settings" {
		t.Errorf("status = %+v", s)
	}
	if b, _ := os.ReadFile(data); string(b) != "the library" {
		t.Error("its data changed")
	}

	// New settings it doesn't answer with: the previous ones come back.
	e.Healthy = func(context.Context, string) error { return errors.New("502") }
	e.HealthTimeout = 50 * time.Millisecond
	rt.calls = nil
	err := e.Run(ctx, Request{Job: "aaaa0005", Action: "configure", App: "music-box", Options: catalogue.Options{Media: music}})
	if err == nil || !strings.Contains(err.Error(), "back on its previous") || len(rt.calls) != 2 {
		t.Fatalf("failed configure: %v, calls %v", err, rt.calls)
	}
	if rec, _ := e.record("music-box"); rec.Options.Env["SIGNUPS"] != "false" || rec.MainPort != 4600 {
		t.Errorf("a failed change was recorded: %+v", rec)
	}
}

// A newer definition may drop a choice, add a folder to choose, or pin an
// older version than the one installed: none of that breaks the update.
func TestUpdateToChangedDefinition(t *testing.T) {
	e, rt, media, sec := signedEnv(t)
	ctx := context.Background()
	later := e.Now().Add(24 * time.Hour)
	const first = "sha256:38dc2727bfcfd5ede290f8ada114fc90368146f265ae4701ddddbcbe2a44ee52"
	v1 := sealed(t, sec, 1, later, func(d map[string]any) { d["env"] = append(d["env"].([]any), signups) })
	music := map[string]string{"music": filepath.Join(media, "music")}
	opts := catalogue.Options{Media: music, Env: map[string]string{"SIGNUPS": "false"}}
	if err := e.Run(ctx, Request{Job: "bbbb0001", Action: "install", App: "music-box", Source: "extra", Definition: v1, Options: opts}); err != nil {
		t.Fatal(err)
	}
	// The owner took a newer version from the registry.
	if err := e.Run(ctx, Request{Job: "bbbb0002", Action: "update", App: "music-box", Tag: "0.66.0", Digest: newDigest}); err != nil {
		t.Fatal(err)
	}

	// Serial 2 drops the choice, adds a folder and a port, and still pins 0.64.2.
	os.MkdirAll(filepath.Join(media, "podcasts"), 0o755)
	v2 := sealed(t, sec, 2, later, func(d map[string]any) {
		d["volumes"] = append(d["volumes"].([]any), map[string]any{"name": "podcasts", "path": "/podcasts", "kind": "media", "label": "Podcasts folder"})
		d["ports"] = append(d["ports"].([]any), map[string]any{"name": "extra", "container": 9000, "host": 4999})
	})
	up := Request{Job: "bbbb0003", Action: "update", App: "music-box", Source: "extra", Definition: v2, Tag: "0.64.2", Digest: first}
	if _, err := e.Check(up); err == nil || !strings.Contains(err.Error(), "Podcasts folder") {
		t.Errorf("a folder nobody chose: %v", err)
	}
	// With the installed version kept and the new folder chosen, it goes.
	up.Tag, up.Digest = "0.66.0", newDigest
	up.Options = catalogue.Options{Media: map[string]string{"podcasts": filepath.Join(media, "podcasts")}}
	e.PortFree = func(port int, _ string) bool { return port != 4999 }
	if _, err := e.Check(up); err == nil || !strings.Contains(err.Error(), "4999") {
		t.Errorf("the definition's new port is in use: %v", err)
	}
	e.PortFree = func(int, string) bool { return true }
	wrong := up
	wrong.Tag, wrong.Digest = "0.70.0", nextDigest
	if _, err := e.Check(wrong); err == nil {
		t.Error("a definition update to a version that is neither its pin nor the installed one")
	}
	rt.calls = nil
	if err := e.Run(ctx, up); err != nil {
		t.Fatalf("update: %v", err)
	}
	if got := strings.Join(rt.calls, ","); !strings.Contains(got, "stop music-box,up music-box 0.66.0") {
		t.Errorf("calls = %v", rt.calls)
	}
	rec, _ := e.record("music-box")
	if rec.Tag != "0.66.0" || rec.Serial != 2 || len(rec.Options.Env) != 0 || rec.Options.Media["podcasts"] == "" || rec.Options.Media["music"] == "" {
		t.Errorf("record = %+v", rec)
	}
}

// The backup is refused before anything stops when the disk has no room.
func TestUpdateNeedsRoom(t *testing.T) {
	e, rt, media := testEnv(t)
	ctx := context.Background()
	if err := e.Run(ctx, navidrome(media)); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(e.Host.AppsDir, "navidrome", "data", "navidrome.db"), make([]byte, 4<<20), 0o644)
	e.Free = func(string) (uint64, error) { return 1 << 20, nil }
	rt.calls = nil
	err := e.Run(ctx, Request{Job: "cccc0001", Action: "update", App: "navidrome", Tag: "0.65.0", Digest: newDigest})
	if err == nil || !strings.Contains(err.Error(), "make room") {
		t.Fatalf("update without room: %v", err)
	}
	for _, c := range rt.calls {
		if strings.HasPrefix(c, "stop") || strings.HasPrefix(c, "up") {
			t.Errorf("it was touched: %v", rt.calls)
		}
	}
	e.Free = func(string) (uint64, error) { return 1 << 30, nil }
	if err := e.Run(ctx, Request{Job: "cccc0002", Action: "update", App: "navidrome", Tag: "0.65.0", Digest: newDigest}); err != nil {
		t.Fatal(err)
	}
}
