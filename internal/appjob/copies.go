package appjob

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/fsutil"
)

// The copy of an app's settings and data that every update makes, and going
// back to the version before with that copy instead of today's data: for an
// app whose new version changed its data so the old one can't read it.

var errNoCopy = errors.New("the copy of its data from before the update is gone")

// oldCopy finds what the copy named stamp holds of the plan's folders:
// each as the folder it belongs in (src) and the copy of it (dst).
func (e *Env) oldCopy(p catalogue.Plan, o catalogue.Options, stamp string) ([]keep, error) {
	if stamp == "" || stamp != filepath.Base(stamp) || strings.HasPrefix(stamp, ".") {
		return nil, errNoCopy
	}
	archives := []string{e.ArchiveDir}
	for _, place := range e.Host.Places {
		archives = append(archives, PlaceArchive(place))
	}
	var out []keep
	for _, v := range p.App.AllVolumes() {
		if v.Kind != catalogue.KindConfig && v.Kind != catalogue.KindData {
			continue
		}
		for _, a := range archives {
			from := filepath.Join(a, stamp, v.Name)
			if fi, err := os.Lstat(from); err == nil && fi.IsDir() {
				out = append(out, keep{v.Name, o.OwnFolder(e.Host, p.App.ID, v), from})
				break
			}
		}
	}
	if len(out) == 0 {
		return nil, errNoCopy
	}
	return out, nil
}

// roomForOld checks the disks the old copy is copied to. What the app has
// now is only moved, which takes no room.
func (e *Env) roomForOld(old []keep) error {
	to := map[string][]string{}
	for _, k := range old {
		dir := filepath.Dir(k.src)
		to[dir] = append(to[dir], k.dst)
	}
	for dir, from := range to {
		if err := e.roomFor(from, dir); err != nil {
			return err
		}
	}
	return nil
}

// both is every folder in a or b, once.
func both(a, b []keep) []keep {
	seen := map[string]bool{}
	var out []keep
	for _, k := range append(append([]keep{}, a...), b...) {
		if !seen[k.src] {
			seen[k.src] = true
			out = append(out, k)
		}
	}
	return out
}

// setAside puts the app's folders in the archive while it is stopped: as
// copies, or (with old) by moving them there and copying old in their place.
func (e *Env) setAside(ctx context.Context, kept, old []keep) error {
	for _, k := range kept {
		err := os.MkdirAll(filepath.Dir(k.dst), 0o750)
		if err == nil && old == nil {
			err = e.copy(ctx, k.src, k.dst)
		} else if err == nil {
			err = os.Rename(k.src, k.dst)
		}
		if err != nil {
			return err
		}
	}
	for _, k := range old {
		err := os.MkdirAll(filepath.Dir(k.src), 0o755)
		if err == nil {
			err = e.copy(ctx, k.dst, k.src)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// putBack is setAside undone, as far as it got. What it can't put back it
// names; that is whole in the archive.
func (e *Env) putBack(ctx context.Context, kept, old []keep) error {
	var failed []string
	had := map[string]bool{}
	for _, k := range kept {
		had[k.src] = true
		if _, err := os.Lstat(k.dst); err != nil && old != nil {
			continue // it never left
		}
		err := os.RemoveAll(k.src)
		if err == nil && old == nil {
			err = e.copy(ctx, k.dst, k.src)
		} else if err == nil {
			err = os.Rename(k.dst, k.src)
		}
		if err != nil {
			failed = append(failed, k.name+": "+err.Error()+", whole in "+k.dst)
		}
	}
	for _, k := range old {
		if !had[k.src] { // the app had no such folder
			if err := os.RemoveAll(k.src); err != nil {
				failed = append(failed, k.name+": "+err.Error())
			}
		}
	}
	if len(failed) > 0 {
		return errors.New(strings.Join(failed, "; "))
	}
	return nil
}

// ForgetCopy takes a copy that was deleted from the archive out of the
// records, so nobody is offered to go back to it.
func (e *Env) ForgetCopy(stamp string) error {
	for _, r := range Records(e.RecordsDir) {
		if r.PreviousCopy != stamp {
			continue
		}
		if err := e.forgetCopy(r.App, stamp); err != nil {
			return fmt.Errorf("%s: %w", r.App, err)
		}
	}
	return nil
}

func (e *Env) forgetCopy(app, stamp string) error {
	unlock, err := e.lockApp(app)
	if err != nil {
		return err
	}
	defer unlock()
	rec, err := e.record(app)
	if err != nil || rec.PreviousCopy != stamp {
		return err
	}
	rec.PreviousCopy = ""
	return fsutil.WriteJSON(filepath.Join(e.RecordsDir, app+".json"), rec, 0o644)
}
