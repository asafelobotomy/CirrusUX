package appjob

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/store"
)

// Unpack takes one folder out of a backup: it puts it somewhere under into
// and returns where.
type Unpack func(ctx context.Context, folder, into string) (string, error)

// Restore puts an installed app's folder back as it was in a backup. The
// folder it has now goes to the archive, whole, and comes back by itself if
// the app doesn't answer with the old one. The app keeps its version and
// its settings; only its files change.
func (e *Env) Restore(ctx context.Context, job, app, backup string, unpack Unpack) error {
	st := Status{Job: job, Action: "restore", App: app, Name: app, State: "running", Started: e.Now()}
	if !store.ValidName(app) {
		return e.finish(&st, errors.New("bad app"))
	}
	if unlock, err := e.lockApp(app); err == nil {
		defer unlock()
	}
	return e.finish(&st, e.restore(ctx, &st, backup, unpack))
}

// CheckRestore says why an app can't be restored, before a job starts.
func (e *Env) CheckRestore(app string) (Record, catalogue.Plan, error) {
	return e.restorePlan(app, false)
}

// restorePlan is what the restored app runs with, with create its secrets
// too.
func (e *Env) restorePlan(app string, create bool) (Record, catalogue.Plan, error) {
	if !e.installed(app) {
		return Record{}, catalogue.Plan{}, fmt.Errorf("%s isn't installed: install it first, then restore its files", app)
	}
	rec, err := e.record(app)
	if err != nil {
		return rec, catalogue.Plan{}, err
	}
	def, err := e.installedApp(rec)
	if err != nil {
		return rec, catalogue.Plan{}, err
	}
	plan, err := e.plan(e.running(rec, def), rec.Options, create)
	return rec, plan, err
}

func (e *Env) restore(ctx context.Context, st *Status, backup string, unpack Unpack) error {
	rec, plan, err := e.restorePlan(st.App, true)
	if err != nil {
		return err
	}
	st.Name = rec.Name
	appDir := filepath.Join(e.Host.AppsDir, st.App)
	if err := e.roomFor([]string{appDir}, e.ArchiveDir); err != nil {
		return err
	}

	// Unpacked beside the archive first, while the app still runs: a wrong
	// key or a damaged backup changes nothing.
	e.step(st, "Unpacking "+rec.Name+" from "+backup, "It keeps running meanwhile")
	if err := os.MkdirAll(e.ArchiveDir, 0o750); err != nil {
		return err
	}
	staging, err := os.MkdirTemp(e.ArchiveDir, ".restore-"+st.App+"-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	fresh, err := unpack(ctx, appDir, staging)
	if err != nil {
		return fmt.Errorf("%w; nothing was changed", err)
	}
	if fi, err := os.Lstat(fresh); err != nil || !fi.IsDir() {
		return errors.New("the backup holds no folder of this app; nothing was changed")
	}

	back := context.WithoutCancel(ctx)
	aside := filepath.Join(e.ArchiveDir, st.App+"-before-restore-"+e.Now().Format("20060102-150405"))
	e.step(st, "Stopping "+rec.Name, "")
	if err := e.Runtime.Stop(ctx, st.App, appDir); err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	if err := os.Rename(appDir, aside); err != nil {
		return errors.Join(fmt.Errorf("putting the current files aside: %w", err), e.Runtime.Up(back, plan, appDir))
	}
	err = os.Rename(fresh, appDir)
	if err == nil {
		err = e.ownFolders(plan, appDir)
	}
	if err == nil {
		e.step(st, "Starting "+rec.Name+" with the restored files", "")
		err = e.Runtime.Up(ctx, plan, appDir)
	}
	if err == nil {
		if url := e.healthURL(plan.App, plan); url != "" {
			e.step(st, "Waiting for "+rec.Name+" to answer", url)
			err = e.waitHealthy(ctx, url)
		}
	}
	if err == nil {
		st.Detail = "the files it had are in " + aside
		return nil
	}

	e.step(st, rec.Name+" didn't start with the restored files: going back", err.Error())
	_ = e.Runtime.Stop(back, st.App, appDir)
	if rerr := os.RemoveAll(appDir); rerr == nil {
		rerr = os.Rename(aside, appDir)
		if rerr != nil {
			return fmt.Errorf("the restore failed (%v), and so did putting the files back (%v); they're whole in %s", err, rerr, aside)
		}
	} else {
		return fmt.Errorf("the restore failed (%v), and the restored files can't be cleared (%v); the ones from before are whole in %s", err, rerr, aside)
	}
	if rerr := e.Runtime.Up(back, plan, appDir); rerr != nil {
		return fmt.Errorf("the restore failed (%v). The files from before are back, but %s didn't start: %v", err, rec.Name, rerr)
	}
	return fmt.Errorf("the restore failed (%v); %s has its files from before", err, rec.Name)
}
