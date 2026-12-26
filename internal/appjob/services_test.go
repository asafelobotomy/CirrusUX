package appjob

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/store"
)

const otherDigest = "sha256:2222222222222222222222222222222222222222222222222222222222222222"

func ownDef(t *testing.T, serial int64, edit func(a *catalogue.App)) *store.Signed {
	t.Helper()
	b, err := os.ReadFile("../../docs/examples/immich.json")
	if err != nil {
		t.Fatal(err)
	}
	var a catalogue.App
	if err := json.Unmarshal(b, &a); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(&a)
	}
	f, err := store.PackOwn(a, serial)
	if err != nil {
		t.Fatal(err)
	}
	return &f
}

// An app of the owner's own with four containers: installed, its files
// restored, changed, a change that fails, and removed.
func TestOwnAppWithServices(t *testing.T) {
	e, rt, media := testEnv(t)
	ctx := context.Background()
	photos := catalogue.Options{Media: map[string]string{"photos": filepath.Join(media, "music")}}
	req := Request{Job: "aaaa0001", Action: "install", App: "immich", Source: store.Own, Definition: ownDef(t, 5, nil), Options: photos}
	if b, _ := json.Marshal(req); true {
		if _, err := ParseRequest(b); err != nil {
			t.Fatalf("the request: %v (%d bytes)", err, len(b))
		}
	}
	if err := e.Run(ctx, req); err == nil || !strings.Contains(err.Error(), "APPS_OWN") {
		t.Fatalf("root didn't allow it: %v", err)
	}
	e.OwnApps = true
	rt.calls = nil
	if err := e.Run(ctx, req); err != nil {
		t.Fatal(err)
	}
	if len(rt.calls) != 5 || !strings.HasPrefix(rt.calls[4], "up immich") {
		t.Errorf("installing: %v", rt.calls)
	}
	appDir := filepath.Join(e.Host.AppsDir, "immich")
	pg := filepath.Join(appDir, "database", "PG_VERSION")
	if err := os.WriteFile(pg, []byte("19"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Restored, it starts with its real password, never the masked one.
	var got string
	rt.onUp = func(p catalogue.Plan) { got = p.Compose() }
	at := e.Now()
	e.Now = func() time.Time { at = at.Add(time.Minute); return at }
	if err := e.Restore(ctx, "aaaa0002", "immich", "b", func(_ context.Context, _, into string) (string, error) {
		d := filepath.Join(into, "immich")
		return d, os.MkdirAll(filepath.Join(d, "database"), 0o750)
	}); err != nil {
		t.Fatal(err)
	}
	secret, _ := os.ReadFile(filepath.Join(e.SecretsDir, "immich.json"))
	var have map[string]string
	json.Unmarshal(secret, &have)
	if have["db"] == "" || !strings.Contains(got, `POSTGRES_PASSWORD: "`+have["db"]+`"`) || strings.Contains(got, catalogue.MaskedSecret) {
		t.Error("the restored app doesn't have its password")
	}
	os.WriteFile(pg, []byte("19"), 0o600)

	// Its main image can't move alone.
	if err := e.Run(ctx, Request{Job: "aaaa0003", Action: "update", App: "immich", Tag: "v9.0.0", Digest: newDigest}); err == nil || !strings.Contains(err.Error(), "several containers") {
		t.Errorf("a version alone: %v", err)
	}
	next := func(serial int64) *store.Signed {
		return ownDef(t, serial, func(a *catalogue.App) {
			a.Tag, a.Digest = "v9.0.0", newDigest
			a.Services[2].Tag, a.Services[2].Digest = "v9.0.0", otherDigest
		})
	}
	up := Request{Job: "aaaa0004", Action: "update", App: "immich", Source: store.Own, Definition: next(4), Tag: "v9.0.0", Digest: newDigest}
	if err := e.Run(ctx, up); !errors.Is(err, store.ErrReplay) {
		t.Errorf("an older definition: %v", err)
	}
	// A failed change puts every container's files back and drops only the
	// images nothing needs.
	up.Definition, up.Job = next(6), "aaaa0005"
	rt.calls = nil
	e.Healthy, e.HealthTimeout = func(context.Context, string) error {
		os.WriteFile(pg, []byte("20"), 0o600)
		return errors.New("502")
	}, 20*time.Millisecond
	if err := e.Run(ctx, up); err == nil || !strings.Contains(err.Error(), "back on") {
		t.Errorf("no answer: %v", err)
	}
	if b, _ := os.ReadFile(pg); string(b) != "19" {
		t.Errorf("the database after a failed change: %q", b)
	}
	removed := func() (out []string) {
		for _, c := range rt.calls {
			if ref, ok := strings.CutPrefix(c, "rmi "); ok {
				out = append(out, ref[strings.Index(ref, "@")+1:])
			}
		}
		return
	}
	if r := removed(); !slices.Equal(r, []string{newDigest, otherDigest}) {
		t.Errorf("dropped images: %v", r)
	}

	e.Healthy = func(context.Context, string) error { return nil }
	up.Definition, up.Job, rt.calls = next(7), "aaaa0006", nil
	if err := e.Run(ctx, up); err != nil {
		t.Fatal(err)
	}
	if r := removed(); len(r) != 0 {
		t.Errorf("dropped images the previous version needs: %v", r)
	}
	// Back to the version before, with all its containers.
	rec, _ := e.record("immich")
	if err := e.Run(ctx, Request{Job: "aaaa0007", Action: "update", App: "immich", Tag: rec.PreviousTag, Digest: rec.PreviousDigest}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "immich-machine-learning:v4.0.1@") {
		t.Error("going back left a newer container")
	}
	rt.calls = nil
	if err := e.Run(ctx, Request{Job: "aaaa0008", Action: "remove", App: "immich"}); err != nil {
		t.Fatal(err)
	}
	if r := removed(); len(r) != 6 {
		t.Errorf("removing dropped %d images, want 6: %v", len(r), r)
	}
}

// Own definitions stay apart from the catalogues'.
func TestOwnAppBounds(t *testing.T) {
	e, _, media := testEnv(t)
	e.OwnApps = true
	ctx := context.Background()
	if err := e.Run(ctx, navidrome(media)); err != nil {
		t.Fatal(err)
	}
	o := catalogue.Options{Media: map[string]string{"photos": filepath.Join(media, "music")}}
	as := func(id string) *store.Signed { return ownDef(t, 9, func(a *catalogue.App) { a.ID = id }) }
	for name, r := range map[string]Request{
		"a built-in app's id":     {App: "jellyfin", Action: "install", Definition: as("jellyfin"), Options: o},
		"over a catalogue's app":  {App: "navidrome", Action: "update", Definition: as("navidrome"), Tag: "v4.0.1", Digest: newDigest},
		"another app inside":      {App: "photos", Action: "install", Definition: as("immich"), Options: o},
		"a folder outside media":  {App: "immich", Action: "install", Definition: as("immich"), Options: catalogue.Options{Media: map[string]string{"photos": "/etc"}}},
		"a signature that's junk": {App: "immich", Action: "install", Definition: &store.Signed{Data: as("immich").Data, Sig: "x"}, Options: o},
	} {
		r.Job, r.Source = "bbbb0001", store.Own
		if _, err := e.Check(r); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Podman: a unit for each container, and what an update drops is gone.
func TestPodmanServices(t *testing.T) {
	dir := t.TempDir()
	var ran []string
	p := Podman{UnitDir: filepath.Join(dir, "units"), Exec: func(_ context.Context, _ func(string), name string, args ...string) error {
		ran = append(ran, name+" "+strings.Join(args, " "))
		return nil
	}}
	var a catalogue.App
	b, _ := os.ReadFile("../../docs/examples/immich.json")
	json.Unmarshal(b, &a)
	h := catalogue.Host{AppsDir: dir, MediaRoots: []string{"/m"}, Secrets: map[string]string{"db": "x"}}
	plan := func() catalogue.Plan {
		pl, err := catalogue.Resolve(a, catalogue.Options{Media: map[string]string{"photos": "/m/p"}}, h)
		if err != nil {
			t.Fatal(err)
		}
		return pl
	}
	appDir := filepath.Join(dir, "immich")
	os.MkdirAll(appDir, 0o750)
	// Another app whose name starts the same isn't touched.
	other := filepath.Join(p.UnitDir, "cirrusux-immich-kiosk.container")
	os.MkdirAll(p.UnitDir, 0o755)
	os.WriteFile(other, nil, 0o644)
	if err := p.Up(context.Background(), plan(), appDir); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(p.UnitDir, "cirrusux-immich.*"))
	if len(files) != 5 {
		t.Errorf("units: %v", files)
	}
	if fi, _ := os.Stat(filepath.Join(p.UnitDir, "cirrusux-immich.database.container")); fi == nil || fi.Mode().Perm() != 0o600 {
		t.Error("a unit with a password isn't root's alone")
	}
	a.Services = a.Services[:2]
	ran = nil
	if err := p.Up(context.Background(), plan(), appDir); err != nil {
		t.Fatal(err)
	}
	if len(ran) != 3 || ran[0] != "systemctl stop cirrusux-immich.immich-machine-learning.service" {
		t.Errorf("dropping a service ran %v", ran)
	}
	ran = nil
	if err := p.Down(context.Background(), "immich", appDir); err != nil {
		t.Fatal(err)
	}
	files, _ = filepath.Glob(filepath.Join(p.UnitDir, "*"))
	if len(files) != 1 || files[0] != other || ran[len(ran)-1] != "podman network rm cirrusux-immich" {
		t.Errorf("left %v, ran %v", files, ran)
	}
}
