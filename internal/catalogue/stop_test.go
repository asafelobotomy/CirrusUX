package catalogue

import (
	"strings"
	"testing"
	"time"
)

func TestStopSeconds(t *testing.T) {
	for _, bad := range []string{`"minVersion":"0.17.0","stopSeconds":601`, `"minVersion":"0.17.0","stopSeconds":-1`, `"minVersion":"0.16.0","stopSeconds":60`} {
		if _, err := Parse([]byte(strings.Replace(everyField, `"minVersion":"0.17.0","stopSeconds":60`, bad, 1))); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	a, err := Parse([]byte(everyField))
	if err != nil {
		t.Fatal(err)
	}
	h := Host{AppsDir: "/srv/apps", MediaRoots: []string{"/srv/media"}}
	p, err := Resolve(a, Options{Media: map[string]string{"media": "/srv/media/films"}}, h)
	if err != nil {
		t.Fatal(err)
	}
	// Every container of the app gets the time, its database too.
	if n := strings.Count(p.Compose(), "    stop_grace_period: 60s\n"); n != 2 {
		t.Errorf("%d containers with a stop time:\n%s", n, p.Compose())
	}
	for _, u := range p.Units() {
		if !strings.HasSuffix(u.Name, ".container") {
			continue
		}
		container, service, _ := strings.Cut(u.Text, "[Service]")
		// StopTimeout= would leave the app without a service on Podman 4.9.
		if !strings.Contains(container, "PodmanArgs=--stop-timeout=60\n") || strings.Contains(u.Text, "\nStopTimeout=") || !strings.Contains(service, "TimeoutStopSec=90\n") {
			t.Errorf("%s:\n%s", u.Name, u.Text)
		}
	}
	if a.StopTime() != 90*time.Second || (App{StopSeconds: 600}).StopTime() != 630*time.Second || (App{}).StopTime() != 90*time.Second {
		t.Error("StopTime")
	}
	a.StopSeconds = 0
	p, _ = Resolve(a, Options{Media: map[string]string{"media": "/srv/media/films"}}, h)
	if strings.Contains(p.Compose(), "stop_grace") || strings.Contains(p.Quadlet(), "topS") || strings.Contains(p.Quadlet(), "stop-t") {
		t.Error("an app without stopSeconds got a stop time")
	}
}
