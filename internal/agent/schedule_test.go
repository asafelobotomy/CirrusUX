package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cirrusux/internal/offsite"
	"cirrusux/internal/snapshot"
)

func TestFirstScheduleRetriesSoonWhenTheFirstReportFails(t *testing.T) {
	now := time.Date(2026, 11, 11, 10, 40, 0, 0, time.UTC)

	next, retry := firstSchedule(true, now, 5*time.Minute)
	if !next.Equal(now.Add(5*time.Minute)) || !retry.IsZero() {
		t.Errorf("a first report that worked: next %v, retry until %v; want a full interval, no retrying", next.Sub(now), retry)
	}

	next, retry = firstSchedule(false, now, 5*time.Minute)
	if !next.Equal(now.Add(15 * time.Second)) {
		t.Errorf("a first report that failed: next in %v, want 15s", next.Sub(now))
	}
	if !retry.Equal(now.Add(3 * time.Minute)) {
		t.Errorf("a first report that failed: retrying for %v, want 3m", retry.Sub(now))
	}
}

// An action that starts a job is followed by reports until one has the job:
// the panel must not wait for the next regular report to show it.
func TestReportsComeSoonAfterAJobStarts(t *testing.T) {
	for action, want := range map[string]bool{"app_configure": true, "app_install": true, "os_upgrade": true, "os_check": true, "storage_scan": true, "container_stop": false, "logs": false, "backup_run": true, "av_run": true, "backup_copy_now": true} {
		if startsJob(action) != want {
			t.Errorf("startsJob(%q) = %v", action, !want)
		}
	}
	old := jobLook
	jobLook = 5 * time.Millisecond
	defer func() { jobLook = old }()

	a := New(Config{}, &Collector{})
	done := make(chan struct{})
	go func() { a.lookForJob(context.Background()); close(done) }()
	for i := range 3 {
		select {
		case <-a.pushNow:
		case <-time.After(2 * time.Second):
			t.Fatalf("no report asked for (look %d)", i+1)
		}
	}
	a.jobsRunning.Store(true) // a report had the job: the usual pace takes over
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("still looking for a job a report already had")
	}
}

// Setup leaves a file when it has changed the server; the agent takes it as
// a call for a report, once.
func TestSetupCanAskForAReport(t *testing.T) {
	ask := filepath.Join(t.TempDir(), "report-now")
	a := New(Config{AskFile: ask}, &Collector{})
	if a.asked() {
		t.Fatal("asked with no file there")
	}
	if err := os.WriteFile(ask, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !a.asked() {
		t.Fatal("the file wasn't seen")
	}
	if a.asked() {
		t.Fatal("asked twice for one file")
	}
	if New(Config{}, &Collector{}).asked() {
		t.Fatal("asked with no file named")
	}
}

// A copy of the backups and a virus scan, the first one too, keep reports
// coming until they end, as a backup does.
func TestOtherWorkKeepsReportsComing(t *testing.T) {
	now := time.Now()
	for name, c := range map[string]struct {
		s    snapshot.Snapshot
		want bool
	}{
		"nothing":    {snapshot.Snapshot{Security: &snapshot.Security{}}, false},
		"backup":     {snapshot.Snapshot{Backups: snapshot.Backups{RunningSince: &now}}, true},
		"copy":       {snapshot.Snapshot{Backups: snapshot.Backups{Copy: &offsite.Status{Running: true}}}, true},
		"copy idle":  {snapshot.Snapshot{Backups: snapshot.Backups{Copy: &offsite.Status{}}}, false},
		"first scan": {snapshot.Snapshot{Security: &snapshot.Security{Scanning: true}}, true},
	} {
		if got := otherWork(c.s); got != c.want {
			t.Errorf("%s: otherWork = %v", name, got)
		}
	}
}
