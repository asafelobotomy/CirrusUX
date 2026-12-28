package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"cirrusux/internal/build"
)

// appArmorOn reports whether the kernel uses AppArmor; tests replace it.
var appArmorOn = func() bool {
	b, _ := os.ReadFile("/sys/module/apparmor/parameters/enabled")
	return strings.TrimSpace(string(b)) == "Y"
}

// parseProfile loads a profile into the kernel, over one of the same name;
// tests replace it.
var parseProfile = func(ctx context.Context, text string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "apparmor_parser", "--replace", "--skip-cache")
	cmd.Stdin = strings.NewReader(text)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// loadProfile gives the steps their own AppArmor profile under Podman. If it
// can't be loaded they keep Podman's, which is as strict.
func (b *builder) loadProfile(ctx context.Context) {
	if b.rt() != "podman" || !appArmorOn() {
		return
	}
	if err := parseProfile(ctx, build.AppArmorText); err != nil {
		b.logf("The steps' AppArmor profile couldn't be loaded, so a step can't stop programs it started: %v\n", err)
		return
	}
	b.appArmor = build.AppArmorProfile
}
