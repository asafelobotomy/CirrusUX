package appjob

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/store"
)

// What the root helper holds to whatever the gateway asks: an app removed
// and installed again can't come back as an older signed definition, and a
// plain update only goes forwards or back to the version before.
func TestNoWayBack(t *testing.T) {
	e, _, media := testEnv(t)
	e.SerialsDir = t.TempDir()
	key, sec, _ := store.GenerateKey("extra", nil)
	e.Sources = []store.Source{{Name: "extra", URL: "https://example.org/", Keys: []store.Key{key}}}
	later := e.Now().Add(24 * time.Hour)
	const firstDigest = "sha256:3df0fca81d2b81d3ccff31ab654dff091f87925aaf88ff1724fc4a6baed2e04f"
	v1 := musicBox(t, sec, 1, "0.66.0", firstDigest, later)
	v2 := musicBox(t, sec, 2, "0.67.0", nextDigest, later)
	run := func(job, action string, def *store.Signed, tag, digest string) error {
		r := Request{Job: job, Action: action, App: "music-box", Definition: def, Tag: tag, Digest: digest}
		if def != nil {
			r.Source = "extra"
		}
		if action == "install" {
			r.Options = catalogue.Options{Media: map[string]string{"music": filepath.Join(media, "music")}}
		}
		return e.Run(context.Background(), r)
	}
	if err := run("dddd0001", "install", v2, "", ""); err != nil {
		t.Fatal(err)
	}

	// Not to an older version of the image that it never ran here.
	if err := run("dddd0002", "update", nil, "0.63.0", firstDigest); err == nil || !strings.Contains(err.Error(), "is older") {
		t.Errorf("an update to an older version: %v", err)
	}
	if err := run("dddd0008", "update", nil, "0.63", firstDigest); err == nil || !strings.Contains(err.Error(), "is older") {
		t.Errorf("an update to an older version with a shorter tag: %v", err)
	}
	// Forwards is an update like any other.
	const third = "sha256:6666666666666666666666666666666666666666666666666666666666666666"
	if err := run("dddd0003", "update", nil, "0.68.0", third); err != nil {
		t.Fatal(err)
	}
	// And back to the version before is still there.
	if err := run("dddd0004", "update", nil, "0.67.0", nextDigest); err != nil {
		t.Fatal(err)
	}

	// Removed and installed again: the older definition is still refused.
	if err := run("dddd0005", "remove", nil, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := run("dddd0006", "install", v1, "", ""); !errors.Is(err, store.ErrReplay) {
		t.Errorf("an older definition after a removal: %v", err)
	}
	if err := run("dddd0007", "install", v2, "", ""); err != nil {
		t.Errorf("the definition it had: %v", err)
	}
}

// A shared network stays within its source: another source's app that names
// the official apps' network gets one of its own.
func TestSharedNetworkPerSource(t *testing.T) {
	a := catalogue.App{Network: "media"}
	for source, want := range map[string]string{"": "media", store.BuiltIn: "media", store.Official: "media", "extra": "extra.media", store.Own: "own.media"} {
		if got := scoped(a, source).Network; got != want {
			t.Errorf("from %q: %s, want %s", source, got, want)
		}
	}
	if got := scoped(catalogue.App{}, "extra").Network; got != "" {
		t.Errorf("no network asked for: %q", got)
	}
}
