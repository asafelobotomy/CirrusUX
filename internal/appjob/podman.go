package appjob

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"cirrusux/internal/catalogue"
)

// Podman runs apps as Quadlet units: systemd starts them at boot and
// restarts them, and `systemctl` stops them.
type Podman struct {
	Exec Exec
	// UnitDir is /etc/containers/systemd, or ~/.config/containers/systemd
	// for rootless Podman.
	UnitDir string
	// User runs rootless: user units, `systemctl --user`.
	User bool
}

func (p Podman) systemctl(ctx context.Context, args ...string) error {
	if p.User {
		args = append([]string{"--user"}, args...)
	}
	return p.Exec(ctx, nil, "systemctl", args...)
}

func (Podman) Name() string { return "podman" }

func (p Podman) Pull(ctx context.Context, ref, auth string, progress func(string)) error {
	if auth != "" {
		return p.Exec(ctx, progress, "podman", "pull", "--authfile", filepath.Join(auth, "config.json"), ref)
	}
	return p.Exec(ctx, progress, "podman", "pull", ref)
}

func (p Podman) unit(id string) string  { return filepath.Join(p.UnitDir, "cirrusux-"+id+".container") }
func (Podman) service(id string) string { return "cirrusux-" + id + ".service" }

// stop stops a service. Many apps end with an error code when they're told
// to stop, which would leave the service listed as failed, even once its
// app is removed; reset-failed clears that, and fails when there is nothing
// to clear.
func (p Podman) stop(ctx context.Context, service string) error {
	if err := p.systemctl(ctx, "stop", service); err != nil {
		return err
	}
	_ = p.systemctl(ctx, "reset-failed", service)
	return nil
}

// Service starts, stops or restarts the service of one app's container,
// named as the container is: "immich", or "immich.database" for one beside
// it. Its services stop with the app (PartOf), and start with it (Wants).
func (p Podman) Service(ctx context.Context, verb, container string) error {
	if _, err := os.Stat(p.unit(container)); err != nil {
		return fmt.Errorf("%s isn't an app CirrusUX runs with Podman", container)
	}
	if verb == "stop" {
		if err := p.stop(ctx, p.service(container)); err != nil || strings.Contains(container, ".") {
			return err
		}
		return p.stopExtras(ctx, p.extras(container))
	}
	return p.systemctl(ctx, verb, p.service(container))
}

// extras are the unit files beside an app's main one: its services' and
// its network's. An app's id has no dot, so these are its alone.
func (p Podman) extras(id string) []string {
	files, _ := filepath.Glob(filepath.Join(p.UnitDir, "cirrusux-"+id+".*.container"))
	nets, _ := filepath.Glob(filepath.Join(p.UnitDir, "cirrusux-"+id+".*.network"))
	return append(files, nets...)
}

// stopExtras stops the services whose unit files these are.
func (p Podman) stopExtras(ctx context.Context, files []string) error {
	var errs []error
	for _, f := range files {
		if name, ok := strings.CutSuffix(filepath.Base(f), ".container"); ok {
			errs = append(errs, p.stop(ctx, name+".service"))
		}
	}
	return errors.Join(errs...)
}

// stopNetworks stops the services that made these networks. Each stays
// "active" once its network is made, also when the network is gone, and
// then systemd wouldn't make it again for the next install.
func (p Podman) stopNetworks(ctx context.Context, files []string) {
	for _, f := range files {
		if name, ok := strings.CutSuffix(filepath.Base(f), ".network"); ok {
			_ = p.systemctl(ctx, "stop", name+"-network.service") // fails if it never ran
		}
	}
}

// lostNetworks are the network units among these whose network is gone, as
// after an app was removed by a version that left the service running.
func (p Podman) lostNetworks(ctx context.Context, units []catalogue.UnitFile) []string {
	var lost []string
	for _, u := range units {
		name, ok := strings.CutSuffix(u.Name, ".network")
		if ok && p.Exec(ctx, nil, "podman", "network", "exists", strings.TrimSuffix(name, ".net")) != nil {
			lost = append(lost, u.Name)
		}
	}
	return lost
}

func (p Podman) Up(ctx context.Context, plan catalogue.Plan, appDir string) error {
	if err := os.MkdirAll(p.UnitDir, 0o755); err != nil {
		return err
	}
	units := plan.Units()
	// Services the plan no longer has.
	var gone []string
	for _, f := range p.extras(plan.Name) {
		if !slices.ContainsFunc(units, func(u catalogue.UnitFile) bool { return u.Name == filepath.Base(f) }) {
			gone = append(gone, f)
		}
	}
	if err := p.stopExtras(ctx, gone); err != nil {
		return err
	}
	p.stopNetworks(ctx, gone)
	for _, f := range gone {
		if err := os.Remove(f); err != nil {
			return err
		}
		_ = os.Remove(filepath.Join(appDir, filepath.Base(f)))
	}
	for _, u := range units {
		if box, ok := strings.CutSuffix(strings.TrimPrefix(u.Name, "cirrusux-"), ".container"); ok {
			u.Text = lockUnit(box, u.Text, plan.SecretValues)
		}
		if err := writePlan(filepath.Join(p.UnitDir, u.Name), u.Text, planMode(plan)); err != nil {
			return err
		}
		// A copy beside the app's data, for the owner and the backups.
		_ = writePlan(filepath.Join(appDir, u.Name), u.Text, planMode(plan))
	}
	if err := p.systemctl(ctx, "daemon-reload"); err != nil {
		return err
	}
	p.stopNetworks(ctx, p.lostNetworks(ctx, units))
	// restart: starts it if stopped, and moves a running app to the new
	// unit; its services go with it (PartOf, Wants).
	return p.systemctl(ctx, "restart", p.service(plan.Name))
}

func (p Podman) RemoveImage(ctx context.Context, ref string) error {
	return p.Exec(ctx, nil, "podman", "image", "rm", ref)
}

func (p Podman) Down(ctx context.Context, appID, appDir string) error {
	if _, err := os.Stat(p.unit(appID)); err != nil {
		return nil
	}
	if err := p.Stop(ctx, appID, appDir); err != nil {
		return err
	}
	extras := p.extras(appID)
	p.stopNetworks(ctx, extras)
	for _, f := range append(extras, p.unit(appID)) {
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	if err := p.systemctl(ctx, "daemon-reload"); err != nil {
		return err
	}
	if len(extras) > 0 {
		// Empty by now. One left behind does no harm.
		_ = p.Exec(ctx, nil, "podman", "network", "rm", "cirrusux-"+appID)
	}
	return nil
}

func (p Podman) Stop(ctx context.Context, appID, _ string) error {
	if _, err := os.Stat(p.unit(appID)); err != nil {
		return nil
	}
	if err := p.stop(ctx, p.service(appID)); err != nil {
		return err
	}
	// Stopping the app stops these too (PartOf); this waits until they are,
	// so their files can be copied.
	return p.stopExtras(ctx, p.extras(appID))
}
