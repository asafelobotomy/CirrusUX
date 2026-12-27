package agent

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"cirrusux/internal/appjob"
	"cirrusux/internal/catalogue"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/store"
)

// recordImmich records the example Immich, with a stop time of its own, as
// installed in recordsDir.
func recordImmich(t *testing.T, runtime string) catalogue.App {
	t.Helper()
	b, err := os.ReadFile("../../docs/examples/immich.json")
	if err != nil {
		t.Fatal(err)
	}
	def, err := catalogue.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	def.StopSeconds, def.MinVersion = 300, catalogue.StopSince
	signed, err := store.PackOwn(def, 1)
	if err != nil {
		t.Fatal(err)
	}
	rec := appjob.Record{App: def.ID, Tag: def.Tag, Digest: def.Digest, Source: store.Own, Serial: 1, Definition: &signed, Runtime: runtime}
	if err := fsutil.WriteJSON(filepath.Join(recordsDir, def.ID+".json"), rec, 0o644); err != nil {
		t.Fatal(err)
	}
	return def
}

// The agent waits as long as the app's own definition says, for its services
// too, and lets other actions go on meanwhile.
func TestStopTime(t *testing.T) {
	old := recordsDir
	recordsDir = t.TempDir()
	defer func() { recordsDir = old }()
	def := recordImmich(t, "")
	for name, want := range map[string]time.Duration{def.ID: 330 * time.Second, def.ID + ".database": 330 * time.Second, "kavita": 90 * time.Second} {
		if got := stopTime(name); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
		args := map[string]string{"name": name}
		if got := slow(command{Action: "container_stop", Args: args}); got != (want > 90*time.Second) {
			t.Errorf("%s: slow = %v", name, got)
		}
		if slow(command{Action: "container_start", Args: args}) {
			t.Errorf("%s: a start is never slow", name)
		}
	}
}
