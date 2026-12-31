package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/appjob"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/helperapi"
)

// newJobID is a random job ID, as helperapi.JobRe expects.
func newJobID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// launchJob starts `cirrusux-helper args...` as the transient unit
// cirrusux-job-<job>.service, with the given unit properties (a time
// limit, at least). The idle check counts these units as busy, so a job
// keeps a sleeping server awake until it's done.
func launchJob(ctx context.Context, job string, props []string, args ...string) (string, error) {
	appjob.PruneStatuses(helperapi.JobsDir, 7*24*time.Hour, time.Now())
	if os.MkdirAll(helperapi.JobsDir, 0o755) == nil {
		servicesOnly(helperapi.JobsDir)
	}
	self, _ := os.Executable()
	unit := "cirrusux-job-" + job
	argv := []string{"--quiet", "--collect", "--unit=" + unit}
	for _, p := range props {
		argv = append(argv, "--property="+p)
	}
	argv = append(append(argv, self), args...)
	if out, err := exec.CommandContext(ctx, "systemd-run", argv...).CombinedOutput(); err != nil {
		return "", fmt.Errorf("starting the job: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return unit, nil
}

// saveStatus writes a job's progress where the agent reads it.
func saveStatus(st appjob.Status) {
	_ = fsutil.WriteJSON(filepath.Join(helperapi.JobsDir, st.Job+".json"), st, 0o644)
}

// serviceGroup is the group CirrusUX's own services run in; setup makes it.
const serviceGroup = "cirrusux"

// lookupGroup and chown are the system's; tests replace them.
var (
	lookupGroup = user.LookupGroup
	chown       = os.Chown
)

// servicesOnly closes a folder the helper fills for the agent to read (job
// statuses, builds' logs) to every other account on the machine: root's,
// with the services' group let in to read, as setup does for its own log.
// On a machine without that group, or where the folder can't be handed to
// it, the folder stays as it was, so the agent is never shut out.
func servicesOnly(dir string) {
	g, err := lookupGroup(serviceGroup)
	if err != nil {
		return
	}
	gid, err := strconv.Atoi(g.Gid)
	if err != nil || chown(dir, 0, gid) != nil {
		return
	}
	_ = os.Chmod(dir, 0o750)
}
