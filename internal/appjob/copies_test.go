package appjob

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/catalogue"
)

// updated is navidrome after an update from 0.64.2 to 0.65.0 that changed
// its data.
func updated(t *testing.T) (*Env, *fakeRuntime, string) {
	t.Helper()
	e, rt, media := testEnv(t)
	at := e.Now()
	e.Now = func() time.Time { at = at.Add(time.Second); return at }
	if err := e.Run(t.Context(), navidrome(media)); err != nil {
		t.Fatal(err)
	}
	db := filepath.Join(e.Host.AppsDir, "navidrome", "data", "navidrome.db")
	os.WriteFile(db, []byte("old format"), 0o644)
	if err := e.Run(t.Context(), Request{Job: "dddd1111", Action: "update", App: "navidrome", Tag: "0.65.0", Digest: newDigest}); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(db, []byte("new format"), 0o644)
	rt.calls = nil
	return e, rt, db
}

func goBack(e *Env) Request {
	rec := Records(e.RecordsDir)[0]
	return Request{Job: "dddd3333", Action: "update", App: "navidrome", Tag: rec.PreviousTag, Digest: rec.PreviousDigest, WithData: true}
}

func read(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

func TestBackWithTheOldData(t *testing.T) {
	e, rt, db := updated(t)
	first := Records(e.RecordsDir)[0].PreviousCopy
	if first == "" {
		t.Fatal("the record doesn't name the copy")
	}
	rt.onUp = func(p catalogue.Plan) {
		if got := read(db); got != "old format" {
			t.Errorf("%s started with %q", p.App.Tag, got)
		}
	}
	if err := e.Run(t.Context(), goBack(e)); err != nil {
		t.Fatal(err)
	}
	rec := Records(e.RecordsDir)[0]
	if rec.Tag != "0.64.2" || rec.PreviousTag != "0.65.0" || rec.PreviousCopy == first {
		t.Errorf("record %+v", rec)
	}
	// What was written since is kept, and so is the copy itself.
	if got := read(filepath.Join(e.ArchiveDir, rec.PreviousCopy, "data", "navidrome.db")); got != "new format" {
		t.Errorf("today's data: %q", got)
	}
	if got := read(filepath.Join(e.ArchiveDir, first, "data", "navidrome.db")); got != "old format" {
		t.Errorf("the copy: %q", got)
	}
	// And forward again, with today's data.
	rt.onUp = nil
	if err := e.Run(t.Context(), goBack(e)); err != nil || read(db) != "new format" {
		t.Errorf("forward again: %v, %q", err, read(db))
	}
}

func TestBackWithTheOldDataFails(t *testing.T) {
	e, rt, db := updated(t)
	before := Records(e.RecordsDir)[0]
	copies := 0
	e.Copy = func(ctx context.Context, src, dst string) error {
		if copies++; copies == 1 {
			os.MkdirAll(dst, 0o755) // half of it
			return errors.New("disk full")
		}
		return CopyTree(ctx, src, dst)
	}
	check := func(what string, err error) {
		t.Helper()
		if err == nil || read(db) != "new format" || Records(e.RecordsDir)[0].Tag != "0.65.0" || Records(e.RecordsDir)[0].PreviousCopy != before.PreviousCopy {
			t.Errorf("%s: %v, data %q, record %+v", what, err, read(db), Records(e.RecordsDir)[0])
		}
		if last := rt.last.App.Tag; last != "0.65.0" {
			t.Errorf("%s: %s runs", what, last)
		}
	}
	check("the copy breaks off", e.Run(t.Context(), goBack(e)))
	e.Healthy = func(context.Context, string) error { return errors.New("502") }
	e.HealthTimeout = 20 * time.Millisecond
	check("the old version doesn't answer", e.Run(t.Context(), goBack(e)))
}

func TestBackWithDataRefused(t *testing.T) {
	e, _, _ := updated(t)
	other := goBack(e)
	other.Tag = "0.66.0"
	if _, err := e.Check(other); err == nil || !strings.Contains(err.Error(), "only going back") {
		t.Errorf("another version: %v", err)
	}
	stamp := Records(e.RecordsDir)[0].PreviousCopy
	os.RemoveAll(filepath.Join(e.ArchiveDir, stamp))
	if _, err := e.Check(goBack(e)); !errors.Is(err, errNoCopy) {
		t.Errorf("deleted by hand: %v", err)
	}
	if err := e.ForgetCopy(stamp); err != nil || Records(e.RecordsDir)[0].PreviousCopy != "" {
		t.Errorf("not forgotten: %v", err)
	}
	if _, err := e.Check(goBack(e)); !errors.Is(err, errNoCopy) {
		t.Errorf("forgotten: %v", err)
	}
	for _, bad := range []string{`"action":"remove"`, `"action":"install"`} {
		if _, err := ParseRequest([]byte(`{"job":"abcd1234",` + bad + `,"app":"kavita","withData":true}`)); err == nil {
			t.Errorf("accepted with %s", bad)
		}
	}
}
