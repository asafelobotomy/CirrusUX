package files

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

var errReadOnly = errors.New("the file manager can only look on this server (FILES=read in its helper.env)")

// change walks to a path that is about to be changed.
func (r Rules) change(p string) (spot, error) {
	if r.ReadOnly {
		return spot{}, errReadOnly
	}
	return r.at(p, true)
}

// thing walks to something that is about to be moved or deleted.
func (r Rules) thing(p string) (spot, error) {
	if why := r.fixed(p); why != "" {
		return spot{}, &ErrLocked{p, why}
	}
	s, err := r.change(p)
	if err == nil && s.name == "" {
		s.close()
		return s, &ErrLocked{p, whySystem}
	}
	return s, err
}

// like gives a new file or folder the owner of the folder it is in, so the
// people who can use the folder can use what was added.
func like(dir *os.Root, f *os.File, mask fs.FileMode) error {
	fi, err := dir.Stat(".")
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	if err := f.Chown(int(st.Uid), int(st.Gid)); err != nil && os.Geteuid() == 0 {
		return err
	}
	mode := fi.Mode().Perm() & mask
	if mask&0o111 != 0 {
		mode |= fi.Mode() & fs.ModeSetgid
	}
	return f.Chmod(mode)
}

// MakeFolder makes a folder.
func (r Rules) MakeFolder(p string) error {
	s, err := r.thing(p)
	if err != nil {
		return err
	}
	defer s.close()
	if err := s.dir.Mkdir(s.name, 0o700); err != nil {
		return plain(err, s.name)
	}
	made, err := step(s.dir, s.name)
	if err != nil {
		return err
	}
	defer made.Close()
	f, err := made.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	return like(s.dir, f, 0o777)
}

// Move moves or renames. to is the whole new path.
func (r Rules) Move(from, to string) error {
	a, err := r.thing(from)
	if err != nil {
		return err
	}
	defer a.close()
	b, err := r.thing(to)
	if err != nil {
		return err
	}
	defer b.close()
	fi, err := a.dir.Lstat(a.name)
	if err != nil {
		return plain(err, from)
	}
	if !fi.IsDir() && !fi.Mode().IsRegular() {
		return fmt.Errorf("%s isn't a file or a folder", a.name)
	}
	if err := rename(a.dir, a.name, b.dir, b.name); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return plain(err, to)
		}
		return plain(err, from)
	}
	return nil
}

// Permit sets a file's or folder's permissions. was is what the person saw,
// so a change made meanwhile isn't undone by accident.
func (r Rules) Permit(p, was, mode string) error {
	if !ModeRe.MatchString(mode) || !ModeRe.MatchString(was) {
		return errors.New("permissions are three digits, such as 755")
	}
	s, err := r.change(p)
	if err != nil {
		return err
	}
	defer s.close()
	name := s.name
	if name == "" {
		name = "."
	}
	f, fi, err := open(s.dir, name)
	if err != nil {
		return plain(err, p)
	}
	defer f.Close()
	if now := fmt.Sprintf("%03o", fi.Mode().Perm()); now != was {
		return fmt.Errorf("its permissions changed to %s since you looked. Nothing was changed", now)
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && !fi.IsDir() && st.Nlink > 1 && st.Uid == 0 {
		return errors.New("that file is also kept under another name and belongs to the system, so it is left alone")
	}
	n, _ := strconv.ParseUint(mode, 8, 32)
	m := fs.FileMode(n)
	if fi.IsDir() {
		m |= fi.Mode() & (fs.ModeSetgid | fs.ModeSticky)
	}
	return f.Chmod(m)
}

// open opens a file or folder by name: never a link, a device or a pipe.
func open(dir *os.Root, name string) (*os.File, fs.FileInfo, error) {
	was, err := dir.Lstat(name)
	if err != nil {
		return nil, nil, err
	}
	if !was.IsDir() && !was.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%s isn't a file or a folder", name)
	}
	f, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	fi, err := f.Stat()
	if err != nil || !os.SameFile(was, fi) {
		f.Close()
		return nil, nil, errLink
	}
	return f, fi, nil
}

// Open opens a file to download.
func (r Rules) Open(p string) (*os.File, int64, error) {
	s, err := r.at(p, true)
	if err != nil {
		return nil, 0, err
	}
	defer s.close()
	if s.name == "" {
		return nil, 0, errors.New("pick a file")
	}
	f, fi, err := open(s.dir, s.name)
	if err != nil {
		return nil, 0, plain(err, p)
	}
	if !fi.Mode().IsRegular() {
		f.Close()
		return nil, 0, errors.New("only files can be downloaded, one at a time")
	}
	return f, fi.Size(), nil
}

// spareBytes is what an upload always leaves free on the disk.
const spareBytes = 256 << 20

// Save keeps an upload of exactly size bytes under a new name. Until all of
// it is there it has a hidden name, and a failed one leaves nothing.
func (r Rules) Save(p, job string, size int64, from io.Reader) (err error) {
	s, err := r.thing(p)
	if err != nil {
		return err
	}
	defer s.close()
	if _, err := s.dir.Lstat(s.name); err == nil {
		return plain(fs.ErrExist, s.name)
	}
	d, err := s.dir.Open(".")
	if err != nil {
		return err
	}
	defer d.Close()
	var st syscall.Statfs_t
	if err := syscall.Fstatfs(int(d.Fd()), &st); err == nil && uint64(size)+spareBytes > st.Bavail*uint64(st.Bsize) {
		return errors.New("there isn't enough room on that disk")
	}
	tmp := ".cirrusux-upload-" + job
	f, err := s.dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		f.Close()
		if err != nil {
			_ = s.dir.Remove(tmp)
		}
	}()
	n, err := io.Copy(f, io.LimitReader(from, size+1))
	if err != nil {
		return err
	}
	if n != size {
		return fmt.Errorf("the upload stopped before all of it arrived (%d of %d bytes)", n, size)
	}
	if err := like(s.dir, f, 0o666); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	return plain(rename(s.dir, tmp, s.dir, s.name), s.name)
}

// ---- deleting ----

// trashDir is where a place keeps what was deleted from it: on the same
// disk, so deleting is instant, and open to root alone.
const trashDir = ".cirrusux-deleted"

// Deleted is something that can be put back.
type Deleted struct {
	ID    string    `json:"id"`
	Place string    `json:"place"`
	Path  string    `json:"path"`
	Type  string    `json:"type"`
	Size  int64     `json:"size"`
	By    string    `json:"by"`
	At    time.Time `json:"at"`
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
	about, _ := json.Marshal(Deleted{ID: id, Place: s.place.Path, Path: p, Type: e.Type, Size: e.Size, By: by, At: now})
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

// Restore puts something back where it was.
func (r Rules) Restore(id string) (string, error) {
	trash, d, err := r.deleted(id)
	if err != nil {
		return "", err
	}
	defer trash.Close()
	s, err := r.thing(d.Path)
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
		return "", plain(err, d.Path)
	}
	_ = trash.RemoveAll(id)
	return d.Path, nil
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
