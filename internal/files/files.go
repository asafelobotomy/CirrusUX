// Package files is the file manager's work on the server, run as root by
// the helper. It reaches only the folders root's own config names (places),
// and what it may do there is decided here, whatever the panel sent:
//
//   - Every path is walked one folder at a time inside an os.Root, and a
//     link is never followed, so nothing planted in a folder can lead
//     outside it or into a locked part of it.
//   - The apps, backups and archive folders can be looked at and nothing
//     more. System folders and hidden files aren't opened at all.
//   - Nothing is overwritten: a name that is taken is an error.
//   - Deleting moves to a folder only root can read, on the same disk, and
//     can be undone. Emptying that takes the name typed again.
package files

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Place is a folder the file manager opens onto.
type Place struct {
	Path  string
	Label string
	// Locked says why nothing in it can be changed or downloaded; "" is
	// a place people keep files.
	Locked string
}

// Rules is what the helper's config allows.
type Rules struct {
	Places []Place
	// ReadOnly: look and download, change nothing (FILES=read).
	ReadOnly bool
}

// Why something is locked, as the panel shows it.
const (
	WhyApps    = "Apps keep their settings and data here. Change them from the app itself."
	WhyBackups = "Backups are made and removed by the server."
	WhyArchive = "The Archive is looked after on the Storage page."
	whySystem  = "Part of the system."
	whyHidden  = "Hidden files hold settings and keys, so they are left alone."
	whyName    = "Its name has characters the panel can't send. Rename it on the server."
)

// systemDirs are never opened, unless a place was set up inside one.
var systemDirs = []string{"/bin", "/boot", "/dev", "/etc", "/lib", "/lib32", "/lib64", "/libx32", "/proc", "/root", "/run",
	"/sbin", "/snap", "/sys", "/usr", "/var"}

// ownDirs hold CirrusUX's own state, wherever the places are.
var ownDirs = []string{"/etc/cirrusux", "/var/lib/cirrusux", "/var/lib/cirrusux-gateway", "/run/cirrusux-agent"}

// ErrLocked is a refusal by the rules above, not by the disk.
type ErrLocked struct{ Path, Why string }

func (e *ErrLocked) Error() string { return e.Path + " is locked. " + e.Why }

// inside reports whether p is dir or below it.
func inside(p, dir string) bool {
	return p == dir || dir == "/" || strings.HasPrefix(p, dir+"/")
}

// CleanPath checks a path as the panel gave it.
func CleanPath(p string) error {
	if !filepath.IsAbs(p) || filepath.Clean(p) != p || len(p) > 1024 || !utf8.ValidString(p) {
		return fmt.Errorf("%q isn't a full path", p)
	}
	for _, part := range strings.Split(p[1:], "/") {
		if part == "" && p != "/" {
			return fmt.Errorf("%q isn't a full path", p)
		}
		if part != "" {
			if err := ValidName(part); err != nil {
				return err
			}
		}
	}
	return nil
}

// ValidName checks one file's or folder's name.
func ValidName(n string) error {
	switch {
	case n == "" || n == "." || n == "..":
		return errors.New("give it a name")
	case len(n) > 255:
		return errors.New("that name is too long")
	case strings.ContainsRune(n, '/') || strings.ContainsFunc(n, unicode.IsControl) || !utf8.ValidString(n):
		return fmt.Errorf("%q can't be used as a name", n)
	}
	return nil
}

// place finds the place a path is in: the deepest one, so a locked place
// inside an open one stays locked.
func (r Rules) place(p string) (Place, bool) {
	var best Place
	for _, pl := range r.Places {
		if inside(p, pl.Path) && len(pl.Path) > len(best.Path) {
			best = pl
		}
	}
	return best, best.Path != ""
}

// isSystem reports whether a path is in a folder that is never opened.
func isSystem(p string, pl Place) bool {
	return slices.ContainsFunc(ownDirs, func(d string) bool { return inside(p, d) }) ||
		slices.ContainsFunc(systemDirs, func(d string) bool { return inside(p, d) && (!inside(pl.Path, d) || pl.Path == d) })
}

func (r Rules) system(p string) bool {
	pl, ok := r.place(p)
	return !ok || isSystem(p, pl)
}

