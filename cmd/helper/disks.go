package main

import (
	"context"
	"errors"
	"os/exec"
	"time"

	"cirrusux/internal/disks"
	"cirrusux/internal/execx"
	"cirrusux/internal/helperapi"
)

// diskHealth reads the disks whose reading is due and prints them all. One
// slow disk can't use up the helper's whole time.
func diskHealth(ctx context.Context) (disks.Report, error) {
	r := disks.Reader{Sys: "/sys/block", File: helperapi.DisksFile, Proc: "/proc", Btrfs: "/sys/fs/btrfs", Smartctl: func(ctx context.Context, args ...string) ([]byte, error) {
		out, err := execx.Run(ctx, execx.Options{Timeout: 8 * time.Second}, "smartctl", args...)
		// Its exit code is a set of flags, repeated in the JSON.
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) && exit.ExitCode() > 0 {
			err = nil
		}
		return out, err
	}}
	return r.Read(ctx, time.Now())
}
