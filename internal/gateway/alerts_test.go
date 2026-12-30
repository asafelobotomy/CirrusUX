package gateway

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/snapshot"
	"cirrusux/internal/storage"
)

func titles(s *Server) []string {
	out := []string{}
	for _, n := range s.notices.view().List {
		out = append(out, n.Title)
	}
	return out
}

func box(name, state, health, status string) snapshot.Container {
	return snapshot.Container{Name: name, State: state, Health: health, Status: status}
}

func TestAlertsAppDown(t *testing.T) {
	s, _ := newTestServer(t)
	at := time.Now()
	report := func(after time.Duration, cs ...snapshot.Container) {
		s.alertsFrom(&snapshot.Snapshot{Host: "homeserver", TakenAt: at.Add(after), Containers: cs})
	}
	up := box("jellyfin", "running", "healthy", "Up 1 hour (healthy)")
	crashed := box("jellyfin", "exited", "exited", "Exited (1) 1 minute ago")
	old := box("leftover", "exited", "exited", "Exited (1) 3 weeks ago")

	report(0, up, old)
	report(time.Minute, crashed, old)
	report(2*time.Minute, up, old) // a restart: nothing to tell
	report(3*time.Minute, crashed, old)
	if got := titles(s); len(got) != 0 {
		t.Fatalf("told too soon: %v", got)
	}
	report(8*time.Minute, crashed, old)
	report(13*time.Minute, crashed, old)
	if got := titles(s); !slices.Equal(got, []string{"jellyfin has stopped"}) {
		t.Fatalf("want one notice, got %v", got)
	}
	// Up and down again within the day isn't told again; days later it is.
	report(20*time.Minute, up)
	report(30*time.Minute, crashed)
	report(40*time.Minute, crashed)
	if got := titles(s); len(got) != 1 {
		t.Fatalf("told twice in a day: %v", got)
	}
	report(50*time.Minute, up)
	report(80*time.Hour, up)
	report(81*time.Hour, crashed)
	report(82*time.Hour, crashed)
	if got := titles(s); len(got) != 2 {
		t.Fatalf("not told again days later: %v", got)
	}
}

func TestAlertsLeaveAloneWhatWasMeant(t *testing.T) {
	s, _ := newTestServer(t)
	at := time.Now()
	report := func(after time.Duration, snap snapshot.Snapshot) {
		snap.TakenAt = at.Add(after)
		s.alertsFrom(&snap)
	}
	up := snapshot.Snapshot{Containers: []snapshot.Container{box("a", "running", "running", "Up"), box("b", "running", "running", "Up"), box("c", "running", "running", "Up"), box("a.database", "running", "running", "Up")},
		Apps: []snapshot.App{{ID: "c"}}}
	report(0, up)
	s.notices.stoppedOnPurpose("a")
	down := snapshot.Snapshot{Containers: []snapshot.Container{box("a", "exited", "exited", "Exited (137) 1 minute ago"), box("a.database", "exited", "exited", "Stopped"), box("b", "exited", "exited", "Exited (0) 1 minute ago")}}
	report(5*time.Minute, down)
	report(10*time.Minute, down)
	if got := titles(s); len(got) != 0 {
		t.Fatalf("a stopped from the panel, b finished, c removed; told %v", got)
	}
	// Docker not answering isn't every app stopping.
	report(15*time.Minute, up)
	unread := snapshot.Snapshot{Errors: []string{"containers: no answer"}, Apps: up.Apps}
	report(20*time.Minute, unread)
	report(25*time.Minute, unread)
	if got := titles(s); len(got) != 0 {
		t.Fatalf("told %v", got)
	}
	// Under Podman a stopped app's container is gone while its record stays.
	gone := snapshot.Snapshot{Apps: up.Apps}
	report(30*time.Minute, gone)
	report(35*time.Minute, gone)
	if got := titles(s); !slices.Equal(got, []string{"c has stopped"}) {
		t.Fatalf("got %v", got)
	}
}

