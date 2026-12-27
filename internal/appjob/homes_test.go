package appjob

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/catalogue"
)

// bigDisk is testEnv with a second place for apps' data.
func bigDisk(t *testing.T) (e *Env, rt *fakeRuntime, big string, req Request) {
	e, rt, media := testEnv(t)
	big = filepath.Join(filepath.Dir(media), "big")
	os.MkdirAll(big, 0o755)
	os.MkdirAll(e.Host.AppsDir, 0o755)
	e.Host.Places = []string{big}
	req = navidrome(media)
	req.Options.Places = map[string]string{"data": big}
	return e, rt, big, req
}

func put(t *testing.T, file, text string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(text), 0o640); err != nil {
		t.Fatal(err)
	}
}

func text(file string) string { b, _ := os.ReadFile(file); return string(b) }

func TestInstallMakesTheMediaFolder(t *testing.T) {
	e, _, media := testEnv(t)
	owned := map[string]int{}
	e.Chown = func(p string, uid, _ int) error { owned[p] = uid; return nil }
	req := navidrome(media)
	req.Options.Media["music"] = filepath.Join(media, "new", "music")
	outside := t.TempDir()

	// A link in the media folder doesn't lead root out of it.
	os.Symlink(outside, filepath.Join(media, "way"))
	if err := e.makeInside(media, "way/music"); err == nil {
		t.Error("made a folder through a link")
	}
	if l, _ := os.ReadDir(outside); len(l) != 0 {
		t.Error("something was made outside the media folder")
	}

	// Its disk isn't there: nothing is made in its place.
	e.Mounted = func(string) error { return errors.New("the disk isn't mounted now") }
	if err := e.Run(context.Background(), req); err == nil || !strings.Contains(err.Error(), "isn't mounted") {
		t.Errorf("no disk: %v", err)
	}
	if _, err := os.Stat(filepath.Join(media, "new")); err == nil {
		t.Error("made a folder where the disk belongs")
	}
	e.Mounted, e.Chown = nil, nil
	if err := e.Run(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(media, "new", "music"))
	if err != nil || fi.Mode().Perm() != 0o775 || fi.Mode()&fs.ModeSetgid == 0 {
		t.Errorf("made: %v %v", fi, err)
	}
}

func TestInstallNeedsAFolderAppsCanUse(t *testing.T) {
	e, rt, media := testEnv(t)
	var asked []bool
	e.CanUse = func(_ string, write bool) bool { asked = append(asked, write); return false }
	err := e.Run(context.Background(), navidrome(media))
	if err == nil || !strings.Contains(err.Error(), "user 990, group 990") || len(rt.calls) != 0 {
		t.Errorf("a folder apps can't use: %v, calls %v", err, rt.calls)
	}
	if len(asked) != 1 || asked[0] {
		t.Errorf("asked to write = %v: it only reads the music", asked)
	}
}

// A link an app could have planted in a media folder never leads another app
// out of them; one that stays inside, or a media folder that is a link
// itself, is fine.
func TestMediaLinksStayInside(t *testing.T) {
	outside := t.TempDir()
	if err := os.Mkdir(filepath.Join(outside, "cirrusux"), 0o755); err != nil {
		t.Fatal(err)
	}
	try := func(name, target, pick, want string) {
		t.Helper()
		e, rt, media := testEnv(t)
		if target == "inside" {
			target = filepath.Join(media, "real")
			if err := os.Mkdir(target, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(target, filepath.Join(media, "link")); err != nil {
			t.Fatal(err)
		}
		req := navidrome(media)
		req.Options.Media["music"] = filepath.Join(media, pick)
		err := e.Run(context.Background(), req)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want) || len(rt.calls) != 0) {
			t.Errorf("%s: %v, calls %v", name, err, rt.calls)
		}
	}
	try("a link out", outside, "link", "leads out of the media folders, to "+outside)
	try("through a link out", outside, "link/cirrusux", "leads out of the media folders")
	try("made through a link out", outside, "link/new", "making the folder")
	try("a link to nothing", filepath.Join(outside, "none"), "link", "doesn't exist")
	try("a link inside", "inside", "link", "")
	if _, err := os.Lstat(filepath.Join(outside, "new")); err == nil {
		t.Error("made a folder outside the media folders")
	}

	e, _, media := testEnv(t)
	linked := filepath.Join(t.TempDir(), "media")
	if err := os.Symlink(media, linked); err != nil {
		t.Fatal(err)
	}
	e.Host.MediaRoots = []string{linked}
	if err := e.Run(context.Background(), navidrome(linked)); err != nil {
		t.Errorf("a media folder that is a link: %v", err)
	}
}

