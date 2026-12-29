package files

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"syscall"
	"time"
)

// Progress is how far a copy or a move is.
type Progress struct {
	Done int64 `json:"done"`
	Size int64 `json:"size"` // of all of it; 0 until it is counted
	// Ended: all of it is there. The rest is only set then.
	Ended bool `json:"ended,omitempty"`
	// Renamed: it moved within one disk, so it can be moved back at once.
	Renamed bool `json:"renamed,omitempty"`
	// Skipped is what isn't a file, a folder or a link, and wasn't copied.
	Skipped int `json:"skipped,omitempty"`
	// Left is what a move to another disk didn't take away, because it
	// changed or was added while the rest was copied.
	Left int `json:"left,omitempty"`
}

const (
	copyCountFor = time.Minute
	copyStep     = 8 << 20
)

type stamp struct {
	size int64
	at   time.Time
}

type copier struct {
	Progress
	tell   func(Progress) error
	copied map[inode]stamp // what a move may take away
}

// Copy copies a file or a folder, or moves it, to a whole new path on any
// disk. What is copied keeps its owner, permissions and date, so nobody can
// read a copy who couldn't read the original. Until all of it is there it
// has a hidden name; one that fails or is stopped (tell returns an error)
// leaves nothing. A move to another disk deletes the original only then,
// and only what hasn't changed since it was read.
func (r Rules) Copy(from, to, job string, move bool, tell func(Progress) error) error {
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
	if inside(to, from) {
		return errors.New("something can't be put inside itself")
	}
	fi, err := a.dir.Lstat(a.name)
	if err != nil {
		return plain(err, from)
	}
	if !fi.IsDir() && !fi.Mode().IsRegular() {
		return fmt.Errorf("%q isn't a file or a folder", a.name)
	}
	if _, err := b.dir.Lstat(b.name); err == nil {
		return plain(fs.ErrExist, b.name)
	}
	c := &copier{tell: tell, copied: map[inode]stamp{}}
	if move {
		err := rename(a.dir, a.name, b.dir, b.name)
		if err == nil {
			return tell(Progress{Ended: true, Renamed: true})
		}
		if !errors.Is(err, errOtherDisk) {
			return plain(err, to)
		}
	}
	if err := tell(c.Progress); err != nil {
		return err
	}
	n := Size{Size: fi.Size()}
	if fi.IsDir() {
		// Every name counts: a copy doesn't keep hard links.
		n = Size{}
		(&counter{rules: r, until: time.Now().Add(copyCountFor), total: &n}).folder(a.dir, a.name, from)
	}
	if err := room(b.dir, n.Size); err != nil {
		return err
	}
	c.Size = n.Size
	tmp := ".cirrusux-upload-" + job
	if err = c.put(a.dir, a.name, b.dir, tmp); err == nil {
		err = c.tell(c.Progress) // the last chance to stop
	}
	if err == nil {
		err = plain(rename(b.dir, tmp, b.dir, b.name), b.name)
	}
	if err != nil {
		_ = b.dir.RemoveAll(tmp)
		return err
	}
	if move {
		syscall.Sync() // on the new disk before it leaves the old one
		c.takeAway(a.dir, a.name)
	}
	c.Ended = true
	// It is done, so nobody listening any more is no failure.
	_ = c.tell(c.Progress)
	return nil
}

// room asks that size bytes fit on a folder's disk, with some to spare.
func room(dir *os.Root, size int64) error {
	d, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer d.Close()
	var st syscall.Statfs_t
	if err := syscall.Fstatfs(int(d.Fd()), &st); err == nil && uint64(size)+spareBytes > st.Bavail*uint64(st.Bsize) {
		return errors.New("there isn't enough room on that disk")
	}
	return nil
}

func (c *copier) put(from *os.Root, name string, to *os.Root, as string) error {
	fi, err := from.Lstat(name)
	if err != nil {
		return plain(err, name)
	}
	switch m := fi.Mode(); {
	case m.IsDir():
		return c.putFolder(from, name, to, as)
	case m.IsRegular():
		return c.putFile(from, name, to, as)
	case m&fs.ModeSymlink != 0:
		// The link itself, wherever it leads: it is never followed.
		where, err := from.Readlink(name)
		if err == nil {
			err = to.Symlink(where, as)
		}
		if err == nil {
			err = linkOwner(to, as, fi)
		}
		if err == nil {
			c.keep(fi)
		}
		return err
	}
	c.Skipped++
	return nil
}

