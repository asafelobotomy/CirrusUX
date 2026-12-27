package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/execx"
	"cirrusux/internal/fsutil"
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
