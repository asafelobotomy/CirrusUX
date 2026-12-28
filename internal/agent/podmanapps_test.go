package agent

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/snapshot"
)

func testRecords(t *testing.T, records map[string]string) {
	t.Helper()
	old := recordsDir
	t.Cleanup(func() { recordsDir = old })
	recordsDir = t.TempDir()
	for app, runtime := range records {
		os.WriteFile(filepath.Join(recordsDir, app+".json"), []byte(`{"app":"`+app+`","tag":"1.2.3","runtime":"`+runtime+`"}`), 0o600)
	}
}

// A Podman app is stopped and started through its service, also when its
// container is gone; anything else goes to the runtime.
func TestPodmanAppsGoThroughTheirService(t *testing.T) {
	a, calls, posts := testAgent(t)
	a.collector.features = []string{helperapi.ModApps}
	testRecords(t, map[string]string{"kavita": "podman", "immich": "podman", "jellyfin": "docker"})
	ctx := context.Background()
	for _, c := range [][2]string{{"container_stop", "kavita"}, {"container_start", "immich"}} {
		if res := a.run(ctx, command{Action: c[0], Args: map[string]string{"name": c[1]}}); !res.OK {
			t.Fatalf("%v: %+v", c, res)
		}
	}
	if got := strings.Join(calls(), ","); got != "app-service_stop_kavita,app-media_immich,app-service_start_immich" || len(posts()) != 0 {
		t.Errorf("helper calls = %s, posts %v", got, posts())
	}
	testRecords(t, map[string]string{"kavita": "docker"})
	if res := a.run(ctx, command{Action: "container_stop", Args: map[string]string{"name": "kavita"}}); !res.OK || len(posts()) != 1 {
		t.Errorf("Docker: %+v, posts %v", res, posts())
	}
}

func TestStoppedPodmanAppsAreListed(t *testing.T) {
	testRecords(t, map[string]string{"kavita": "podman", "jellyfin": "docker"})
	recordImmich(t, "podman")
	got := withStopped([]snapshot.Container{{Name: "kavita", State: "running"}, {Name: "zed", State: "running"}})
	var names []string
	for _, c := range got {
		names = append(names, c.Name)
		if on := c.Name == "kavita" || c.Name == "zed"; on != (c.State == "running") {
			t.Errorf("%+v", c)
		}
	}
	if !slices.IsSorted(names) || !slices.Contains(names, "immich") || !slices.Contains(names, "immich.database") || slices.Contains(names, "jellyfin") {
		t.Errorf("%v", names)
	}
}

// A restart says how long the container may take to stop. A Docker app from
// the store has that in its own settings.
func TestRestartGivesTimeToStop(t *testing.T) {
	a, calls, posts := testAgent(t)
	a.collector.features = []string{helperapi.ModApps}
	testRecords(t, nil)
	t.Cleanup(func() { fakeStopTimeout = "" })
	restart := func() {
		t.Helper()
		if res := a.run(context.Background(), command{Action: "container_restart", Args: map[string]string{"name": "kavita"}}); !res.OK {
			t.Fatalf("%+v", res)
		}
	}
	restart()
	fakeStopTimeout = `"StopTimeout":120`
	restart()
	testRecords(t, map[string]string{"kavita": "docker"})
	restart()
	if got, want := strings.Join(posts(), " "), "/containers/kavita/restart?t=10 /containers/kavita/restart?t=120 /containers/kavita/restart"; got != want {
		t.Errorf("posts %s, want %s", got, want)
	}
	testRecords(t, map[string]string{"kavita": "podman"})
	restart()
	if got := calls(); len(posts()) != 3 || got[len(got)-1] != "app-service_restart_kavita" {
		t.Errorf("a Podman app: helper calls %v, posts %v", got, posts())
	}
}