// closed says why a path can't even be opened, or "".
func (r Rules) closed(p string, pl Place) string {
	if isSystem(p, pl) {
		return whySystem
	}
	rel, _ := filepath.Rel(pl.Path, p)
	for _, part := range strings.Split(rel, "/") {
		if part != "." && strings.HasPrefix(part, ".") {
			return whyHidden
		}
		if part == "lost+found" {
			return whySystem
		}
	}
	return ""
}

// locked says why a path can't be changed or downloaded, or "".
func (r Rules) locked(p string, pl Place) string {
	if why := r.closed(p, pl); why != "" {
		return why
	}
	return pl.Locked
}

// fixed says why a thing itself can't be moved, renamed or deleted: a
// place, or a folder with a place or a system folder in it.
func (r Rules) fixed(p string) string {
	for _, pl := range r.Places {
		if inside(pl.Path, p) {
			return "It is one of the folders this server is set up with, or holds one."
		}
	}
	for _, d := range slices.Concat(systemDirs, ownDirs) {
		if inside(d, p) {
			return whySystem
		}
	}
	return ""
}

// spot is a checked path: the open folder it is in, and its name there.
type spot struct {
	path  string
	place Place
	dir   *os.Root
	name  string // "" for a place itself
}

func (s spot) close() { s.dir.Close() }

var errNoPlace = errors.New("that folder isn't one this server shares with the panel (STORAGE_ROOTS and MEDIA_ROOTS in its helper.env)")

// at walks to a path's folder. change also asks that the path may be
// changed or read out, not only looked at.
func (r Rules) at(p string, change bool) (spot, error) {
	if err := CleanPath(p); err != nil {
		return spot{}, err
	}
	pl, ok := r.place(p)
	if !ok {
		return spot{}, errNoPlace
	}
	why := r.closed(p, pl)
	if change {
		why = r.locked(p, pl)
	}
	if why != "" {
		return spot{}, &ErrLocked{p, why}
	}
	dir, err := os.OpenRoot(pl.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return spot{}, notYet(pl)
	}
	if err != nil {
		return spot{}, plain(err, pl.Path)
	}
	if p == pl.Path {
		return spot{path: p, place: pl, dir: dir}, nil
	}
	rel, _ := filepath.Rel(pl.Path, p)
	parts := strings.Split(rel, "/")
	for _, part := range parts[:len(parts)-1] {
		next, err := step(dir, part)
		dir.Close()
		if err != nil {
			return spot{}, plain(err, p)
		}
		dir = next
	}
	return spot{path: p, place: pl, dir: dir, name: parts[len(parts)-1]}, nil
}

// notYet says that a place has no folder so far. The backups folder is made
// by the first backup.
func notYet(pl Place) error {
	if pl.Locked == WhyBackups {
		return fmt.Errorf("%s isn't there yet. The first backup makes it", pl.Path)
	}
	return fmt.Errorf("%s isn't there yet", pl.Path)
}

var errLink = errors.New("a link is in the way, and links aren't followed")

// step opens a folder in dir. It must be a folder itself, not a link to
// one, and still be the one looked at once it is open.
func step(dir *os.Root, name string) (*os.Root, error) {
	fi, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		return nil, errLink
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("%q isn't a folder", name)
	}
	next, err := dir.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	if now, err := next.Stat("."); err != nil || !os.SameFile(fi, now) {
		next.Close()
		return nil, errLink
	}
	return next, nil
}

// folder opens the folder a spot names.
func (s spot) folder() (*os.Root, error) {
	if s.name == "" {
		return s.dir.OpenRoot(".")
	}
	return step(s.dir, s.name)
}

// plain words an error for a person: no system call names.
func plain(err error, p string) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s isn't there", p)
	case errors.Is(err, fs.ErrExist):
		return fmt.Errorf("there is already something called %s. Nothing was changed", p)
	case errors.Is(err, errOtherDisk):
		return fmt.Errorf("that folder is on another disk. Moving between disks isn't possible from the panel yet")
	}
	return err
}

// ModeRe is a file's permissions as the panel gives them: owner, group and
// everyone, and none of the special bits.
var ModeRe = regexp.MustCompile(`^[0-7]{3}$`)

// TrashRe names one deleted thing.
var TrashRe = regexp.MustCompile(`^\d{8}-\d{6}-[0-9a-f]{8}$`)
