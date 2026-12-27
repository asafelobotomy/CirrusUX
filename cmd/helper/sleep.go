package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/execx"
	"cirrusux/internal/helperapi"
)

// The sleep and stay-awake modules: what the idle checker says, the holds
// that keep the server up, and sending it to sleep on request.

func idleStatus(c conf) (helperapi.IdleStatus, error) {
	st := helperapi.IdleStatus{State: map[string]string{}}
	if c.IdleStateDir == "" {
		return st, nil
	}
	entries, err := os.ReadDir(c.IdleStateDir)
	if err != nil {
		return st, err
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(c.IdleStateDir, e.Name()))
		if err != nil {
			continue
		}
		st.State[e.Name()] = strings.TrimSpace(truncate(string(b), maxStateLen))
	}
	if c.StayAwakeFile != "" {
		if b, err := os.ReadFile(c.StayAwakeFile); err == nil {
			s := strings.TrimSpace(string(b))
			st.StayAwake = &s
		}
	}
	return st, nil
}

// holdAwake runs the existing stay-awake script: minutes, or no argument
// for "until allow-sleep".
func holdAwake(ctx context.Context, c conf, arg string) (helperapi.Result, error) {
	if arg == "forever" {
		return run(ctx, c.StayAwakeBin)
	}
	return run(ctx, c.StayAwakeBin, arg)
}

// nudgeAwake keeps the server up for at least 10 minutes after an action
// (decision D3) without shortening a hold that is already longer.
func nudgeAwake(ctx context.Context, c conf) (helperapi.Result, error) {
	if b, err := os.ReadFile(c.StayAwakeFile); err == nil {
		s := strings.TrimSpace(string(b))
		if s == "" {
			return helperapi.Result{Output: []string{"held until allow-sleep; unchanged"}}, nil
		}
		if n, err := strconv.ParseInt(strings.Fields(s)[0], 10, 64); err == nil && time.Unix(n, 0).After(time.Now().Add(10*time.Minute)) {
			return helperapi.Result{Output: []string{"longer hold in place; unchanged"}}, nil
		}
	}
	return run(ctx, c.StayAwakeBin, "10")
}

// jobUnits are the units a job runs in (jobs.go): sleeping would stop one
// halfway.
const jobUnits = "cirrusux-job-*"

// sleepNow suspends the server a few seconds from now, which leaves time to
// say so. It doesn't sleep on a running job or backup. Timers that wake the server
// still do: systemd sets their alarm as it suspends.
func sleepNow(ctx context.Context, c conf) (helperapi.Result, error) {
	units := []string{"list-units", "--no-legend", "--plain", "--state=active,activating", jobUnits, helperapi.CopyUnit}
	if u := c.BackupUnit; u != "" {
		if !strings.Contains(u, ".") {
			u += ".service"
		}
		units = append(units, u)
	}
	out, err := execx.Run(ctx, execx.Options{}, "systemctl", units...)
	if err != nil {
		return helperapi.Result{}, err
	}
	if strings.TrimSpace(string(out)) != "" {
		return helperapi.Result{}, errors.New("a job is still running (an install, an update, a backup, a build or a measurement). Try again when it is done")
	}
	if _, err := run(ctx, "systemd-run", "--quiet", "--collect", "--on-active=5", "--unit=cirrusux-sleep-now", "systemctl", "suspend"); err != nil {
		return helperapi.Result{}, err
	}
	return helperapi.Result{Output: []string{"going to sleep in a few seconds"}}, nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
