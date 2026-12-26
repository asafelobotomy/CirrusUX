package catalogue

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func withSecrets(t *testing.T, minVersion string, values ...string) (App, error) {
	t.Helper()
	b, err := os.ReadFile("apps/navidrome.json")
	if err != nil {
		t.Fatal(err)
	}
	var def map[string]any
	json.Unmarshal(b, &def)
	env, _ := def["env"].([]any)
	for i, v := range values {
		env = append(env, map[string]any{"name": "S" + string(rune('A'+i)), "value": v})
	}
	def["env"] = env
	if minVersion != "" {
		def["minVersion"] = minVersion
	}
	raw, _ := json.Marshal(def)
	var a App
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatal(err)
	}
	return a, a.Validate()
}

func TestSecretPlaceholders(t *testing.T) {
	for _, bad := range []string{"{{secret}}", "{{secret:}}", "{{secret:DB}}", "{{secret:a b}}", "{{tz:x}}", "{{secret:" + strings.Repeat("a", 32) + "}}", "{{nope}}"} {
		if _, err := withSecrets(t, SecretsSince, bad); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
	// A definition with a secret must say it needs a CirrusUX that has them.
	if _, err := withSecrets(t, "", "{{secret:db}}"); err == nil || !strings.Contains(err.Error(), "minVersion") {
		t.Errorf("no minVersion: %v", err)
	}
	if _, err := withSecrets(t, "0.15.0", "{{secret:db}}"); err == nil {
		t.Error("an older minVersion was accepted")
	}
	a, err := withSecrets(t, SecretsSince, "{{secret:db}}", "postgres://app:{{secret:db}}@db/{{tz}}", "{{secret:admin-token}}")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(a.SecretNames(), ","); got != "admin-token,db" {
		t.Errorf("names: %s", got)
	}
}

func TestSecretsInAPlan(t *testing.T) {
	a, err := withSecrets(t, SecretsSince, "{{secret:db}}", "postgres://app:{{secret:db}}@db/{{tz}}")
	if err != nil {
		t.Fatal(err)
	}
	media := t.TempDir()
	h := Host{AppsDir: "/srv/apps", TZ: "UTC", UID: 990, GID: 990, MediaRoots: []string{media}}
	o := Options{Media: map[string]string{"music": media}}
	env := func(p Plan, name string) string {
		for _, kv := range p.Env {
			if kv[0] == name {
				return kv[1]
			}
		}
		return ""
	}

	// Without the secret (the panel's preview) its place is masked.
	p, err := Resolve(a, o, h)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Secrets || env(p, "SA") != MaskedSecret || env(p, "SB") != "postgres://app:"+MaskedSecret+"@db/UTC" {
		t.Errorf("masked: %v %q %q", p.Secrets, env(p, "SA"), env(p, "SB"))
	}

	// With it, every use of the name gets the same value.
	value := strings.Repeat("aB3", 12)
	h.Secrets = map[string]string{"db": value}
	if p, err = Resolve(a, o, h); err != nil {
		t.Fatal(err)
	}
	if env(p, "SA") != value || env(p, "SB") != "postgres://app:"+value+"@db/UTC" {
		t.Errorf("filled: %q %q", env(p, "SA"), env(p, "SB"))
	}
	if !strings.Contains(p.Compose(), value) || !strings.Contains(p.Quadlet(), value) {
		t.Error("the secret isn't in what runs")
	}

	// A value nobody generated never reaches a file.
	h.Secrets = map[string]string{"db": "x\nPodmanArgs=--privileged"}
	if p, err = Resolve(a, o, h); err != nil {
		t.Fatal(err)
	}
	if env(p, "SA") != MaskedSecret {
		t.Errorf("a made-up value got through: %q", env(p, "SA"))
	}

	// An app without one keeps readable files.
	plain, err := withSecrets(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if p, _ = Resolve(plain, o, h); p.Secrets {
		t.Error("an app with no secret is marked as having one")
	}
}
