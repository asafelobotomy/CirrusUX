package appjob

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/tailnet"
)

func (e *Env) remove(ctx context.Context, st *Status, app catalogue.App) error {
	appDir := filepath.Join(e.Host.AppsDir, app.ID)
	rec, _ := e.record(app.ID)
	// A disk that isn't mounted would leave its half behind, unseen.
	if err := e.placesReady(rec.Options); err != nil {
		return err
	}
	// Its address goes first: another app may get its port later.
	stillServed := ""
	if had := rec.Options.Tailnet; had != 0 {
		p, err := e.plan(e.running(rec, app), rec.Options, false)
		if err == nil {
			err = e.publish(ctx, st, e.served(p, rec.Options), tailnet.Served{})
		}
		if err != nil {
			stillServed = fmt.Sprintf(". Its HTTPS address couldn't be taken down (%v): run sudo tailscale serve --https=%d off", err, had)
		}
	}
	e.step(st, "Stopping "+app.Name, "")
	if err := e.Runtime.Down(ctx, app.ID, appDir); err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	// Its images go: they hold no data of the owner's, and a reinstall
	// downloads them again. Its folder is what's kept.
	e.step(st, "Removing its images", "")
	e.dropImages(ctx, append(images(e.running(rec, app)), e.previousImages(rec)...), nil)
	e.step(st, "Archiving its folder", "")
	stamp := app.ID + "-" + e.Now().Format("20060102-150405")
	dest := filepath.Join(e.ArchiveDir, stamp)
	also := ""
	for _, h := range e.homes(app.ID, rec.Options)[1:] {
		if _, err := os.Stat(h.dir); err != nil {
			continue
		}
		err := os.MkdirAll(h.archive, 0o750)
		if err == nil {
			err = os.Rename(h.dir, filepath.Join(h.archive, stamp))
		}
		if err != nil {
			return fmt.Errorf("archive: %w", err)
		}
		also += ", and " + filepath.Join(h.archive, stamp)
	}
	if err := os.MkdirAll(e.ArchiveDir, 0o750); err != nil {
		return err
	}
	if _, err := os.Stat(appDir); err == nil {
		if err := os.Rename(appDir, dest); err != nil {
			return fmt.Errorf("archive: %w", err)
		}
	} else if err := os.MkdirAll(dest, 0o750); err != nil {
		return err
	}
	recFile := filepath.Join(e.RecordsDir, app.ID+".json")
	if b, err := os.ReadFile(recFile); err == nil {
		_ = os.WriteFile(filepath.Join(dest, "cirrusux-record.json"), b, 0o644)
	}
	st.Detail = "archived to " + dest + also + stillServed
	if err := os.Remove(recFile); err != nil {
		return err
	}
	// Its password for signing in isn't kept: another install makes its own.
	return e.forgetLogin(app)
}
