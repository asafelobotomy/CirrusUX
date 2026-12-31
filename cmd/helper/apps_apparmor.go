package main

import (
	"os"
	"strings"

	"cirrusux/internal/catalogue"
)

// The profiles the kernel has loaded, and where the server finds apps' at
// its next start; tests replace them.
var (
	loadedProfiles = "/sys/kernel/security/apparmor/profiles"
	appProfileFile = "/etc/apparmor.d/" + catalogue.AppProfile
)

// appsAppArmor is catalogue.Host's AppArmor. The profile counts only when
// it is loaded and will be again: Podman starts no container that names a
// profile it can't find.
func appsAppArmor(runtime string) string {
	if runtime != "podman" || !appArmorOn() {
		return ""
	}
	loaded, _ := os.ReadFile(loadedProfiles)
	_, err := os.Stat(appProfileFile)
	if err != nil || !strings.Contains("\n"+string(loaded), "\n"+catalogue.AppProfile+" (") {
		return catalogue.NoAppProfile
	}
	return catalogue.AppProfile
}
