package appjob

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/fsutil"
)

// update moves an installed app to another version: back up its own
// folders, start the new version, and if it doesn't answer, put the folders
// and the previous version back by itself.
//
// app is the definition to move to: the installed one with another pin, a
// newer signed definition (from), or the previous one, to roll back.
func (e *Env) update(ctx context.Context, st *Status, app catalogue.App, tag, digest string, from origin, more catalogue.Options) error {
	rec, err := e.record(app.ID)
	if err != nil {
		return err
	}
	oldPlan, newPlan, err := e.updatePlans(app, rec, tag, digest, more, false)
	if err != nil {
		return err
	}
	current, next := oldPlan.App, newPlan.App
	prevDigest := current.Digest
	appDir := filepath.Join(e.Host.AppsDir, app.ID)

	e.step(st, "Downloading "+app.Image+":"+tag, "")
	if err := e.Runtime.Pull(ctx, next.ImageRef(), func(line string) { e.step(st, st.Step, line) }); err != nil {
		return fmt.Errorf("download: %w", err)
	}

	// Settings and data are copied aside first; the cache isn't worth it.
	backup := filepath.Join(e.ArchiveDir, fmt.Sprintf("%s-before-%s-%s", app.ID, rec.Tag, e.Now().Format("20060102-150405")))
	var names, dirs []string
	for _, v := range current.Volumes {
		src := filepath.Join(appDir, v.Name)
		if v.Kind != catalogue.KindConfig && v.Kind != catalogue.KindData {
			continue
		}
		if _, err := os.Stat(src); err == nil {
			names, dirs = append(names, v.Name), append(dirs, src)
		}
	}
	if err := e.roomFor(dirs, e.ArchiveDir); err != nil {
		return err
	}

	// Stopped while it's copied: a copy of files an app is writing (its
	// database, say) may be one nothing can be restored from.
	back := context.WithoutCancel(ctx)
	e.step(st, "Stopping "+app.Name+" to back up its settings and data", backup)
	if err := e.Runtime.Stop(ctx, app.ID, appDir); err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	for _, name := range names {
		err := os.MkdirAll(backup, 0o750)
		if err == nil {
			err = e.copy(filepath.Join(appDir, name), filepath.Join(backup, name))
		}
		if err != nil {
			if rerr := e.Runtime.Up(back, oldPlan, appDir); rerr != nil {
				return fmt.Errorf("backup: %v; and starting %s again failed: %v", err, app.Name, rerr)
			}
			return fmt.Errorf("backup: %w; %s runs on %s as before", err, app.Name, rec.Tag)
		}
	}

	e.step(st, fmt.Sprintf("Starting %s %s", app.Name, tag), "")
	if err = e.ownFolders(newPlan, appDir); err == nil {
		err = e.Runtime.Up(ctx, newPlan, appDir)
	}
	if err == nil {
		if url := e.healthURL(next, newPlan); url != "" {
			e.step(st, "Waiting for "+app.Name+" to answer", url)
			err = e.waitHealthy(ctx, url)
		}
	}
	if err != nil {
		e.step(st, fmt.Sprintf("%s %s didn't work: going back to %s", app.Name, tag, rec.Tag), err.Error())
		// The version that didn't work may still be running and writing.
		_ = e.Runtime.Stop(back, app.ID, appDir)
		var restoreErrs []string
		for _, name := range names {
			dst := filepath.Join(appDir, name)
			rerr := os.RemoveAll(dst)
			if rerr == nil {
				rerr = e.copy(filepath.Join(backup, name), dst)
			}
			if rerr != nil {
				restoreErrs = append(restoreErrs, name+": "+rerr.Error())
			}
		}
		if len(restoreErrs) > 0 {
			// Don't start the old version on half its data: say where it is.
			return fmt.Errorf("update failed (%v), and putting %s's folders back failed too (%s); they're whole in %s",
				err, app.Name, strings.Join(restoreErrs, "; "), backup)
		}
		if rerr := e.Runtime.Up(back, oldPlan, appDir); rerr != nil {
			return fmt.Errorf("update failed (%v), and so did going back: %v; the backup is in %s", err, rerr, backup)
		}
		if digest != prevDigest {
			e.dropImage(back, app, digest) // the version that didn't work
		}
		return fmt.Errorf("update failed (%v); %s is back on %s", err, app.Name, rec.Tag)
	}

	e.step(st, "Recording the update", "")
	// Only the version before this one is kept, to go back to: the one
	// before that has no use any more.
	if d := rec.PreviousDigest; d != "" && d != prevDigest && d != digest {
		e.dropImage(ctx, app, d)
	}
	rec.PreviousTag, rec.PreviousDigest = rec.Tag, prevDigest
	rec.PreviousSource, rec.PreviousSerial, rec.PreviousDefinition = rec.Source, rec.Serial, rec.Definition
	rec.Tag, rec.Digest, rec.Updated = tag, digest, e.Now()
	rec.Source, rec.Serial, rec.Definition = from.Source, from.Serial, from.Signed
	rec.Name, rec.MainPort, rec.HTTPS = app.Name, hostPortOf(newPlan, app.MainPort()), app.MainPort().HTTPS
	rec.Options = optionsOf(newPlan, rec.Options, more)
	st.Detail = "backup in " + backup
	return fsutil.WriteJSON(filepath.Join(e.RecordsDir, app.ID+".json"), rec, 0o644)
}

// optionsOf are the choices an updated app runs with: the recorded ones the
// new definition still has, and any the update brought.
func optionsOf(p catalogue.Plan, recorded, more catalogue.Options) catalogue.Options {
	o := withOptions(fitOptions(p.App, recorded), more)
	if len(o.Ports) == 0 {
		o.Ports = nil
	}
	if len(o.Media) == 0 {
		o.Media = nil
	}
	if len(o.Env) == 0 {
		o.Env = nil
	}
	if len(o.Devices) == 0 {
		o.Devices = nil
	}
	return o
}

func (e *Env) copy(src, dst string) error {
	if e.Copy != nil {
		return e.Copy(src, dst)
	}
	return CopyTree(src, dst)
}

// dropImage removes one version's image, if nothing else uses it. Failing
// to (another container shares it) never fails the job.
func (e *Env) dropImage(ctx context.Context, app catalogue.App, digest string) {
	_ = e.Runtime.RemoveImage(context.WithoutCancel(ctx), app.Image+"@"+digest)
}
