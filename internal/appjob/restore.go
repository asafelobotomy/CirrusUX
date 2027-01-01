package appjob

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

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
	err := e.restore(ctx, &st, backup, unpack)
	if err == nil {
		e.link(ctx, &st, st.Action)
	}
	return e.finish(&st, err)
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
	stamp := st.App + "-before-restore-" + e.Now().Format("20060102-150405")
	swaps := []*swap{}
	for _, h := range e.homes(st.App, rec.Options) {
		if err := e.roomFor([]string{h.dir}, h.archive); err != nil {
			return err
		}
		swaps = append(swaps, &swap{home: h, aside: filepath.Join(h.archive, stamp)})
	}

	// Unpacked beside the archive first, while the app still runs: a wrong
	// key or a damaged backup changes nothing.
	left, found := "", false
	for _, w := range swaps {
		e.step(st, "Unpacking "+rec.Name+" from "+backup, "It keeps running meanwhile")
		if err := os.MkdirAll(w.archive, 0o750); err != nil {
			return err
		}
		staging, err := os.MkdirTemp(w.archive, ".restore-"+st.App+"-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(staging)
		w.fresh, err = unpack(ctx, w.dir, staging)
		if len(swaps) > 1 && errors.Is(err, fs.ErrNotExist) {
			// A disk this backup doesn't take, or an app with nothing in
			// AppsDir itself.
			w.fresh = ""
			if _, err := os.Stat(w.dir); err == nil {
				left += ". The backup doesn't hold " + w.dir + ", which stays as it is"
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("%w; nothing was changed", err)
		}
		if fi, err := os.Lstat(w.fresh); err != nil || !fi.IsDir() {
			return errors.New("the backup holds no folder of this app; nothing was changed")
		}
		found = true
	}
	if !found {
		return errors.New("the backup holds no folder of this app; nothing was changed")
	}

	back := context.WithoutCancel(ctx)
	e.step(st, "Stopping "+rec.Name, "")
	if err := e.Runtime.Stop(ctx, st.App, appDir); err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	for _, w := range swaps {
		if err = w.put(); err != nil {
			break
		}
	}
	set := []string{} // where the files it had went
	for _, w := range swaps {
		if w.moved {
			set = append(set, w.aside)
		}
	}
	if err == nil {
		err = e.ownFolders(plan)
	}
	if err == nil {
		err = e.adopt(plan)
	}
	if err == nil {
		e.step(st, "Starting "+rec.Name+" with the restored files", "")
		err = e.up(ctx, plan, appDir)
	}
	if err == nil {
		if url := e.healthURL(plan.App, plan); url != "" {
			e.step(st, "Waiting for "+rec.Name+" to answer", url)
			err = e.waitHealthy(ctx, url)
		}
	}
	if err == nil {
		st.Detail = "the files it had are in " + strings.Join(set, " and ") + left
		return nil
	}

	e.step(st, rec.Name+" didn't start with the restored files: going back", err.Error())
	_ = e.Runtime.Stop(back, st.App, appDir)
	for _, w := range swaps {
		if rerr := w.back(); rerr != nil {
			return fmt.Errorf("the restore failed (%v), and so did putting the files back (%v); they're whole in %s", err, rerr, w.aside)
		}
	}
	if rerr := e.up(back, plan, appDir); rerr != nil {
		return fmt.Errorf("the restore failed (%v). The files from before are back, but %s didn't start: %v", err, rec.Name, rerr)
	}
	return fmt.Errorf("the restore failed (%v); %s has its files from before", err, rec.Name)
}

// swap puts a restored folder in the place of an app's own, and back.
type swap struct {
	home
	fresh, aside string // fresh is "" for a folder that stays
	moved, in    bool   // the current files are aside; the restored ones are in
}

func (w *swap) put() error {
	if w.fresh == "" {
		return nil
	}
	// It may have none now: an app needn't have a folder on every disk.
	if err := os.Rename(w.dir, w.aside); err == nil {
		w.moved = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("putting the current files aside: %w", err)
	}
	err := os.Rename(w.fresh, w.dir)
	w.in = err == nil
	return err
}

func (w *swap) back() error {
	if w.in {
		if err := os.RemoveAll(w.dir); err != nil {
			return err
		}
	}
	if !w.moved {
		return nil
	}
	return os.Rename(w.aside, w.dir)
}
