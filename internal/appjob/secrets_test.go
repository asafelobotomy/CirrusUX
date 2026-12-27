package appjob

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/catalogue"
)

var dbSecret = []any{
	map[string]any{"name": "DB_PASSWORD", "value": "{{secret:db}}"},
	map[string]any{"name": "DB_URL", "value": "postgres://app:{{secret:db}}@db/app"},
}

func envOf(p catalogue.Plan, name string) string {
	for _, kv := range p.Env {
		if kv[0] == name {
			return kv[1]
		}
	}
	return ""
}

func secretOf(t *testing.T, e *Env, id, name string) string {
	t.Helper()
	app := catalogue.App{ID: id, Env: []catalogue.Env{{Name: "X", Value: "{{secret:" + name + "}}"}}}
	h, err := e.hostFor(app, false)
	if err != nil {
		t.Fatal(err)
	}
	return h.Secrets[name]
}

// An app's secret is made when it is installed, is the same after an update,
// a settings change and a failed update, and stays when the app is removed.
func TestSecretsStayTheSame(t *testing.T) {
	e, rt, media, sec := signedEnv(t)
	ctx := context.Background()
	later := e.Now().Add(24 * time.Hour)
	with := func(serial int64, edit func(map[string]any)) Request {
		def := sealed(t, sec, serial, later, func(d map[string]any) {
			d["env"] = append(d["env"].([]any), dbSecret...)
			d["minVersion"] = catalogue.SecretsSince
			if edit != nil {
				edit(d)
			}
		})
		return Request{App: "music-box", Source: "extra", Definition: def}
	}
	music := catalogue.Options{Media: map[string]string{"music": filepath.Join(media, "music")}}

	r := with(1, nil)
	r.Job, r.Action, r.Options = "aaaa0001", "install", music
	// Checking the request makes nothing.
	if _, err := e.Check(r); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(e.secretsFile("music-box")); err == nil {
		t.Fatal("a check wrote the secrets")
	}
	e.Run(ctx, r)
	if s := status(t, e, r.Job); s.State != "done" {
		t.Fatalf("install: %+v", s)
	}
	first := secretOf(t, e, "music-box", "db")
	if len(first) != 40 {
		t.Fatalf("secret: %q", first)
	}
	if raw, _ := os.ReadFile(e.secretsFile("music-box")); strings.Contains(string(raw), first) {
		t.Fatal("the secret is stored in the open")
	}
	if fi, err := os.Stat(e.secretsFile("music-box")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("secrets file: %v %v", fi, err)
	}
	if fi, _ := os.Stat(e.SecretsDir); fi.Mode().Perm() != 0o700 {
		t.Errorf("secrets folder: %v", fi.Mode())
	}
	if got := envOf(rt.last, "DB_URL"); got != "postgres://app:"+first+"@db/app" {
		t.Errorf("what ran: %q", got)
	}
	// Nothing the gateway reads holds it.
	for _, dir := range []string{e.RecordsDir, e.StatusDir} {
		filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if b, _ := os.ReadFile(p); strings.Contains(string(b), first) {
					t.Errorf("%s holds the secret", p)
				}
			}
			return nil
		})
	}

	// An update with a second secret keeps the first and makes the second.
	r = with(2, func(d map[string]any) {
		d["env"] = append(d["env"].([]any), map[string]any{"name": "TOKEN", "value": "{{secret:token}}"})
	})
	rec, _ := e.record("music-box")
	r.Job, r.Action, r.Tag, r.Digest = "aaaa0002", "update", rec.Tag, rec.Digest
	e.Run(ctx, r)
	if s := status(t, e, r.Job); s.State != "done" {
		t.Fatalf("update: %+v", s)
	}
	if got := secretOf(t, e, "music-box", "db"); got != first {
		t.Error("the update changed the secret")
	}
	token := secretOf(t, e, "music-box", "token")
	if len(token) != 40 || token == first {
		t.Errorf("second secret: %q", token)
	}

	// A change that doesn't start goes back, with the same secret.
	e.Healthy = func(context.Context, string) error { return errors.New("502") }
	e.HealthTimeout = 50 * time.Millisecond
	r = Request{Job: "aaaa0003", Action: "configure", App: "music-box", Options: music}
	r.Options.Ports = map[string]int{"web": 4999}
	if err := e.Run(ctx, r); err == nil || !strings.Contains(err.Error(), "back on its previous") {
		t.Fatalf("configure: %v", err)
	}
	if got := envOf(rt.last, "DB_PASSWORD"); got != first {
		t.Errorf("after going back: %q", got)
	}

	e.Run(ctx, Request{Job: "aaaa0004", Action: "remove", App: "music-box"})
	if got := secretOf(t, e, "music-box", "db"); got != first {
		t.Error("removing the app lost the secret its archived data needs")
	}
}

// A plan with a secret is written for root alone, also over an older file.
func TestPlanFilesWithSecrets(t *testing.T) {
	f := filepath.Join(t.TempDir(), "compose.yaml")
	os.WriteFile(f, []byte("old"), 0o644)
	if err := writePlan(f, "new", planMode(catalogue.Plan{Secrets: true})); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(f); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	if planMode(catalogue.Plan{}) != 0o644 {
		t.Error("an app with no secret lost its readable file")
	}
}

func TestNewSecret(t *testing.T) {
	a, _ := newSecret()
	b, _ := newSecret()
	if len(a) != 40 || a == b || strings.Trim(a, secretAlphabet) != "" {
		t.Errorf("%q %q", a, b)
	}
}