func TestPlaceMustBeReady(t *testing.T) {
	e, rt, big, req := bigDisk(t)
	try := func(want string) {
		t.Helper()
		if err := e.Run(context.Background(), req); err == nil || !strings.Contains(err.Error(), want) || len(rt.calls) != 0 {
			t.Errorf("want %q: %v, calls %v", want, err, rt.calls)
		}
	}
	e.RootOnly = func(string) error { return errors.New("somebody else can change it") }
	try("somebody else")
	e.RootOnly = nil
	e.Mounted = func(p string) error {
		if p == big {
			return errors.New("the big disk isn't mounted")
		}
		return nil
	}
	try("isn't mounted")
	e.Mounted = nil
	os.Remove(big)
	try("doesn't exist")
	if _, err := os.Stat(big); err == nil {
		t.Error("the place was made")
	}
}

// An app with its data on another disk: every step keeps to that disk.
func TestDataOnAnotherDisk(t *testing.T) {
	e, rt, big, req := bigDisk(t)
	ctx := context.Background()
	if err := e.Run(ctx, req); err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(big, "navidrome", "data", "library.db")
	put(t, db, "today")
	if _, err := os.Stat(filepath.Join(e.Host.AppsDir, "navidrome", "data")); err == nil {
		t.Error("a second data folder in AppsDir")
	}

	// Its settings can change, its disk can't.
	moved := req.Options
	moved.Places = nil
	moved.Ports = map[string]int{"web": 4600}
	if err := e.Run(ctx, Request{Job: "aaaa0002", Action: "configure", App: "navidrome", Options: moved}); err == nil || !strings.Contains(err.Error(), "another disk") {
		t.Errorf("moved by configure: %v", err)
	}
	moved.Places = req.Options.Places
	if err := e.Run(ctx, Request{Job: "aaaa0003", Action: "configure", App: "navidrome", Options: moved}); err != nil {
		t.Fatal(err)
	}

	// An update that breaks its data puts the copy back.
	rt.onUp = func(p catalogue.Plan) {
		if p.App.Tag == "9.9.9" {
			put(t, db, "broken")
		}
	}
	e.Healthy = func(context.Context, string) error {
		if rt.last.App.Tag == "9.9.9" {
			return errors.New("502")
		}
		return nil
	}
	e.HealthTimeout = 20 * time.Millisecond
	if err := e.Run(ctx, Request{Job: "aaaa0004", Action: "update", App: "navidrome", Tag: "9.9.9", Digest: newDigest}); err == nil {
		t.Fatal("the update passed")
	}
	if text(db) != "today" {
		t.Errorf("after going back: %q", text(db))
	}
	if l, _ := filepath.Glob(filepath.Join(PlaceArchive(big), "navidrome-before-*")); len(l) != 1 {
		t.Errorf("the copy isn't on its own disk: %v", l)
	}
	rt.onUp = nil

	if err := e.Run(ctx, Request{Job: "aaaa0005", Action: "remove", App: "navidrome"}); err != nil {
		t.Fatal(err)
	}
	stamp := "navidrome-20261102-120000"
	if text(filepath.Join(PlaceArchive(big), stamp, "data", "library.db")) != "today" {
		t.Error("its data isn't in the archive of its disk")
	}
	if _, err := os.Stat(filepath.Join(e.ArchiveDir, stamp, "cirrusux-record.json")); err != nil {
		t.Error("its record isn't in the archive")
	}
	if _, err := os.Stat(filepath.Join(big, "navidrome")); err == nil {
		t.Error("its folder is still there")
	}
}

