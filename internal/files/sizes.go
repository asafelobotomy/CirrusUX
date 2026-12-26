package files

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Size is what a folder holds, everything below it included. A file with
// several names (a hard link) counts once.
type Size struct {
	Size  int64 `json:"size"`
	Files int   `json:"files"`
	// More: there wasn't time to count all of it, so it holds at least this.
	More bool `json:"more,omitempty"`
}

// Sizes is a folder's own size, and that of each folder in it. Folders there
// was no time for are left out.
type Sizes struct {
	Path    string          `json:"path"`
	Total   Size            `json:"total"`
	Folders map[string]Size `json:"folders"`
}

const (
	// sizesFor is how long counting may take. The gateway waits 45 seconds
	// for an answer.
	sizesFor = 30 * time.Second
	// deleteSizeFor bounds the count before a folder is deleted, which a
	// person is waiting for.
	deleteSizeFor = 5 * time.Second
)

// Sizes counts what is in a folder. Hidden files count too, since they take
// up room, but nothing about them is told. The folder of deleted files
// doesn't: it is shown on its own.
func (r Rules) Sizes(p string) (Sizes, error) { return r.sizes(p, time.Now().Add(sizesFor)) }

func (r Rules) sizes(p string, until time.Time) (Sizes, error) {
	out := Sizes{Path: p, Folders: map[string]Size{}}
	s, err := r.at(p, false)
	if err != nil {
		return out, err
	}
	defer s.close()
	dir, err := s.folder()
	if err != nil {
		return out, plain(err, p)
	}
	defer dir.Close()
	found, err := readDir(dir)
	if err != nil {
		return out, plain(err, p)
	}
	all := &counter{rules: r, until: until, total: &out.Total, seen: map[inode]bool{}}
	for _, d := range found {
		if d.Name() == trashDir {
			continue
		}
		if !d.IsDir() {
			all.file(dir, d.Name())
			continue
		}
		if all.late() {
			break
		}
		var one Size
		// A file with two names, in two folders, is in both of them but
		// only once in the total.
		c := &counter{rules: r, until: until, total: &one, seen: map[inode]bool{}, also: all}
		c.folder(dir, d.Name(), filepath.Join(p, d.Name()))
		out.Total.More = out.Total.More || one.More
		out.Folders[d.Name()] = one
	}
	return out, nil
}

func readDir(dir *os.Root) ([]fs.DirEntry, error) {
	f, err := dir.Open(".")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.ReadDir(-1)
}

type inode struct{ dev, ino uint64 }

type counter struct {
	rules Rules
	until time.Time
	total *Size
	seen  map[inode]bool // nil: every name counts
	also  *counter       // counts the same files, with its own list of those seen
}

func (c *counter) late() bool {
	if time.Now().After(c.until) {
		c.total.More = true
	}
	return c.total.More
}

func (c *counter) file(dir *os.Root, name string) {
	fi, err := dir.Lstat(name)
	if err != nil || !fi.Mode().IsRegular() {
		return
	}
	for k := c; k != nil; k = k.also {
		k.add(fi)
	}
}

func (c *counter) add(fi fs.FileInfo) {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Nlink > 1 && c.seen != nil {
		at := inode{uint64(st.Dev), st.Ino}
		if c.seen[at] {
			return
		}
		c.seen[at] = true
	}
	c.total.Size += fi.Size()
	c.total.Files++
}

// folder counts everything below a folder in dir. What disappears or can't
// be read meanwhile is passed over.
func (c *counter) folder(dir *os.Root, name, p string) {
	if c.rules.system(p) || c.late() {
		return
	}
	sub, err := step(dir, name)
	if err != nil {
		return
	}
	defer sub.Close()
	found, err := readDir(sub)
	if err != nil {
		return
	}
	for i, d := range found {
		if d.IsDir() {
			c.folder(sub, d.Name(), filepath.Join(p, d.Name()))
		} else {
			c.file(sub, d.Name())
		}
		if (d.IsDir() || i%256 == 255) && c.late() {
			return
		}
	}
}

// sizeOf is what one file or folder in dir holds, for the deleted files.
func (r Rules) sizeOf(dir *os.Root, name, p string, until time.Time) Size {
	var n Size
	c := &counter{rules: r, until: until, total: &n, seen: map[inode]bool{}}
	c.folder(dir, name, p)
	return n
}
