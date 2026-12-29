package files

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func quiet(Progress) error { return nil }

// left fails the test if something unfinished stayed in a folder.
func left(t *testing.T, dir string) {
	t.Helper()
	if l, _ := filepath.Glob(dir + "/.cirrusux-upload-*"); len(l) > 0 {
		t.Errorf("left behind: %v", l)
	}
}

func TestCopyFolder(t *testing.T) {
	r, top := tree(t)
	m := top + "/media"
	old := time.Date(2020, 5, 4, 3, 2, 1, 0, time.UTC)
	if err := errors.Join(os.Symlink(top+"/secret", m+"/Films/link"), syscall.Mkfifo(m+"/Films/pipe", 0o600),
		os.Chmod(m+"/Films/a.mkv", 0o640), os.Chtimes(m+"/Films/a.mkv", old, old), os.Chmod(m+"/Films/Old", 0o700)); err != nil {
		t.Fatal(err)
	}
	var end Progress
	if err := r.Copy(m+"/Films", m+"/Music/Films", testJob, false, func(p Progress) error { end = p; return nil }); err != nil {
		t.Fatal(err)
	}
	if !end.Ended || end.Renamed || end.Skipped != 1 || end.Done != 4 {
		t.Errorf("%+v", end)
	}
	c := m + "/Music/Films"
	fi, err := os.Stat(c + "/a.mkv")
	if err != nil || fi.Mode() != 0o640 || !fi.ModTime().Equal(old) {
		t.Errorf("the file: %v %v", fi, err)
	}
	if to, _ := os.Readlink(c + "/link"); to != top+"/secret" {
		t.Errorf("a link was not copied as one: %q", to)
	}
	if fi, _ := os.Stat(c + "/Old"); fi == nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("the folder in it: %v", fi)
	}
	if exists(c+"/pipe") || !exists(m+"/Films/a.mkv") {
		t.Error("the pipe was copied, or the original is gone")
	}
	left(t, m+"/Music")
}

func TestCopyRefuses(t *testing.T) {
	r, top := tree(t)
	m := top + "/media"
	if err := os.Symlink(top+"/secret", m+"/out"); err != nil {
		t.Fatal(err)
	}
	for _, move := range []bool{false, true} {
		for _, c := range [][2]string{
			{m + "/note.txt", m + "/Films/a.mkv"},      // taken
			{m + "/Films", m + "/Films/Old/x"},         // into itself
			{m + "/note.txt", top + "/secret/x"},       // outside
			{top + "/secret/key", m + "/key"},          // from outside
			{m + "/note.txt", top + "/apps/x"},         // locked
			{top + "/apps/jellyfin/db", m + "/db"},     // from a locked place
			{m + "/note.txt", m + "/out/x"},            // through a link
			{m + "/out", m + "/Music/out"},             // a link itself
			{m + "/gone", m + "/x"},                    // not there
			{m + "/note.txt", m + "/.hidden-too"},      // hidden
			{m + "/note.txt", m + "/not/there/yet.md"}, // no such folder
		} {
			if err := r.Copy(c[0], c[1], testJob, move, quiet); err == nil {
				t.Errorf("%v (move %v) was allowed", c, move)
			}
		}
	}
	if b, _ := os.ReadFile(m + "/Films/a.mkv"); string(b) != "film" {
		t.Errorf("overwritten: %q", b)
	}
	if !exists(m+"/note.txt") || !exists(top+"/apps/jellyfin/db") {
		t.Error("something is gone")
	}
	r.ReadOnly = true
	if err := r.Copy(m+"/note.txt", m+"/n2.txt", testJob, false, quiet); err == nil {
		t.Error("a view only file manager copied")
	}
	left(t, m)
}

