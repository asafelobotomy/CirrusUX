package appjob

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRestore(t *testing.T) {
	e, rt, media := testEnv(t)
	ctx := context.Background()
	never := func(context.Context, string, string) (string, error) {
		t.Error("unpacked for an app that isn't installed")
		return "", nil
	}
	if err := e.Restore(ctx, "aaaa0001", "navidrome", "b.tar.zst.age", never); err == nil || !strings.Contains(err.Error(), "isn't installed") {
		t.Errorf("not installed: %v", err)
	}
	req := navidrome(media)
	if err := e.Run(ctx, req); err != nil {
		t.Fatal(err)
	}
	appDir := filepath.Join(e.Host.AppsDir, "navidrome")
	db := filepath.Join(appDir, "data", "library.db")
	os.WriteFile(db, []byte("today"), 0o640)
	read := func() string { b, _ := os.ReadFile(db); return string(b) }
	unpack := func(_ context.Context, folder, into string) (string, error) {
		if folder != appDir {
			t.Errorf("asked for %s", folder)
		}
		at := filepath.Join(into, "x", "navidrome")
		os.MkdirAll(filepath.Join(at, "data"), 0o750)
		return at, os.WriteFile(filepath.Join(at, "data", "library.db"), []byte("last week"), 0o640)
	}

	// A key that doesn't open it: the app isn't even stopped.
	rt.calls = nil
	err := e.Restore(ctx, "aaaa0002", "navidrome", "b.tar.zst.age", func(context.Context, string, string) (string, error) {
		return "", errors.New("this key doesn't open that backup")
	})
	if err == nil || !strings.Contains(err.Error(), "nothing was changed") || len(rt.calls) != 0 || read() != "today" {
		t.Errorf("wrong key: %v, calls %v", err, rt.calls)
	}

	if err := e.Restore(ctx, "aaaa0003", "navidrome", "b.tar.zst.age", unpack); err != nil {
		t.Fatal(err)
	}
	if read() != "last week" || len(rt.calls) != 2 || !strings.HasPrefix(rt.calls[0], "stop") || !strings.HasPrefix(rt.calls[1], "up") {
		t.Errorf("restored: %q, calls %v", read(), rt.calls)
	}
	st := status(t, e, "aaaa0003")
	aside := strings.TrimPrefix(st.Detail, "the files it had are in ")
	if b, _ := os.ReadFile(filepath.Join(aside, "data", "library.db")); string(b) != "today" {
		t.Errorf("the files from before aren't in %q", aside)
	}

	at := e.Now().Add(time.Hour)
	e.Now = func() time.Time { return at }
	// Restored files the app doesn't answer with: the current ones come back.
	os.WriteFile(db, []byte("now"), 0o640)
	e.Healthy = func(context.Context, string) error { return errors.New("502") }
	e.HealthTimeout = 20 * time.Millisecond
	if err := e.Restore(ctx, "aaaa0004", "navidrome", "b.tar.zst.age", unpack); err == nil || !strings.Contains(err.Error(), "files from before") {
		t.Errorf("no answer: %v", err)
	}
	if read() != "now" {
		t.Errorf("after a failed restore: %q", read())
	}
	left, _ := filepath.Glob(filepath.Join(e.ArchiveDir, ".restore-*"))
	if len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}
