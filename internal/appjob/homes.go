package appjob

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"cirrusux/internal/catalogue"
)

// An app's own files are in its folder in AppsDir and, when the owner put
// its data or cache on another disk, in a folder of the same name there.
// What is set aside from a folder stays on the disk it is on: a rename, or
// a copy that needs room only where the data already is.

// archiveName is the archive in a place: hidden, so no app's folder (an id
// never starts with a dot) can be in its way.
const archiveName = ".archive"

// PlaceArchive is where a place keeps what is set aside.
func PlaceArchive(place string) string { return filepath.Join(place, archiveName) }

// home is one folder an app has, and where its things are set aside.
type home struct{ dir, archive string }

// homes are the folders an app with these choices has, the one in AppsDir
// first.
func (e *Env) homes(id string, o catalogue.Options) []home {
	out := []home{{filepath.Join(e.Host.AppsDir, id), e.ArchiveDir}}
	seen := map[string]bool{e.Host.AppsDir: true, "": true}
	for _, name := range slices.Sorted(maps.Keys(o.Places)) {
		if p := o.Places[name]; !seen[p] {
			seen[p] = true
			out = append(out, home{filepath.Join(p, id), PlaceArchive(p)})
		}
	}
	return out
}

// placesReady checks every other place these choices use: there, on its
// disk, and root's alone.
func (e *Env) placesReady(o catalogue.Options) error {
	for _, h := range e.homes("x", o)[1:] {
		place := filepath.Dir(h.dir)
		if err := e.mounted(place); err != nil {
			return err
		}
		fi, err := os.Stat(place)
		if err != nil || !fi.IsDir() {
			return fmt.Errorf("the folder %s for apps' files doesn't exist on the server: run sudo cirrusux-setup apply apps", place)
		}
		if e.RootOnly != nil {
			if err := e.RootOnly(place); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Env) mounted(path string) error {
	if e.Mounted == nil {
		return nil
	}
	return e.Mounted(path)
}

// owns reports whether a folder is one of the app's own, not the owner's.
func (e *Env) owns(id, folder string) bool {
	for _, p := range append([]string{e.Host.AppsDir}, e.Host.Places...) {
		if strings.HasPrefix(folder, filepath.Join(p, id)+"/") {
			return true
		}
	}
	return false
}

// keep is one volume to copy aside before an update.
type keep struct{ name, src, dst string }

// keeps are the settings and data that exist, with the folder named stamp
// in their disk's archive to copy each to.
func (e *Env) keeps(app catalogue.App, o catalogue.Options, stamp string) []keep {
	var out []keep
	for _, v := range app.AllVolumes() {
		if v.Kind != catalogue.KindConfig && v.Kind != catalogue.KindData {
			continue
		}
		src := o.OwnFolder(e.Host, app.ID, v)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		archive := e.ArchiveDir
		if place := filepath.Dir(filepath.Dir(src)); place != e.Host.AppsDir {
			archive = PlaceArchive(place)
		}
		out = append(out, keep{v.Name, src, filepath.Join(archive, stamp, v.Name)})
	}
	return out
}

// roomForAll is roomFor for every disk something is copied on.
func (e *Env) roomForAll(list []keep) error {
	dirs := map[string][]string{}
	for _, k := range list {
		archive := filepath.Dir(filepath.Dir(k.dst))
		dirs[archive] = append(dirs[archive], k.src)
	}
	for _, archive := range slices.Sorted(maps.Keys(dirs)) {
		if err := e.roomFor(dirs[archive], archive); err != nil {
			return err
		}
	}
	return nil
}

// strangers reports whether the app runs as the apps' user but has files of
// somebody else's, from when it ran as root.
func (e *Env) strangers(p catalogue.Plan) bool {
	if p.User == "" || e.Chown == nil {
		return false
	}
	found := errors.New("found")
	for _, m := range p.Mounts {
		if e.owns(p.Name, m.Host) && filepath.WalkDir(m.Host, func(_ string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if fi, err := d.Info(); err == nil {
				if st, ok := fi.Sys().(*syscall.Stat_t); ok && int(st.Uid) != e.Host.UID {
					return found
				}
			}
			return nil
		}) == found {
			return true
		}
	}
	return false
}

// adopt gives the main container's own folders to the apps' user, for an
// app that ran as root before and runs as that user now: it couldn't open
// its own files otherwise. The app is stopped, and links aren't followed.
func (e *Env) adopt(p catalogue.Plan) error {
	if !e.strangers(p) {
		return nil
	}
	for _, m := range p.Mounts {
		if !e.owns(p.Name, m.Host) {
			continue
		}
		err := filepath.WalkDir(m.Host, func(path string, _ fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			return e.Chown(path, e.Host.UID, e.Host.GID)
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("giving %s to the apps' user: %w", m.Host, err)
		}
	}
	return nil
}
