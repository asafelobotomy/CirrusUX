package files

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestBigFolderIsCutAfterSorting(t *testing.T) {
	r, top := tree(t)
	big := top + "/media/Music"
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range MaxEntries + 300 {
		p := filepath.Join(big, fmt.Sprintf("file-%04d.txt", i+1))
		if err := os.WriteFile(p, []byte(strings.Repeat("x", i%7)), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(big+"/largest.bin", make([]byte, 5000), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(big+"/zz-folder", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		by    string
		down  bool
		first string
	}{{SortName, false, "file-0001.txt"}, {SortName, true, "largest.bin"}, {SortSize, true, "largest.bin"},
		{SortModified, false, "file-0001.txt"}, {"nonsense", false, "file-0001.txt"}} {
		l, err := r.ListBy(big, "", c.by, c.down)
		if err != nil || l.Total != MaxEntries+302 || len(l.Entries) != MaxEntries {
			t.Fatalf("%s: total %d, shown %d, %v", c.by, l.Total, len(l.Entries), err)
		}
		if l.Entries[0].Name != "zz-folder" || l.Entries[1].Name != c.first {
			t.Errorf("%s down=%v starts with %s, %s; want the folder, then %s", c.by, c.down, l.Entries[0].Name, l.Entries[1].Name, c.first)
		}
		if l.Down != c.down || (l.Sort != c.by && c.by != "nonsense") {
			t.Errorf("%s: the listing says %s, down=%v", c.by, l.Sort, l.Down)
		}
	}
	// The newest are the ones a cut list by date has to show.
	l, _ := r.ListBy(big, "", SortModified, true)
	if got := l.Entries[2].Name; got != fmt.Sprintf("file-%04d.txt", MaxEntries+300) {
		t.Errorf("newest first gave %s", got)
	}
}

func TestListShowsSpecialBitsAndLocksOddNames(t *testing.T) {
	r, top := tree(t)
	m := top + "/media"
	if err := os.Chmod(m+"/Music", 0o775|fs.ModeSetgid|fs.ModeSticky); err != nil {
		t.Skip("the bits can't be set here:", err)
	}
	if err := os.WriteFile(m+"/two\nlines", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := r.List(m, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range l.Entries {
		switch e.Name {
		case "Music":
			if fi, _ := os.Stat(m + "/Music"); fi.Mode()&fs.ModeSetgid == 0 {
				t.Log("this disk kept no shared-group bit")
			} else if e.Special != "gt" || e.Mode != "775" {
				t.Errorf("Music: mode %s, special %q", e.Mode, e.Special)
			}
		case "two\nlines":
			if e.Locked == "" {
				t.Error("a name the panel can't send isn't locked")
			}
		case "note.txt":
			if e.Special != "" || e.Locked != "" {
				t.Errorf("note.txt: %+v", e)
			}
		}
	}
}

func TestPermitKeepsTheSharedGroup(t *testing.T) {
	r, top := tree(t)
	p := top + "/media/Music"
	if err := os.Chmod(p, 0o775|fs.ModeSetgid); err != nil {
		t.Skip("the bit can't be set here:", err)
	}
	if fi, _ := os.Stat(p); fi.Mode()&fs.ModeSetgid == 0 {
		t.Skip("this disk kept no shared-group bit")
	}
	if err := r.Permit(p, "775", "770"); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o770 || fi.Mode()&fs.ModeSetgid == 0 {
		t.Errorf("after Permit: %v", fi.Mode())
	}
	// The way that is taken where chmod may not set the bit.
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := permOnly(f, 0o750); errors.Is(err, errSharedGroup) {
		t.Skip("this disk keeps no access lists")
	} else if err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o750 || fi.Mode()&fs.ModeSetgid == 0 {
		t.Errorf("after permOnly: %v", fi.Mode())
	}
	if n, _ := syscall.Listxattr(p, nil); n > 0 {
		t.Errorf("permOnly left an access list behind (%d bytes of names)", n)
	}
}

func TestRestoreUnderAnotherName(t *testing.T) {
	r, top := tree(t)
	p := top + "/media/note.txt"
	if err := r.Delete(p, testID, "alice", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Restore(testID, ""); err == nil || strings.Contains(err.Error(), "any more") {
		t.Fatalf("restoring onto a taken name: %v", err)
	}
	for _, as := range []string{top + "/media/Films/note (2).txt", top + "/apps/note.txt", "note (2).txt", top + "/media/.note"} {
		if _, err := r.Restore(testID, as); err == nil {
			t.Errorf("restored as %s", as)
		}
	}
	as := top + "/media/note (2).txt"
	if got, err := r.Restore(testID, as); err != nil || got != as {
		t.Fatalf("restore as: %q, %v", got, err)
	}
	if b, _ := os.ReadFile(as); string(b) != "note" {
		t.Errorf("the old file reads %q", b)
	}
	if b, _ := os.ReadFile(p); string(b) != "new" {
		t.Errorf("the new file reads %q", b)
	}
}

func TestMissingPlacesAndPathsSayWhatIsWrong(t *testing.T) {
	r, top := tree(t)
	r.Places = append(r.Places, Place{Path: top + "/backups", Label: "Backups", Locked: WhyBackups})
	if _, err := r.List(top+"/backups", ""); err == nil || !strings.Contains(err.Error(), "first backup") {
		t.Errorf("no backups folder: %v", err)
	}
	_, err := r.List(top+"/media/never", "")
	if err == nil || strings.Contains(err.Error(), "any more") || !strings.Contains(err.Error(), "isn't there") {
		t.Errorf("a path that never was: %v", err)
	}
	if err := os.Symlink("note.txt", top+"/media/link"); err != nil {
		t.Fatal(err)
	}
	if err := r.Move(top+"/media/link", top+"/media/link2"); err == nil || !strings.HasPrefix(err.Error(), `"link"`) {
		t.Errorf("moving a link: %v", err)
	}
}
