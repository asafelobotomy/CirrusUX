package appjob

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
