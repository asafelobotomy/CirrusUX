package people

import (
	"path/filepath"
	"slices"
	"strings"
)

// Access is what one request's person may do. The zero value may do nothing.
type Access struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Role    string   `json:"role"`
	Perms   Perms    `json:"perms"`
	Folders []Folder `json:"folders,omitempty"`
}

// Everything is an owner's access, under a name of its own: the shared
// local password, and the gateway's development mode.
func Everything(id, name string) Access {
	return Access{ID: id, Name: name, Role: Owner, Perms: Starts[Owner]}
}

func (a Access) Owner() bool { return a.Role == Owner }

// Level is what the person has in an area.
func (a Access) Level(area string) string {
	if a.Role == Owner {
		l := Levels[area]
		return l[len(l)-1]
	}
	if l := a.Perms[area]; l != "" {
		return l
	}
	return None
}

// At reports whether the person has at least a level in an area. An
// unknown area or level is never reached.
func (a Access) At(area, level string) bool {
	want := slices.Index(Levels[area], level)
	return want > 0 && slices.Index(Levels[area], a.Level(area)) >= want
}

// in reports whether a path is a folder or inside it. One that isn't
// written plainly ("..", "//") is nowhere.
func in(p, dir string) bool {
	return filepath.Clean(p) == p && (p == dir || strings.HasPrefix(p, dir+"/"))
}

// MayRead reports whether the person may open what is at a path. The
// helper never follows a link, so a path is where it says it is.
func (a Access) MayRead(p string) bool {
	switch a.Level(Files) {
	case All:
		return true
	case Own:
		return slices.ContainsFunc(a.Folders, func(f Folder) bool { return in(p, f.Path) })
	}
	return false
}

// MayList reports whether the person may see what is in a folder.
func (a Access) MayList(p string) bool { return a.Level(Files) == Look || a.MayRead(p) }

// MayChange reports whether the person may change what is at a path. A
// chosen folder itself stays where it is.
func (a Access) MayChange(p string) bool {
	switch a.Level(Files) {
	case All:
		return true
	case Own:
		return slices.ContainsFunc(a.Folders, func(f Folder) bool { return f.Change && p != f.Path && in(p, f.Path) }) &&
			!slices.ContainsFunc(a.Folders, func(f Folder) bool { return in(f.Path, p) || !f.Change && in(p, f.Path) })
	}
	return false
}

// SeesAllFiles is for what is about the drives as a whole: their sizes,
// the backups and the archive.
func (a Access) SeesAllFiles() bool { l := a.Level(Files); return l == Look || l == All }
