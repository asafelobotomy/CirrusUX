package appjob

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/catalogue"
)

const plainSecret = "Abcdefghij0123456789Abcdefghij0123456789"

func immichPlan(t *testing.T, apps string) catalogue.Plan {
	t.Helper()
	var a catalogue.App
	b, _ := os.ReadFile("../../docs/examples/immich.json")
	if err := json.Unmarshal(b, &a); err != nil {
		t.Fatal(err)
	}
	p, err := catalogue.Resolve(a, catalogue.Options{Media: map[string]string{"photos": "/m/p"}},
		catalogue.Host{AppsDir: apps, MediaRoots: []string{"/m"}, Secrets: map[string]string{"db": plainSecret}})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// noPlain fails when any file under dir holds the secret.
func noPlain(t *testing.T, dir string) {
	t.Helper()
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if b, _ := os.ReadFile(p); strings.Contains(string(b), plainSecret) {
				t.Errorf("%s holds the secret in the open", p)
			}
		}
		return nil
	})
}

func TestDockerGetsSecretsFromMemory(t *testing.T) {
	dir := t.TempDir()
	run := filepath.Join(dir, "run")
	var given, args string
	d := Docker{RunDir: run, Exec: func(_ context.Context, _ func(string), _ string, a ...string) error {
		args = strings.Join(a, " ")
		for i := range a {
			if a[i] == "--env-file" {
				b, _ := os.ReadFile(a[i+1])
				given = string(b)
				if fi, _ := os.Stat(a[i+1]); fi.Mode().Perm() != 0o600 {
					t.Errorf("the file: %v", fi.Mode())
				}
			}
		}
		if _, err := exec.LookPath("docker"); err == nil && a[0] == "compose" {
			// What docker compose itself makes of it (needs no server).
			out, err := exec.Command("docker", append(append([]string{}, a[:7]...), "config")...).CombinedOutput()
			if err != nil {
				if strings.Contains(string(out), "is not a docker command") || strings.Contains(string(out), "unknown shorthand flag") {
					return nil
				}
				t.Errorf("docker compose config: %v %s", err, out)
			} else if strings.Contains(args, " up ") && strings.Count(string(out), plainSecret) < 2 {
				t.Errorf("docker compose didn't fill the secret in:\n%s", out)
			}
		}
		return nil
	}}
	ctx, app := context.Background(), filepath.Join(dir, "immich")
	p := immichPlan(t, dir)
	if err := d.Up(ctx, p, app); err != nil {
		t.Fatal(err)
	}
	if given != "CIRRUS_SECRET_db="+plainSecret+"\n" || strings.Contains(args, plainSecret) {
		t.Errorf("given %q with %s", given, args)
	}
	noPlain(t, dir)
	for _, stop := range []func(context.Context, string, string) error{d.Stop, d.Down} {
		if err := stop(ctx, "immich", app); err != nil || strings.Contains(given, plainSecret) {
			t.Errorf("stopping: %v %q", err, given)
		}
	}
	if left, _ := os.ReadDir(run); len(left) != 0 {
		t.Errorf("left in memory: %v", left)
	}
	p.SecretValues = map[string]string{}
	if err := d.Up(ctx, immichPlan(t, dir), app); err != nil {
		t.Fatal(err)
	}
	if err := d.compose(ctx, "immich", filepath.Join(app, "compose.yml"), p.SecretValues, "up"); err == nil {
		t.Error("started without its secret")
	}
}

func TestUnitsLockAndOpen(t *testing.T) {
	secrets := map[string]string{"db": plainSecret, "api-key": "Z" + plainSecret}
	unit := "[Unit]\nDescription=x\n\n[Container]\nEnvironment=TZ=UTC\nEnvironment=DB=" + plainSecret +
		"\nEnvironment=\"URL=pg://a \\\"b\\\" c\\\\d 100%%:" + "Z" + plainSecret + "@db\"\nPublishPort=1:1\n\n[Service]\nRestart=always\n"
	locked := lockUnit("demo.db", unit, secrets)
	if strings.Contains(locked, plainSecret) || !strings.Contains(locked, "${CIRRUS_SECRET_apiDkey}@db") {
		t.Fatalf("locked:\n%s", locked)
	}
	for _, want := range []string{"\nEnvironmentFile=/run/cirrusux-apps/demo.db.env\n", "[Service]\nExecStartPre=" + HelperPath + " app-env demo.db\n", "\nEnvironment=TZ=UTC\n"} {
		if strings.Count(locked, want) != 1 {
			t.Errorf("no %q in\n%s", want, locked)
		}
	}
	if lockUnit("demo.db", locked, secrets) != locked {
		t.Error("locking twice changes it")
	}
	env, err := envOfUnit(locked, secrets)
	if err != nil || env != "DB="+plainSecret+"\nURL=pg://a \"b\" c\\d 100%:Z"+plainSecret+"@db\n" {
		t.Errorf("env: %v\n%s", err, env)
	}
	if back, err := unlockUnit("demo.db", locked, secrets); err != nil || back != unit {
		t.Errorf("opened: %v\n%s", err, back)
	}
	if _, err := envOfUnit(locked, map[string]string{"db": plainSecret}); err == nil {
		t.Error("a missing secret went unnoticed")
	}
}

// What 0.16.0 left in the open is locked, and comes back for it.
func TestRelock(t *testing.T) {
	e, _, _ := testEnv(t)
	root := filepath.Dir(e.SecretsDir)
	units := filepath.Join(root, "units")
	p := immichPlan(t, e.Host.AppsDir)
	write := func(path, text string) {
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(e.SecretsDir, "immich.json"):                                "{\n  \"db\": \"" + plainSecret + "\"\n}",
		filepath.Join(e.SecretsDir, "im.json"):                                    `{"db":"Q123456789012345678901234567890123456789"}`,
		filepath.Join(e.Host.AppsDir, "immich", "compose.yml"):                    p.Compose(),
		filepath.Join(e.ArchiveDir, "immich-20260101-000000", "compose.yml"):      p.Compose(),
		filepath.Join(e.Host.AppsDir, "immich", "data", "compose.yml"):            "the app's own",
		filepath.Join(e.ArchiveDir, "immich-20260101-000000", "data", "note.txt"): "the app's own",
	}
	for _, u := range p.Units() {
		files[filepath.Join(units, u.Name)] = u.Text
		files[filepath.Join(e.Host.AppsDir, "immich", u.Name)] = u.Text
	}
	for f, text := range files {
		write(f, text)
	}
	changed, err := e.Relock(units, false)
	if err != nil || len(changed) < 8 {
		t.Fatalf("Relock: %v %v", changed, err)
	}
	noPlain(t, root)
	if again, err := e.Relock(units, false); err != nil || len(again) != 0 {
		t.Errorf("a second time: %v %v", again, err)
	}
	run := filepath.Join(root, "run")
	if err := e.WriteUnitEnv(units, run, "immich.database"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(run, "immich.database.env")); !strings.Contains(string(b), "POSTGRES_PASSWORD="+plainSecret+"\n") {
		t.Errorf("env: %s", b)
	}
	if _, err := e.Relock(units, true); err != nil {
		t.Fatal(err)
	}
	for f, text := range files {
		if b, _ := os.ReadFile(f); strings.Join(strings.Fields(string(b)), "") != strings.Join(strings.Fields(text), "") {
			t.Errorf("%s didn't come back:\n%s", f, b)
		}
	}
}