func TestAStoppedCopyLeavesNothing(t *testing.T) {
	r, top := tree(t)
	m := top + "/media"
	stop := errors.New("stopped")
	for at := 1; ; at++ {
		n := 0
		err := r.Copy(m+"/Films", m+"/Music/Films", testJob, false, func(p Progress) error {
			if n++; n == at && !p.Ended {
				return stop
			}
			return nil
		})
		if err == nil {
			if at < 3 {
				t.Errorf("it could be stopped only %d times", at-1)
			}
			break
		}
		if !errors.Is(err, stop) || exists(m+"/Music/Films") {
			t.Fatalf("stopped at %d: %v", at, err)
		}
		left(t, m+"/Music")
	}
}

func TestMoveWithinADiskIsARename(t *testing.T) {
	r, top := tree(t)
	m := top + "/media"
	var end Progress
	if err := r.Copy(m+"/Films", m+"/Music/Films", testJob, true, func(p Progress) error { end = p; return nil }); err != nil {
		t.Fatal(err)
	}
	if !end.Ended || !end.Renamed || exists(m+"/Films") || !exists(m+"/Music/Films/a.mkv") {
		t.Errorf("%+v", end)
	}
}

// What a move to another disk does once everything is copied, with things
// that changed meanwhile.
func TestTakeAwayKeepsWhatChanged(t *testing.T) {
	_, top := tree(t)
	films := top + "/media/Films"
	for _, n := range []string{"b.mkv", "c.mkv"} {
		if err := os.WriteFile(films+"/"+n, []byte(n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	from, err := os.OpenRoot(top + "/media")
	if err != nil {
		t.Fatal(err)
	}
	defer from.Close()
	to, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer to.Close()
	c := &copier{tell: quiet, copied: map[inode]stamp{}}
	if err := c.put(from, "Films", to, "x"); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.WriteFile(films+"/b.mkv", []byte("longer than it was"), 0o600), os.WriteFile(films+"/new", nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	c.takeAway(from, "Films")
	if c.Left != 2 {
		t.Errorf("%d left, want 2", c.Left)
	}
	for n, want := range map[string]bool{"a.mkv": false, "c.mkv": false, "Old": false, "b.mkv": true, "new": true} {
		if exists(films+"/"+n) != want {
			t.Errorf("%s there: %v, want %v", n, !want, want)
		}
	}
}

// A real move between disks, where this machine has a second one.
func TestMoveToAnotherDisk(t *testing.T) {
	r, top := tree(t)
	other, err := os.MkdirTemp("/dev/shm", "cirrusux")
	if err != nil {
		t.Skip("no second disk here")
	}
	t.Cleanup(func() { os.RemoveAll(other) })
	r.Places = append(r.Places, Place{Path: other, Label: "Other"})
	var end Progress
	err = r.Copy(top+"/media/Films", other+"/Films", testJob, true, func(p Progress) error { end = p; return nil })
	if err != nil && strings.Contains(err.Error(), "room") {
		t.Skip(err)
	}
	if err != nil || !end.Ended || end.Left != 0 {
		t.Fatalf("%+v %v", end, err)
	}
	if exists(top+"/media/Films") || !exists(other+"/Films/a.mkv") {
		t.Error("it is in the wrong place")
	}
	left(t, other)
}

func TestCopiedLinksKeepTheirOwner(t *testing.T) {
	r, top := tree(t)
	m := top + "/media"
	if err := os.Symlink("a.mkv", m+"/Films/link"); err != nil {
		t.Fatal(err)
	}
	if err := r.Copy(m+"/Films", m+"/Films (2)", testJob, false, func(Progress) error { return nil }); err != nil {
		t.Fatal(err)
	}
	was, _ := os.Lstat(m + "/Films/link")
	now, err := os.Lstat(m + "/Films (2)/link")
	if err != nil {
		t.Fatal(err)
	}
	a, b := was.Sys().(*syscall.Stat_t), now.Sys().(*syscall.Stat_t)
	if a.Uid != b.Uid || a.Gid != b.Gid {
		t.Errorf("the link is %d:%d, its copy %d:%d", a.Uid, a.Gid, b.Uid, b.Gid)
	}
}
