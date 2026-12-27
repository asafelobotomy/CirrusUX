package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/helperapi"
)

// Where there are apps, the helper looks at a container's media folders before
// it starts, and a "no" keeps the runtime out of it. Stopping always works.
func TestStartChecksMedia(t *testing.T) {
	a, calls, posts := testAgent(t)
	a.collector.features = []string{helperapi.ModApps}
	ctx := context.Background()
	kavita := map[string]string{"name": "kavita"}
	if res := a.run(ctx, command{Action: "container_restart", Args: kavita}); !res.OK || len(posts()) != 1 {
		t.Fatalf("restart: %+v, posts %v", res, posts())
	}
	if got := strings.Join(calls(), ","); got != "app-media_kavita" {
		t.Errorf("helper calls = %s", got)
	}
	no := filepath.Join(t.TempDir(), "helper")
	os.WriteFile(no, []byte("#!/bin/sh\necho 'it leads out of the media folders' >&2\nexit 1\n"), 0o755)
	a.collector.Helper = []string{no}
	for _, action := range []string{"container_restart", "container_start"} {
		if res := a.run(ctx, command{Action: action, Args: kavita}); res.OK || !strings.Contains(res.Error, "leads out") {
			t.Errorf("%s: %+v", action, res)
		}
	}
	if len(posts()) != 1 {
		t.Errorf("a refused start reached the runtime: %v", posts())
	}
	if res := a.run(ctx, command{Action: "container_stop", Args: kavita}); !res.OK {
		t.Errorf("stop: %+v", res)
	}
}
