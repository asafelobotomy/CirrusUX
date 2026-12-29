package files

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// trashDir is where a place keeps what was deleted from it: on the same
// disk, so deleting is instant, and open to root alone.
const trashDir = ".cirrusux-deleted"

// Deleted is something that can be put back.
type Deleted struct {
	ID    string `json:"id"`
	Place string `json:"place"`
	Path  string `json:"path"`
	Type  string `json:"type"`
	Size  int64  `json:"size"`
	// More: a folder too big to count in time, so it is at least Size.
	More bool `json:"more,omitempty"`
	// Counted: Size is known. Folders deleted before v0.16.0 weren't.
	Counted bool      `json:"counted,omitempty"`
	By      string    `json:"by"`
	At      time.Time `json:"at"`
}

// openTrash opens a place's deleted folder, making it if asked. One that
// isn't root's own private folder isn't used.
func openTrash(root *os.Root, create bool) (*os.Root, error) {
	if create {
		if err := root.Mkdir(trashDir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	t, err := step(root, trashDir)
	if err != nil {
		return nil, err
	}
	fi, err := t.Stat(".")
	if err == nil {
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok || int(st.Uid) != os.Geteuid() || fi.Mode().Perm()&0o077 != 0 {
			err = fmt.Errorf("%s there wasn't made by CirrusUX, so it isn't used", trashDir)
		}
	}
	if err != nil {
		t.Close()
		return nil, err
	}
	return t, nil
}

// Delete moves something to its place's deleted folder under id.
func (r Rules) Delete(p, id, by string, now time.Time) error {
	if !TrashRe.MatchString(id) {
		return errors.New("bad id")
	}
	s, err := r.thing(p)
	if err != nil {
		return err
	}
	defer s.close()
	fi, err := s.dir.Lstat(s.name)
	if err != nil {
		return plain(err, p)
	}
	root, err := os.OpenRoot(s.place.Path)
	if err != nil {
		return err
	}
	defer root.Close()
	trash, err := openTrash(root, true)
	if err != nil {
		return err
	}
	defer trash.Close()
	if err := trash.Mkdir(id, 0o700); err != nil {
		return err
	}
	box, err := step(trash, id)
	if err != nil {
		return err
	}
	defer box.Close()
	e := newNames().entry("", fi)
	n := Size{Size: e.Size}
	if fi.IsDir() {
		n = r.sizeOf(s.dir, s.name, p, time.Now().Add(deleteSizeFor))
	}
	about, _ := json.Marshal(Deleted{ID: id, Place: s.place.Path, Path: p, Type: e.Type, Size: n.Size, More: n.More, Counted: true, By: by, At: now})
	if err = box.WriteFile("about.json", about, 0o600); err == nil {
		err = rename(s.dir, s.name, box, "item")
	}
	if err != nil {
		_ = trash.RemoveAll(id)
		return plain(err, p)
	}
	return nil
}

func readAbout(trash *os.Root, id string) (Deleted, error) {
	var d Deleted
	raw, err := trash.ReadFile(id + "/about.json")
	if err == nil {
		err = json.Unmarshal(raw, &d)
	}
	if err != nil || d.ID != id {
		return d, errors.New("that isn't among the deleted files any more")
	}
	return d, nil
}

func listTrash(pl Place) []Deleted {
	root, err := os.OpenRoot(pl.Path)
	if err != nil {
		return nil
	}
	defer root.Close()
	trash, err := openTrash(root, false)
	if err != nil {
		return nil
	}
	defer trash.Close()
	f, err := trash.Open(".")
	if err != nil {
		return nil
	}
	defer f.Close()
	ids, _ := f.Readdirnames(-1)
	var out []Deleted
	for _, id := range ids {
		if TrashRe.MatchString(id) {
			if d, err := readAbout(trash, id); err == nil {
				d.Place = pl.Path
				out = append(out, d)
			}
		}
	}
	return out
}

// deleted finds one deleted thing, in whichever open place it was.
func (r Rules) deleted(id string) (trash *os.Root, d Deleted, err error) {
	if r.ReadOnly {
		return nil, d, errReadOnly
	}
	gone := errors.New("that isn't among the deleted files any more")
	if !TrashRe.MatchString(id) {
		return nil, d, gone
	}
	for _, pl := range r.Places {
		if pl.Locked != "" {
			continue
		}
		root, err := os.OpenRoot(pl.Path)
		if err != nil {
			continue
		}
		trash, err := openTrash(root, false)
		root.Close()
		if err != nil {
			continue
		}
		if d, err := readAbout(trash, id); err == nil {
			return trash, d, nil
		}
		trash.Close()
	}
	return nil, d, gone
}

// Restore puts something back where it was. as, if given, is the whole path
// to put it back under instead: another name in the same folder, for when
// its own name was taken meanwhile.
func (r Rules) Restore(id, as string) (string, error) {
	trash, d, err := r.deleted(id)
	if err != nil {
		return "", err
	}
	defer trash.Close()
	to := d.Path
	if as != "" && as != d.Path {
		if CleanPath(as) != nil || filepath.Dir(as) != filepath.Dir(d.Path) {
			return "", errors.New("a deleted file goes back to the folder it was in, under any name that is free there")
		}
		to = as
	}
	s, err := r.thing(to)
	if err != nil {
		return "", fmt.Errorf("putting it back: %w", err)
	}
	defer s.close()
	box, err := step(trash, id)
	if err != nil {
		return "", err
	}
	defer box.Close()
	if err := rename(box, "item", s.dir, s.name); err != nil {
		return "", plain(err, to)
	}
	_ = trash.RemoveAll(id)
	return to, nil
}

// Purge deletes something for good. confirm is its name, typed again.
func (r Rules) Purge(id, confirm string) (string, error) {
	trash, d, err := r.deleted(id)
	if err != nil {
		return "", err
	}
	defer trash.Close()
	if confirm != filepath.Base(d.Path) {
		return "", errors.New("type the name exactly to confirm")
	}
	return d.Path, trash.RemoveAll(id)
}
