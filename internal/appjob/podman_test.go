package appjob

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/catalogue"
)

func TestPodmanService(t *testing.T) {
	var ran []string
	p := Podman{UnitDir: t.TempDir(), Exec: func(_ context.Context, _ func(string), name string, args ...string) error {
		ran = append(ran, strings.Join(args, " "))
		if args[0] == "reset-failed" {
			return errors.New("not loaded") // nothing to clear
		}
		return nil
	}}
	for _, u := range []string{"immich", "immich.database", "immich-kiosk"} {
		os.WriteFile(filepath.Join(p.UnitDir, "cirrusux-"+u+".container"), nil, 0o600)
	}
	for _, c := range []struct{ verb, name, want string }{
		{"stop", "immich", "stop cirrusux-immich.service|reset-failed cirrusux-immich.service|stop cirrusux-immich.database.service|reset-failed cirrusux-immich.database.service"},
		{"stop", "immich.database", "stop cirrusux-immich.database.service|reset-failed cirrusux-immich.database.service"},
		{"start", "immich", "start cirrusux-immich.service"},
		{"restart", "immich", "restart cirrusux-immich.service"},
	} {
		ran = nil
		if err := p.Service(context.Background(), c.verb, c.name); err != nil || strings.Join(ran, "|") != c.want {
			t.Errorf("%s %s: %v, ran %v", c.verb, c.name, err, ran)
		}
	}
	ran = nil
	if err := p.Service(context.Background(), "stop", "agent"); err == nil || ran != nil {
		t.Errorf("a service that is no app: %v, ran %v", err, ran)
	}
}

// A removed app's network service doesn't stay behind, and one that an older
// version left is stopped before the app is installed again.
func TestPodmanNetworkServices(t *testing.T) {
	var ran []string
	exists := false
	p := Podman{UnitDir: t.TempDir(), Exec: func(_ context.Context, _ func(string), name string, args ...string) error {
		ran = append(ran, strings.Join(args, " "))
		if args[0] == "network" && args[1] == "exists" && !exists {
			return errors.New("exit status 1")
		}
		return nil
	}}
	units := []catalogue.UnitFile{{Name: "cirrusux-immich.net.network"}, {Name: "cirrusux-immich.container"}, {Name: "shared.network"}}
	p.stopNetworks(context.Background(), p.lostNetworks(context.Background(), units))
	if got, want := strings.Join(ran, "|"), "network exists cirrusux-immich|network exists shared|stop cirrusux-immich.net-network.service|stop shared-network.service"; got != want {
		t.Errorf("ran %s", got)
	}
	ran, exists = nil, true
	p.stopNetworks(context.Background(), p.lostNetworks(context.Background(), units))
	if len(ran) != 2 {
		t.Errorf("networks that are there: ran %v", ran)
	}
	ran = nil
	for _, f := range []string{"cirrusux-immich.container", "cirrusux-immich.net.network"} {
		os.WriteFile(filepath.Join(p.UnitDir, f), nil, 0o600)
	}
	if err := p.Down(context.Background(), "immich", ""); err != nil || !strings.Contains(strings.Join(ran, "|"), "|stop cirrusux-immich.net-network.service|daemon-reload|network rm cirrusux-immich") {
		t.Errorf("%v, ran %v", err, ran)
	}
}