func (c *copier) keep(fi fs.FileInfo) {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		c.copied[inode{uint64(st.Dev), st.Ino}] = stamp{fi.Size(), fi.ModTime()}
	}
}

func (c *copier) putFolder(from *os.Root, name string, to *os.Root, as string) error {
	src, err := step(from, name)
	if err != nil {
		return err
	}
	defer src.Close()
	if err := to.Mkdir(as, 0o700); err != nil {
		return err
	}
	dst, err := step(to, as)
	if err != nil {
		return err
	}
	defer dst.Close()
	found, err := readDir(src)
	if err != nil {
		return err
	}
	for _, d := range found {
		if err := c.put(src, d.Name(), dst, d.Name()); err != nil {
			return err
		}
	}
	fi, err := src.Stat(".")
	if err != nil {
		return err
	}
	f, err := dst.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	if err := sameAs(f, fi, fi.Mode()&fs.ModeSetgid); err != nil {
		return err
	}
	return to.Chtimes(as, time.Time{}, fi.ModTime())
}

func (c *copier) putFile(from *os.Root, name string, to *os.Root, as string) error {
	src, fi, err := open(from, name)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := to.OpenFile(as, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer dst.Close()
	for {
		n, err := io.CopyN(dst, src, copyStep)
		c.Done += n
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if err := c.tell(c.Progress); err != nil {
			return err
		}
	}
	if err := sameAs(dst, fi, 0); err != nil {
		return err
	}
	if err := dst.Close(); err != nil { // some disks only say here that it failed
		return err
	}
	c.keep(fi)
	if err := c.tell(c.Progress); err != nil {
		return err
	}
	return to.Chtimes(as, time.Time{}, fi.ModTime())
}

// linkOwner gives a copied link the original's owner: without it the copy
// is root's among files that are somebody else's.
func linkOwner(dir *os.Root, name string, fi fs.FileInfo) error {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	// Some disks (exFAT) keep no owners, and refuse.
	if err := dir.Lchown(name, int(st.Uid), int(st.Gid)); err != nil && !errors.Is(err, fs.ErrPermission) && !errors.Is(err, errors.ErrUnsupported) && !errors.Is(err, syscall.EINVAL) {
		return err
	}
	return nil
}

// sameAs gives a copy the original's owner and permissions. The special
// bits aren't kept, but for a folder that shares its group.
func sameAs(f *os.File, fi fs.FileInfo, special fs.FileMode) error {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		// Some disks (exFAT) keep no owners, and refuse.
		if err := f.Chown(int(st.Uid), int(st.Gid)); err != nil && !errors.Is(err, fs.ErrPermission) && !errors.Is(err, errors.ErrUnsupported) && !errors.Is(err, syscall.EINVAL) {
			return err
		}
	}
	if err := chmod(f, fi.Mode().Perm()|special); err != nil && !errors.Is(err, fs.ErrPermission) {
		return err
	}
	return nil
}

// chmod sets permissions, without the shared group bit where that isn't
// allowed: the agent's unit has RestrictSUIDSGID=yes.
func chmod(f *os.File, m fs.FileMode) error {
	err := f.Chmod(m)
	if errors.Is(err, fs.ErrPermission) && m&fs.ModeSetgid != 0 {
		return f.Chmod(m.Perm())
	}
	return err
}

// takeAway deletes what was copied, and nothing else.
func (c *copier) takeAway(dir *os.Root, name string) {
	fi, err := dir.Lstat(name)
	if err != nil {
		return
	}
	if fi.IsDir() {
		if sub, err := step(dir, name); err == nil {
			found, _ := readDir(sub)
			for _, d := range found {
				c.takeAway(sub, d.Name())
			}
			sub.Close()
		}
		before := c.Left
		if dir.Remove(name) != nil && before == 0 { // not empty: counted by what is in it
			c.Left++
		}
		return
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if ok {
		was, copied := c.copied[inode{uint64(st.Dev), st.Ino}]
		if copied && was.size == fi.Size() && was.at.Equal(fi.ModTime()) && dir.Remove(name) == nil {
			return
		}
	}
	c.Left++
}
