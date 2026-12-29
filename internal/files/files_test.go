package files

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	testID  = "20261226-120000-0123abcd"
	testJob = "0123456789abcdef"
)

// tree makes places to work in: media is open, apps is locked.
func tree(t *testing.T) (Rules, string) {
	t.Helper()
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"media/Films/Old", "media/Music", "apps/jellyfin", "secret"} {
		if err := os.MkdirAll(filepath.Join(top, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for f, body := range map[string]string{"media/Films/a.mkv": "film", "media/note.txt": "note", "apps/jellyfin/db": "db", "secret/key": "key", "media/.hidden": "h"} {
		if err := os.WriteFile(filepath.Join(top, f), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Rules{Places: []Place{{Path: top + "/media", Label: "Media"}, {Path: top + "/apps", Label: "Apps", Locked: WhyApps}}}, top
}

func isLocked(err error) bool {
	var l *ErrLocked
	return errors.As(err, &l)
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func TestPathsOutsideThePlacesAreRefused(t *testing.T) {
	r, top := tree(t)
	for _, p := range []string{"/etc/passwd", top, top + "/secret/key", top + "/media/../secret/key", top + "/mediax", "media/note.txt",
		"", top + "/media/a\nb", top + "/media//note.txt", top + "/media/\xff"} {
		if _, _, err := r.Open(p); err == nil {
			t.Errorf("Open(%q) was allowed", p)
		}
		if err := r.Delete(p, testID, "me", time.Now()); err == nil {
			t.Errorf("Delete(%q) was allowed", p)
		}
		if err := r.Move(top+"/media/note.txt", p); err == nil {
			t.Errorf("Move to %q was allowed", p)
		}
	}
	if !exists(top + "/media/note.txt") {
		t.Error("the file moved")
	}
}

func TestLinksAreNeverFollowed(t *testing.T) {
	r, top := tree(t)
	m := top + "/media"
	for link, to := range map[string]string{"out": top + "/secret", "toapps": top + "/apps", "inner": m + "/Films", "keylink": top + "/secret/key"} {
		if err := os.Symlink(to, filepath.Join(m, link)); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{m + "/out/key", m + "/toapps/jellyfin/db", m + "/inner/a.mkv", m + "/keylink"} {
		if _, _, err := r.Open(p); err == nil {
			t.Errorf("Open(%s) followed a link", p)
		}
		if err := r.Permit(p, "644", "666"); err == nil {
			t.Errorf("Permit(%s) followed a link", p)
		}
	}
	for _, p := range []string{m + "/out", m + "/inner"} {
		if _, err := r.List(p, ""); err == nil {
			t.Errorf("List(%s) followed a link", p)
		}
		if err := r.Save(p+"/new", testJob, 1, strings.NewReader("x")); err == nil {
			t.Errorf("Save into %s followed a link", p)
		}
		if err := r.MakeFolder(p + "/new"); err == nil {
			t.Errorf("MakeFolder in %s followed a link", p)
		}
	}
	// A planted deleted folder isn't used either.
	if err := os.Symlink(top+"/secret", m+"/"+trashDir); err != nil {
		t.Fatal(err)
	}
	if err := r.Delete(m+"/note.txt", testID, "me", time.Now()); err == nil || !exists(m+"/note.txt") {
		t.Errorf("Delete used a planted folder: %v", err)
	}
}

func TestPlantedTrashFolderIsNotTrusted(t *testing.T) {
	r, top := tree(t)
	if err := os.Mkdir(top+"/media/"+trashDir, 0o777); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(top+"/media/"+trashDir, 0o777)
	if err := r.Delete(top+"/media/note.txt", testID, "me", time.Now()); err == nil {
		t.Error("a deleted folder others can write to was used")
	}
}

func TestLockedPlaces(t *testing.T) {
	r, top := tree(t)
	db := top + "/apps/jellyfin/db"
	l, err := r.List(top+"/apps/jellyfin", "")
	if err != nil || l.Locked == "" || len(l.Entries) != 1 || l.Entries[0].Locked == "" {
		t.Fatalf("an apps folder should list as locked: %+v %v", l, err)
	}
	_, _, open := r.Open(db)
	for name, err := range map[string]error{
		"open": open, "delete": r.Delete(db, testID, "me", time.Now()), "move out": r.Move(db, top+"/media/db"),
		"move in": r.Move(top+"/media/note.txt", top+"/apps/note.txt"), "permit": r.Permit(db, "644", "600"),
		"folder": r.MakeFolder(top + "/apps/new"), "save": r.Save(top+"/apps/new", testJob, 1, strings.NewReader("x")),
		"hidden": r.Delete(top+"/media/.hidden", testID, "me", time.Now()), "hidden upload": r.Save(top+"/media/.bashrc", testJob, 1, strings.NewReader("x")),
		"a place itself": r.Delete(top+"/media", testID, "me", time.Now()),
	} {
		if !isLocked(err) {
			t.Errorf("%s: got %v, want a lock", name, err)
		}
	}
}

func TestLockedPlaceInsideAnOpenOne(t *testing.T) {
	r, top := tree(t)
	r.Places = append(r.Places, Place{Path: top, Label: "Everything"})
	if err := r.Permit(top+"/apps/jellyfin/db", "644", "600"); !isLocked(err) {
		t.Errorf("apps lost its lock: %v", err)
	}
	if err := r.Move(top+"/apps", top+"/apps2"); !isLocked(err) {
		t.Errorf("a locked place was renamed: %v", err)
	}
}

func TestSystemFoldersAreClosed(t *testing.T) {
	r := Rules{Places: []Place{{Path: "/", Label: "Folder"}}}
	for _, p := range []string{"/etc", "/etc/ssh", "/root", "/usr/bin", "/var/lib/cirrusux"} {
		if _, err := r.List(p, ""); !isLocked(err) {
			t.Errorf("List(%s): %v", p, err)
		}
	}
	own := Rules{Places: []Place{{Path: "/var/lib", Label: "Folder"}}}
	if _, err := own.List("/var/lib/cirrusux", ""); !isLocked(err) {
		t.Errorf("CirrusUX's own folder: %v", err)
	}
	if why := own.closed("/var/lib/media", own.Places[0]); why != "" {
		t.Errorf("a place set up under /var should open: %s", why)
	}
}

func TestReadOnly(t *testing.T) {
	r, top := tree(t)
	r.ReadOnly = true
	f, _, err := r.Open(top + "/media/note.txt")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	for _, err := range []error{r.MakeFolder(top + "/media/x"), r.Delete(top+"/media/note.txt", testID, "me", time.Now()),
		r.Permit(top+"/media/note.txt", "644", "600"), r.Save(top+"/media/x", testJob, 0, strings.NewReader(""))} {
		if !errors.Is(err, errReadOnly) {
			t.Errorf("got %v", err)
		}
	}
}

func TestNothingIsOverwritten(t *testing.T) {
	r, top := tree(t)
	m := top + "/media"
	if err := r.Move(m+"/note.txt", m+"/Films/a.mkv"); err == nil {
		t.Error("a move replaced a file")
	}
	if err := r.Save(m+"/note.txt", testJob, 1, strings.NewReader("x")); err == nil {
		t.Error("an upload replaced a file")
	}
	if b, _ := os.ReadFile(m + "/Films/a.mkv"); string(b) != "film" {
		t.Errorf("a.mkv holds %q", b)
	}
	if b, _ := os.ReadFile(m + "/note.txt"); string(b) != "note" {
		t.Errorf("note.txt holds %q", b)
	}
}

func TestSaveKeepsAllOrNothing(t *testing.T) {
	r, top := tree(t)
	m := top + "/media"
	if err := r.Save(m+"/new.txt", testJob, 10, strings.NewReader("short")); err == nil {
		t.Error("a cut-off upload was kept")
	}
	if err := r.Save(m+"/new.txt", testJob, 2, strings.NewReader("too long")); err == nil {
		t.Error("an upload longer than it said was kept")
	}
	if got, _ := filepath.Glob(m + "/.cirrusux-upload-*"); len(got) > 0 || exists(m+"/new.txt") {
		t.Errorf("a failed upload left %v", got)
	}
	if err := r.Save(m+"/new.txt", testJob, 3, strings.NewReader("yes")); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(m + "/new.txt"); fi.Mode().Perm() != 0o644 {
		t.Errorf("mode %v, want the folder's without enter", fi.Mode())
	}
}

func TestPermit(t *testing.T) {
	r, top := tree(t)
	p := top + "/media/note.txt"
	if err := r.Permit(p, "600", "777"); err == nil {
		t.Error("changed permissions that weren't what the person saw")
	}
	for _, bad := range []string{"4755", "", "888", "0644"} {
		if err := r.Permit(p, "644", bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if err := r.Permit(p, "644", "640"); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", fi.Mode())
	}
}

func TestDeleteRestorePurge(t *testing.T) {
	r, top := tree(t)
	p := top + "/media/Films"
	if err := r.Delete(p, testID, "alice", time.Now()); err != nil {
		t.Fatal(err)
	}
	if exists(p) {
		t.Fatal("still there")
	}
	o := r.Overview(nil)
	if len(o.Deleted) != 1 || o.Deleted[0].Path != p || o.Deleted[0].By != "alice" || o.Deleted[0].Type != "folder" {
		t.Fatalf("deleted: %+v", o.Deleted)
	}
	if l, _ := r.List(top+"/media", ""); len(l.Entries) != 3 {
		t.Errorf("the deleted folder shows in the listing: %+v", l.Entries)
	}
	if _, err := r.Purge(testID, "films"); err == nil {
		t.Error("purged without the exact name")
	}
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Restore(testID, ""); err == nil {
		t.Error("restoring replaced a folder")
	}
	os.Remove(p)
	if _, err := r.Restore(testID, ""); err != nil || !exists(p+"/a.mkv") {
		t.Fatalf("restore: %v", err)
	}
	if err := r.Delete(p, testID, "alice", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Purge(testID, "Films"); err != nil {
		t.Fatal(err)
	}
	if exists(top + "/media/" + trashDir + "/" + testID) {
		t.Error("purge left it")
	}
	if _, err := r.Restore(testID, ""); err == nil {
		t.Error("restored something deleted for good")
	}
}

func TestListFiltersAndCaps(t *testing.T) {
	r, top := tree(t)
	l, err := r.List(top+"/media", "NOTE")
	if err != nil || len(l.Entries) != 1 || l.Entries[0].Name != "note.txt" || l.Entries[0].Mode != "644" {
		t.Fatalf("%+v %v", l, err)
	}
	big := top + "/media/Music"
	for i := range 1500 {
		if err := os.WriteFile(filepath.Join(big, strings.Repeat("x", 60)+time.Duration(i).String()), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	l, err = r.List(big, "")
	if err != nil || l.Total != 1500 || len(l.Entries) >= 1500 || len(l.Entries) < 100 {
		t.Errorf("total %d, shown %d, %v", l.Total, len(l.Entries), err)
	}
}

func TestReach(t *testing.T) {
	r, top := tree(t)
	_ = os.Chmod(top+"/media", 0o777)
	_ = os.Chmod(top+"/apps", 0o700)
	who := newNames()
	stranger := Account{Name: "bob", UID: 54321}
	// The temporary folder above may be private; reach must say so.
	if reach(stranger, r.Places[1].Path, who) != "" {
		t.Error("a private folder looks reachable")
	}
	if reach(Account{Name: "root", UID: 0}, r.Places[1].Path, who) != "change" {
		t.Error("root can't reach it")
	}
}
