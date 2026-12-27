package appjob

import (
	"context"
	"fmt"
	"slices"
	"time"

	"cirrusux/internal/catalogue"
)

// downloadTime is how long an app's images may take to arrive.
const downloadTime = 40 * time.Minute

// download fetches every image the app runs.
func (e *Env) download(ctx context.Context, st *Status, app catalogue.App) error {
	ctx, cancel := context.WithTimeout(ctx, downloadTime)
	defer cancel()
	refs := app.ImageRefs()
	for i, ref := range refs {
		name := app.Image + ":" + app.Tag
		if i > 0 {
			for _, s := range app.Services {
				if s.ImageRef() == ref {
					name = s.Image + ":" + s.Tag
				}
			}
		}
		step := "Downloading " + name
		if len(refs) > 1 {
			step += fmt.Sprintf(" (%d of %d)", i+1, len(refs))
		}
		e.step(st, step, "")
		if err := e.Runtime.Pull(ctx, ref, func(line string) { e.step(st, st.Step, line) }); err != nil {
			return fmt.Errorf("download: %w", err)
		}
	}
	return nil
}

// images are the images an app runs, as image@digest. One whose digest
// isn't known (an old record) is left out.
func images(app catalogue.App) []string {
	var out []string
	if app.Digest != "" {
		out = append(out, app.Image+"@"+app.Digest)
	}
	for _, s := range app.Services {
		out = append(out, s.Image+"@"+s.Digest)
	}
	return out
}

// previousImages are the images of the version an app can go back to.
func (e *Env) previousImages(rec Record) []string {
	if rec.PreviousDigest == "" {
		return nil
	}
	app, _, err := e.recorded(rec.App, rec.PreviousSource, rec.PreviousSerial, rec.PreviousDefinition)
	if err != nil {
		return nil
	}
	return images(app.WithPin(rec.PreviousTag, rec.PreviousDigest))
}

// dropImages removes images nothing here still needs. Failing to (another
// container shares one) never fails the job.
func (e *Env) dropImages(ctx context.Context, drop, keep []string) {
	for i, ref := range drop {
		if !slices.Contains(keep, ref) && !slices.Contains(drop[:i], ref) {
			_ = e.Runtime.RemoveImage(context.WithoutCancel(ctx), ref)
		}
	}
}
