package appjob

import (
	"context"
	"fmt"
	"path/filepath"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/fsutil"
)

// update moves an installed app to another version: back up its own
// folders, start the new version, and if it doesn't answer, put the folders
// and the previous version back by itself.
//
// app is the definition to move to: the installed one with another pin, a
// newer signed definition (from), or the previous one, to roll back. With
// withData, the previous one also gets its data from before the update.
func (e *Env) update(ctx context.Context, st *Status, app catalogue.App, tag, digest string, from origin, more catalogue.Options, withData bool) error {
	rec, err := e.record(app.ID)
	if err != nil {
		return err
	}
	oldPlan, newPlan, err := e.updatePlans(app, rec, tag, digest, more, true)
	if err != nil {
		return err
	}
	current, next := oldPlan.App, newPlan.App
	prevDigest := current.Digest
	appDir := filepath.Join(e.Host.AppsDir, app.ID)

	if err := e.download(ctx, st, next); err != nil {
		return err
	}

	// Settings and data are copied aside first; the cache isn't worth it.
	stamp := fmt.Sprintf("%s-from-%s-%s", app.ID, rec.Tag, e.Now().Format("20060102-150405"))
	backup := filepath.Join(e.ArchiveDir, stamp)
	kept := e.keeps(current, rec.Options, stamp)
	var old []keep
	if withData {
		opts := optionsOf(newPlan, rec.Options, more)
		if old, err = e.oldCopy(newPlan, opts, rec.PreviousCopy); err == nil {
			err = e.roomForOld(old)
		}
		kept = both(kept, e.keeps(next, opts, stamp))
	} else {
		err = e.roomForAll(kept)
	}
	if err != nil {
		return err
	}

	// Stopped while it's copied: a copy of files an app is writing (its
	// database, say) may be one nothing can be restored from.
	back := context.WithoutCancel(ctx)
	e.step(st, "Stopping "+app.Name+" to back up its settings and data", backup)
	if err := e.Runtime.Stop(ctx, app.ID, appDir); err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	if err := e.setAside(ctx, kept, old); err != nil {
		if withData {
			if rerr := e.putBack(back, kept, old); rerr != nil {
				return fmt.Errorf("backup: %v; and putting %s's folders back failed too (%v)", err, app.Name, rerr)
			}
		}
		if rerr := e.up(back, oldPlan, appDir); rerr != nil {
			return fmt.Errorf("backup: %v; and starting %s again failed: %v", err, app.Name, rerr)
		}
		return fmt.Errorf("backup: %w; %s runs on %s as before", err, app.Name, rec.Tag)
	}

	e.step(st, fmt.Sprintf("Starting %s %s", app.Name, tag), "")
	if err = e.ownFolders(newPlan); err == nil {
		err = e.makeMedia(st, newPlan)
	}
	if err == nil {
		err = e.adopt(newPlan)
	}
	if err == nil {
		err = e.up(ctx, newPlan, appDir)
	}
	if err == nil {
		if url := e.healthURL(next, newPlan); url != "" {
			e.step(st, "Waiting for "+app.Name+" to answer", url)
			err = e.waitHealthy(ctx, url)
		}
	}
	opts := optionsOf(newPlan, rec.Options, more)
	had, want := e.served(oldPlan, rec.Options), e.served(newPlan, opts)
	if err == nil {
		if err = e.publish(ctx, st, had, want); err != nil {
			_ = e.publish(back, st, want, had) // whatever part of it was done
		}
	}
	if err != nil {
		e.step(st, fmt.Sprintf("%s %s didn't work: going back to %s", app.Name, tag, rec.Tag), err.Error())
		// The version that didn't work may still be running and writing.
		_ = e.Runtime.Stop(back, app.ID, appDir)
		if rerr := e.putBack(back, kept, old); rerr != nil {
			// Don't start the old version on half its data: say where it is.
			return fmt.Errorf("update failed (%v), and putting %s's folders back failed too (%v)", err, app.Name, rerr)
		}
		if rerr := e.up(back, oldPlan, appDir); rerr != nil {
			return fmt.Errorf("update failed (%v), and so did going back: %v; the backup is in %s", err, rerr, backup)
		}
		// The version that didn't work.
		e.dropImages(back, images(next), append(images(current), e.previousImages(rec)...))
		return fmt.Errorf("update failed (%v); %s is back on %s", err, app.Name, rec.Tag)
	}

	e.step(st, "Recording the update", "")
	e.sawSerial(from.Source, app.ID, from.Serial)
	// Only the version before this one is kept, to go back to: the one
	// before that has no use any more.
	e.dropImages(ctx, e.previousImages(rec), append(images(current), images(next)...))
	if tag == rec.PreviousTag && tag != rec.Tag {
		st.done = fmt.Sprintf("%s is back on %s", app.Name, tag)
		if withData {
			st.done += ", with its data from then"
		}
	}
	rec.PreviousTag, rec.PreviousDigest = rec.Tag, prevDigest
	rec.PreviousSource, rec.PreviousSerial, rec.PreviousDefinition = rec.Source, rec.Serial, rec.Definition
	rec.PreviousCopy = ""
	if len(kept) > 0 {
		rec.PreviousCopy = stamp
	}
	rec.Tag, rec.Digest, rec.Updated = tag, digest, e.Now()
	rec.Source, rec.Serial, rec.Definition = from.Source, from.Serial, from.Signed
	rec.Name, rec.MainPort, rec.HTTPS = app.Name, hostPortOf(newPlan, app.MainPort()), app.MainPort().HTTPS
	rec.Options, rec.URL = opts, e.urlOf(app.ID, opts)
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
	if len(o.Places) == 0 {
		o.Places = nil
	}
	return o
}

func (e *Env) copy(ctx context.Context, src, dst string) error {
	if e.Copy != nil {
		return e.Copy(ctx, src, dst)
	}
	return CopyTree(ctx, src, dst)
}
