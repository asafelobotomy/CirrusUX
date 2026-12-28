package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/build"
)

// Without room for a new file, the result goes over the old status.
func TestResultOnAFullDisk(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root may write in any folder")
	}
	dir := t.TempDir()
	st := build.NewStatus(testRequest(t), time.Now())
	saveBuildStatus(dir, st)
	os.Chmod(dir, 0o500) // no new files, as on a full disk
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	finishStatus(&st, build.Passed, "")
	saveResult(dir, st)
	if got := readStatus(t, dir); got.State != build.Passed {
		t.Fatalf("%+v", got)
	}
}

func TestOverwriteJSON(t *testing.T) {
	p := filepath.Join(t.TempDir(), "status.json")
	os.WriteFile(p, []byte(strings.Repeat("x", 500)), 0o644)
	if err := overwriteJSON(p, map[string]int{"a": 1}); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(p); string(raw) != `{"a":1}` {
		t.Fatalf("%q", raw)
	}
	if overwriteJSON(p+".missing", 1) == nil {
		t.Fatal("made a new file")
	}
}

// Cancelling a build whose job is gone ends it; one that runs, or has its
// result, is left to its job.
func TestCancelEndsALostBuild(t *testing.T) {
	dir, _ := fakeBuild(t, func([]string) int { return 0 })
	// As Podman does after a kill: the service can't go before the step, and
	// the first try at each only stops it.
	const service, step = "0123456789ab", "fedcba987654"
	left := map[string]int{service: 2, step: 2}
	oldWait := sweepWait
	t.Cleanup(func() { sweepWait = oldWait })
	sweepWait = 0
	buildCmd = func(_ context.Context, out io.Writer, name string, args ...string) (int, error) {
		if args[0] == "ps" {
			fmt.Fprintln(out, "WARN[0000] something")
			for _, id := range []string{service, step} {
				if left[id] > 0 {
					fmt.Fprintln(out, id)
				}
			}
			return 0, nil
		}
		id := args[len(args)-1]
		if id == service && left[step] > 0 {
			return 125, nil
		}
		left[id]--
		return 0, nil
	}
	os.MkdirAll(filepath.Join(dir, "closed", "workspace"), 0o700)
	old, oldSweep := unitState, startSweep
	t.Cleanup(func() { unitState, startSweep = old, oldSweep })
	startSweep = func(_ context.Context, job string) error { sweepBuild(testConf, job); return nil }
	state := "active"
	unitState = func(context.Context, string) string { return state }
	st := build.NewStatus(testRequest(t), time.Now())
	st.Steps[0].State = build.Running
	saveBuildStatus(dir, st)
	if endLost(context.Background(), testJob) {
		t.Fatal("ended a build that runs")
	}
	state = "" // systemd didn't answer
	if endLost(context.Background(), testJob) {
		t.Fatal("ended a build without knowing")
	}
	state = "inactive"
	if _, err := buildCancel(context.Background(), testJob); err != nil {
		t.Fatal(err)
	}
	got := readStatus(t, dir)
	if _, err := os.Stat(filepath.Join(dir, "closed")); err == nil || left[service] != 0 || left[step] != 0 {
		t.Errorf("left its files or containers: %v", left)
	}
	if got.State != build.Cancelled || got.Finished == nil || got.Steps[0].State != build.Cancelled || !strings.Contains(got.Error, "without a result") {
		t.Fatalf("%+v", got)
	}
	if endLost(context.Background(), testJob) {
		t.Fatal("ended it twice")
	}
}

func TestKilledStepNamesMemory(t *testing.T) {
	dir, _ := fakeBuild(t, func(a []string) int {
		if a[1] == "run" {
			return 137
		}
		return 0
	})
	buildRun(testConf, testJob)
	if st := readStatus(t, dir); st.State != build.Failed || !strings.Contains(st.Error, "BUILD_MEMORY_MB") {
		t.Fatalf("%+v", st)
	}
}

func TestDefaultMemory(t *testing.T) {
	for machine, want := range map[int]int{0: 2048, 1024: 2048, 6000: 3000, 8192: 4096, 64000: 4096} {
		if got := defaultMemory(machine); got != want {
			t.Errorf("%d MB: %d, want %d", machine, got, want)
		}
	}
	if machineMemory() < 100 {
		t.Error("couldn't read this machine's memory")
	}
}

func TestPrivilegedNameInCapitals(t *testing.T) {
	var c conf
	if err := keys["BUILD_PRIVILEGED"](&c, "uq, XZram"); err != nil || len(c.Build.Privileged) != 2 || c.Build.Privileged[1] != "xzram" {
		t.Fatal(c.Build.Privileged, err)
	}
}
