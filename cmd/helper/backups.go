package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cirrusux/internal/appjob"
	"cirrusux/internal/execx"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/offsite"
	"cirrusux/internal/restore"
)

func init() {
	job := func(a []string) bool { return len(a) == 1 && helperapi.JobRe.MatchString(a[0]) }
	argChecks[helperapi.CmdCopySet] = job
	argChecks[helperapi.CmdBackupOpen] = job
	argChecks[helperapi.CmdBackupOpenRun] = job
}

// copyCommand is the copies in a second place (internal/offsite).
func copyCommand(ctx context.Context, c conf, sub string, args []string) (any, error) {
	st := offsite.Store{Dir: offsite.Dir, Run: offsite.RunTool, Now: time.Now, Box: rootBox}
	said := func(s string) helperapi.Result { return helperapi.Result{Output: []string{s}} }
	switch sub {
	case helperapi.CmdCopyStatus:
		s := st.Status(ctx)
		s.Running = unitRunning(ctx, helperapi.CopyUnit)
		return s, nil
	case helperapi.CmdCopySet:
		raw, err := readRequest(helperapi.RequestsDir, args[0])
		if err != nil {
			return nil, err
		}
		q, err := offsite.ParseRequest(raw)
		if err != nil {
			return nil, err
		}
		return said("backups are copied to " + q.Where()), st.Set(ctx, q)
	case helperapi.CmdCopyOff:
		return said("backups are no longer copied"), st.Off()
	case helperapi.CmdCopyNow:
		if st.Settings() == nil {
			return nil, errors.New("say where the copies go first")
		}
		return run(ctx, "systemctl", "start", "--no-block", helperapi.CopyUnit)
	}
	// The copy itself, in its own unit; what it says goes to the journal.
	ctx, cancel := context.WithTimeout(context.Background(), 24*time.Hour)
	defer cancel()
	err := st.Copy(ctx, c.BackupDir, c.BackupPrefix, func(s string) { fmt.Fprintln(os.Stderr, s) })
	if offsite.Recorded(err) {
		// The Backups page and a notice say so. A unit left as failed would
		// say it a third time, until the next good copy.
		fmt.Fprintln(os.Stderr, "the copy failed:", err)
		return said("failed: " + err.Error()), nil
	}
	return said("done"), err
}

// unitRunning is for a unit that does one job: while it does, systemd calls
// it activating, not active.
func unitRunning(ctx context.Context, unit string) bool {
	out, _ := execx.Run(ctx, execx.Options{}, "systemctl", "show", "-P", "ActiveState", unit)
	s := strings.TrimSpace(string(out))
	return s == "active" || s == "activating"
}

// openQueue is where a request that holds the owner's key waits the moment
// until its job reads it: in memory (/run), for root only.
var openQueue = "/run/cirrusux-restore"

// openCommand checks a backup, or restores one app from it.
func openCommand(ctx context.Context, c conf, sub, job string) (helperapi.Result, error) {
	if sub == helperapi.CmdBackupOpenRun {
		return openRun(c, job)
	}
	raw, err := readRequest(helperapi.RequestsDir, job)
	if err != nil {
		return helperapi.Result{}, err
	}
	q, err := restore.Parse(raw, job)
	if err != nil {
		return helperapi.Result{}, err
	}
	if _, err := backupFile(c, q.File); err != nil {
		return helperapi.Result{}, err
	}
	st := appjob.Status{Job: job, Action: "backup-check", App: "backup", Name: q.File, State: "running", Step: "Starting", Started: time.Now()}
	if q.Action == restore.App {
		if c.AppsDir == "" {
			return helperapi.Result{}, errors.New("there are no apps on this server")
		}
		env, err := appEnv(c)
		if err != nil {
			return helperapi.Result{}, err
		}
		rec, _, err := env.CheckRestore(q.App)
		if err != nil {
			return helperapi.Result{}, err
		}
		st.Action, st.App, st.Name = "restore", q.App, rec.Name
	}
	if err := os.MkdirAll(openQueue, 0o700); err != nil {
		return helperapi.Result{}, err
	}
	saved := filepath.Join(openQueue, job+".json")
	if err := fsutil.WriteFile(saved, raw, 0o600); err != nil {
		return helperapi.Result{}, err
	}
	saveStatus(st)
	unit, err := launchJob(ctx, job, []string{"RuntimeMaxSec=6h", "Nice=5"}, helperapi.CmdBackupOpenRun, job)
	if err != nil {
		os.Remove(saved)
		end(&st, err)
		return helperapi.Result{}, err
	}
	return helperapi.Result{Output: []string{"started as " + unit}}, nil
}

// backupFile is a backup's path, if it is one of this server's.
func backupFile(c conf, name string) (string, error) {
	l, err := backupList(c.BackupDir, c.BackupPrefix)
	if err != nil {
		return "", err
	}
	for _, f := range l.Files {
		if f.Name == name {
			return filepath.Join(c.BackupDir, name), nil
		}
	}
	return "", errors.New("that backup isn't on the server any more")
}

func end(st *appjob.Status, err error) {
	t := time.Now()
	st.Finished, st.State = &t, "done"
	if err != nil {
		st.State, st.Error = "failed", err.Error()
	}
	saveStatus(*st)
}

func openRun(c conf, job string) (helperapi.Result, error) {
	saved := filepath.Join(openQueue, job+".json")
	raw, err := os.ReadFile(saved)
	os.Remove(saved) // the key is in this process only from here on
	if err != nil {
		return helperapi.Result{}, err
	}
	q, err := restore.Parse(raw, job)
	if err != nil {
		return helperapi.Result{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Hour)
	defer cancel()
	if q.Action == restore.App {
		env, err := appEnv(c)
		if err != nil {
			return helperapi.Result{}, err
		}
		return helperapi.Result{Output: []string{"done"}}, env.Restore(ctx, job, q.App, q.File, func(ctx context.Context, folder, into string) (string, error) {
			file, err := backupFile(c, q.File)
			if err != nil {
				return "", err
			}
			return restore.Folder(ctx, file, q.Key, folder, into)
		})
	}
	st := appjob.Status{Job: job, Action: "backup-check", App: "backup", Name: q.File, State: "running", Step: "Opening it and reading all of it", Started: time.Now()}
	saveStatus(st)
	file, err := backupFile(c, q.File)
	var in restore.Contents
	if err == nil {
		in, err = restore.Look(ctx, file, q.Key, c.AppsDir)
	}
	if err != nil {
		// Not the step it stopped at: that reads as if it still ran.
		st.Step = "The check failed"
	}
	if err == nil {
		st.Step = "Your key opens it, and all of it can be read"
		st.Detail = fmt.Sprintf("%d files, %.1f GB", in.Files, float64(in.Bytes)/1e9)
		if len(in.Apps) > 0 {
			st.Detail += ". Apps in it: " + strings.Join(in.Apps, ", ")
		}
	}
	end(&st, err)
	return helperapi.Result{Output: []string{"done"}}, err
}
