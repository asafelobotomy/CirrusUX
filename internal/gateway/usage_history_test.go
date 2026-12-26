package gateway

import (
	"path/filepath"
	"testing"
	"time"

	"cirrusux/internal/disks"
	"cirrusux/internal/snapshot"
)

func TestUsageHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.jsonl")
	h := openUsage(path)
	at, cpu := time.Now().Truncate(time.Second), 12.345
	add := func(after time.Duration) {
		h.add(&snapshot.Snapshot{TakenAt: at.Add(after), Temps: []float64{40, 41.26}, Usage: &snapshot.Usage{CPU: &cpu, MemUsed: 1000}})
	}
	add(0)
	add(10 * time.Second) // a job's quick reports are thinned out
	add(5 * time.Minute)
	h.add(&snapshot.Snapshot{TakenAt: at.Add(time.Hour)}) // an older agent says nothing
	if l := h.all(); len(l) != 2 || *l[0].CPU != 12.3 || *l[0].Temp != 41.3 || l[0].In != nil {
		t.Fatalf("%+v", l)
	}
	if l := openUsage(path).all(); len(l) != 2 || l[1].At != at.Add(5*time.Minute).Unix() {
		t.Fatalf("read back: %+v", l)
	}
	add(usageKept + time.Minute) // the first is over a week old now
	if l := h.all(); len(l) != 2 {
		t.Fatalf("%+v", l)
	}
	// The file is cut down when it holds twice what is kept.
	h.lines = 2 * usageMax
	add(usageKept + 10*time.Minute)
	if got := openUsage(path); got.lines != 2 || h.lines != 2 { // the 5-minute one went too
		t.Fatalf("%d lines in the file, %d counted", got.lines, h.lines)
	}
}

func TestAlertsDiskHealth(t *testing.T) {
	s, _ := newTestServer(t)
	at := time.Now()
	report := func(after time.Duration, d disks.Disk) {
		s.alertsFrom(&snapshot.Snapshot{TakenAt: at.Add(after), Disks: []disks.Disk{d}})
	}
	d := disks.Disk{Device: "sda", Model: "Example HDD", Serial: "5678", Health: disks.OK}
	report(0, d)
	d.Health, d.Problems = disks.Warn, []disks.Problem{{Kind: "reallocated", Text: "1 damaged sector replaced with spares"}}
	report(time.Minute, d)
	d.Problems[0].Text = "2 damaged sectors replaced with spares" // the same trouble
	report(2*time.Minute, d)
	if got := titles(s); len(got) != 1 || got[0] != "A disk needs watching: Example HDD (5678)" {
		t.Fatalf("got %v", got)
	}
	d.Health = disks.Failing
	report(3*time.Minute, d)
	if got := titles(s); len(got) != 2 || got[0] != "A disk is failing: Example HDD (5678)" {
		t.Fatalf("got %v", got)
	}
}