func TestRemoveWaitsForTheDisk(t *testing.T) {
	e, rt, _, req := bigDisk(t)
	if err := e.Run(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	rt.calls = nil
	e.Mounted = func(string) error { return errors.New("isn't mounted now") }
	if err := e.Run(context.Background(), Request{Job: "aaaa0002", Action: "remove", App: "navidrome"}); err == nil || len(rt.calls) != 0 {
		t.Errorf("removed without its disk: %v, calls %v", err, rt.calls)
	}
}

func TestRestoreTwoDisks(t *testing.T) {
	e, _, big, req := bigDisk(t)
	ctx := context.Background()
	if err := e.Run(ctx, req); err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(big, "navidrome", "data", "library.db")
	put(t, db, "today")
	unpack := func(withBig bool) Unpack {
		return func(_ context.Context, folder, into string) (string, error) {
			at := filepath.Join(into, "navidrome")
			if strings.HasPrefix(folder, big) {
				if !withBig {
					return "", fs.ErrNotExist
				}
				os.MkdirAll(filepath.Join(at, "data"), 0o750)
				return at, os.WriteFile(filepath.Join(at, "data", "library.db"), []byte("last week"), 0o640)
			}
			return at, os.MkdirAll(at, 0o750)
		}
	}
	none := func(context.Context, string, string) (string, error) { return "", fs.ErrNotExist }
	if err := e.Restore(ctx, "aaaa0009", "navidrome", "b", none); err == nil || !strings.Contains(err.Error(), "nothing was changed") {
		t.Errorf("a backup without the app: %v", err)
	}
	if err := e.Restore(ctx, "aaaa0002", "navidrome", "b", unpack(false)); err != nil {
		t.Fatal(err)
	}
	if st := status(t, e, "aaaa0002"); text(db) != "today" || !strings.Contains(st.Detail, "doesn't hold "+filepath.Join(big, "navidrome")) {
		t.Errorf("a backup without the big disk: %q, %q", text(db), st.Detail)
	}
	later := e.Now().Add(time.Hour)
	e.Now = func() time.Time { return later }
	if err := e.Restore(ctx, "aaaa0003", "navidrome", "b", unpack(true)); err != nil {
		t.Fatal(err)
	}
	if text(db) != "last week" {
		t.Errorf("restored: %q", text(db))
	}
	// One that doesn't start: both disks go back.
	put(t, db, "now")
	later = later.Add(time.Hour)
	e.Healthy = func(context.Context, string) error { return errors.New("502") }
	e.HealthTimeout = 20 * time.Millisecond
	if err := e.Restore(ctx, "aaaa0004", "navidrome", "b", unpack(true)); err == nil || text(db) != "now" {
		t.Errorf("after a failed restore: %v, %q", err, text(db))
	}
}

// An app that ran as root and now runs as the apps' user gets its files,
// links not followed, and only once it's stopped.
func TestAdopt(t *testing.T) {
	e, rt, media := testEnv(t)
	e.Host.UID, e.Host.GID = os.Getuid(), os.Getgid()
	e.Chown = func(string, int, int) error { return nil }
	if err := e.Run(context.Background(), navidrome(media)); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(e.Host.AppsDir, "navidrome")
	put(t, filepath.Join(dir, "data", "library.db"), "x")
	plan := rt.last
	if plan.User == "" {
		t.Fatal("this test needs an app that runs as the apps' user")
	}
	if e.strangers(plan) {
		t.Error("its own files are called somebody else's")
	}
	e.Host.UID++ // now they are
	var given []string
	e.Chown = func(p string, _, _ int) error { given = append(given, p); return nil }
	rt.calls = nil
	req := navidrome(media)
	req.Job, req.Action, req.Options.Ports = "aaaa0002", "configure", map[string]int{"web": 4600}
	if err := e.Run(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(rt.calls, ","); !strings.HasPrefix(got, "stop navidrome,up navidrome") {
		t.Errorf("calls = %v", rt.calls)
	}
	all := strings.Join(given, " ")
	if !strings.Contains(all, filepath.Join(dir, "data", "library.db")) || strings.Contains(all, media) {
		t.Errorf("given: %v", given)
	}
}
