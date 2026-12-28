package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/execx"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/helperapi"
)

// How a build's result reaches its status file, also when the disk is full:
// a result that is lost leaves the build "running" for good.

// saveTries and saveWait are how often, and how far apart, the result is
// tried while the disk has no room; tests shorten the wait.
const saveTries = 10

var saveWait = 3 * time.Second

func saveResult(dir string, st build.Status) {
	path := filepath.Join(dir, "status.json")
	for try := 1; ; try++ {
		if fsutil.WriteJSON(path, st, 0o644) == nil || overwriteJSON(path, st) == nil || try == saveTries {
			return
		}
		time.Sleep(saveWait)
	}
}

// overwriteJSON writes over the file that is there, which takes no new room
// on the disk as long as the text is no longer than before.
func overwriteJSON(path string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteAt(raw, 0)
	if err == nil {
		err = f.Truncate(int64(len(raw)))
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// unitState asks systemd how a build's job is; tests replace it.
var unitState = func(ctx context.Context, job string) string {
	out, _ := execx.Run(ctx, execx.Options{}, "systemctl", "is-active", "cirrusux-job-"+job+".service")
	return strings.TrimSpace(string(out))
}

// endLost records the end of a build whose job is gone while its status
// still says it runs, as after a power cut, and reports whether it was one.
func endLost(ctx context.Context, job string) bool {
	if s := unitState(ctx, job); s != "inactive" && s != "failed" && s != "unknown" {
		return false
	}
	// Read after asking: a job that ended just now has saved its result.
	dir := filepath.Join(buildsDir, job)
	raw, err := os.ReadFile(filepath.Join(dir, "status.json"))
	var st build.Status
	if err != nil || json.Unmarshal(raw, &st) != nil || build.Finished(st.State) {
		return false
	}
	finishStatus(&st, build.Cancelled, "The build ended without a result. Its server may have restarted, or its disk was full")
	saveResult(dir, st)
	return true
}

// startSweep runs sweepBuild in a job of its own: inside the agent's sandbox
// (PrivateTmp) Podman hangs on a container whose monitor was killed. Tests
// replace it.
var startSweep = func(ctx context.Context, job string) error {
	_, err := launchJob(ctx, newJobID(), []string{"RuntimeMaxSec=10min"}, helperapi.CmdBuildSweep, job)
	return err
}

// sweepBuild removes what a lost build left: its containers first, as they
// may still write, then its files and secrets.
func sweepBuild(c conf, job string) {
	dir := filepath.Join(buildsDir, job)
	sweepContainers(c.ContainerRuntime, job)
	os.RemoveAll(filepath.Join(dir, "closed"))
	os.Remove(filepath.Join(dir, "source.tar.gz"))
	os.Remove(secretsFile(job))
	secrets, _ := filepath.Glob(filepath.Join(buildSecretsDir, job+"-*"))
	for _, d := range secrets {
		_ = os.Chmod(d, 0o700)
		os.RemoveAll(d)
	}
}

var containerID = regexp.MustCompile(`^[0-9a-f]{12,64}$`)

// sweepTries and sweepWait are how often, and how far apart, the containers
// a build left are looked for; tests shorten the wait.
const sweepTries = 8

var sweepWait = time.Second

// sweepContainers removes the containers a build left: running ones, when
// its job was killed, and stopped ones the runtime had no room to remove.
// It takes several rounds: Podman's first try at a container whose monitor
// was killed only stops it, and a service can't go before the step that
// uses its network.
func sweepContainers(runtime, job string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	for try := 1; ; try++ {
		var out bytes.Buffer
		if code, err := buildCmd(ctx, &out, runtime, "ps", "--all", "--quiet", "--filter", "label=cirrusux.build="+job); err != nil || code != 0 {
			return
		}
		left := false
		for _, id := range strings.Fields(out.String()) {
			if containerID.MatchString(id) {
				left = true
				buildCmd(ctx, io.Discard, runtime, "rm", "-f", "-v", id)
			}
		}
		if !left || try == sweepTries || ctx.Err() != nil {
			return
		}
		time.Sleep(sweepWait)
	}
}