func TestInfectedNoticeNamesTheFile(t *testing.T) {
	s, _ := newTestServer(t)
	at := time.Now()
	snap := snapshot.Snapshot{TakenAt: at, Security: &snapshot.Security{ClamAV: &snapshot.ClamAV{At: at, Infected: 3, Found: []string{"/srv/media/a\tb/eicar.com", "/srv/x"}}}}
	s.alertsFrom(&snap)
	list := s.notices.view().List
	if len(list) != 1 || !strings.HasSuffix(list[0].Title, "found 3 infected files") || !strings.HasPrefix(list[0].Text, "/srv/media/a b/eicar.com and 2 others. Nothing was deleted. Scanned ") {
		t.Fatalf("got %+v", list)
	}
	one := snapshot.ClamAV{Infected: 1, Found: []string{"/srv/x"}}
	if got := infectedText(&one); got != "/srv/x. Nothing was deleted. " {
		t.Errorf("got %q", got)
	}
	// No file is named when clamscan's list was cut short.
	if got := infectedText(&snapshot.ClamAV{Infected: 1}); got != "Nothing was deleted. " {
		t.Errorf("got %q", got)
	}
}

func TestAlertsServer(t *testing.T) {
	s, h := newTestServer(t)
	at := time.Now()
	snap := snapshot.Snapshot{TakenAt: at,
		Backups:  snapshot.Backups{LastRun: &snapshot.BackupRun{End: at.Add(-time.Hour), Summary: "FAILED: tar 2"}},
		Security: &snapshot.Security{ClamAV: &snapshot.ClamAV{At: at.Add(-2 * time.Hour), Infected: 2}, Firewall: []snapshot.FirewallCheck{{Chain: "INPUT"}, {Chain: "DOCKER-USER", OK: true}}},
		Disk:     &snapshot.Disk{Mount: "/srv", TotalBytes: 1000e9, FreeBytes: 50e9},
		Storage: &storage.Result{Roots: []storage.Root{{Path: "/srv/media", Label: "Media", DiskSize: 1000e9, DiskFree: 50e9},
			{Path: "/srv/apps", Label: "Apps", DiskSize: 1000e9, DiskFree: 50e9}, {Path: "/", Label: "System", DiskSize: 100e9, DiskFree: 60e9}}},
	}
	s.alertsFrom(&snap)
	s.alertsFrom(&snap)
	if got := titles(s); len(got) != 4 {
		t.Fatalf("want a backup, a scan, a rule and one disk, each once: %v", got)
	}
	// The next failed backup is news again.
	snap.Backups.LastRun = &snapshot.BackupRun{End: at.Add(time.Hour)}
	s.alertsFrom(&snap)
	if got := titles(s); len(got) != 5 {
		t.Fatalf("got %v", got)
	}
	// A kind turned off is neither listed nor posted.
	if w := do(h, "PUT", "/api/notices/kinds", `{"off":["backup"]}`, actor); w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	snap.Backups.LastRun = &snapshot.BackupRun{End: at.Add(2 * time.Hour)}
	s.alertsFrom(&snap)
	if got := titles(s); len(got) != 5 {
		t.Fatalf("a kind turned off was told: %v", got)
	}
	if w := do(h, "PUT", "/api/notices/kinds", `{"off":["nonsense"]}`, actor); w.Code != http.StatusBadRequest {
		t.Errorf("an unknown kind: %d", w.Code)
	}
}

func TestAlertsSilence(t *testing.T) {
	s, _ := newTestServer(t)
	now := time.Now()
	due := now.Add(-3 * time.Hour)
	if err := s.store.SaveSnapshot(snapshot.Snapshot{TakenAt: now.Add(-4 * time.Hour), Backups: snapshot.Backups{NextRun: &due}}); err != nil {
		t.Fatal(err)
	}
	s.power.opt.Split = false // one machine: silence is never sleep
	s.alertSilence(now)
	if got := titles(s); len(got) != 0 {
		t.Fatalf("a gateway that just started can't know: %v", got)
	}
	s.started = now.Add(-time.Hour)
	s.alertSilence(now)
	if got := titles(s); !slices.Equal(got, []string{"The backup of " + s.serverName() + " didn't run"}) {
		t.Fatalf("got %v", got)
	}
	s.alertSilence(now.Add(10 * time.Minute))
	s.alertSilence(now.Add(16 * time.Minute))
	s.alertSilence(now.Add(17 * time.Minute))
	if got := titles(s); len(got) != 2 || got[0] != s.serverName()+" has stopped reporting" {
		t.Fatalf("got %v", got)
	}
}
