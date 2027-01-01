package main

import (
	"os"
	"path/filepath"
	"testing"

	"cirrusux/internal/catalogue"
)

// An app names the profile only where it is loaded and stays so.
func TestAppsAppArmor(t *testing.T) {
	oldOn, oldLoaded, oldFile := appArmorOn, loadedProfiles, appProfileFile
	t.Cleanup(func() { appArmorOn, loadedProfiles, appProfileFile = oldOn, oldLoaded, oldFile })
	for _, c := range []struct {
		name, runtime string
		on            bool
		loaded        string
		file          bool
		want          string
	}{
		{"in place", "podman", true, "crun (unconfined)\ncirrusux-app (enforce)\n", true, catalogue.AppProfile},
		{"first", "podman", true, "cirrusux-app (enforce)\n", true, catalogue.AppProfile},
		{"not loaded", "podman", true, "crun (unconfined)\nold-cirrusux-app (enforce)\n", true, catalogue.NoAppProfile},
		{"gone at the next start", "podman", true, "cirrusux-app (enforce)\n", false, catalogue.NoAppProfile},
		{"no AppArmor", "podman", false, "", true, ""},
		{"Docker", "docker", true, "cirrusux-app (enforce)\n", true, ""},
	} {
		dir := t.TempDir()
		appArmorOn = func() bool { return c.on }
		loadedProfiles, appProfileFile = filepath.Join(dir, "profiles"), filepath.Join(dir, "cirrusux-app")
		if err := os.WriteFile(loadedProfiles, []byte(c.loaded), 0o600); err != nil {
			t.Fatal(err)
		}
		if c.file {
			if err := os.WriteFile(appProfileFile, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got := appsAppArmor(c.runtime); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
