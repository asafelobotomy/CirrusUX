package gateway

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/assistant"
	"cirrusux/internal/snapshot"
)

func TestJobEndsAreLogged(t *testing.T) {
	s, h := newTestServer(t)
	start := func(action, label string) string {
		c := &Command{ActionReq: ActionReq{Action: action}, Label: label, Who: "ana"}
		s.queue.Add(c)
		s.queue.Next(t.Context())
		agentSays(h, c.ID, `"ok":true`)
		return c.ID
	}
	good, bad := start("app_install", "Installing"), start("app_update", "Updating")
	start("backup_run", "Backup")
	start("av_run", "Scan")
	report := func(snap snapshot.Snapshot) {
		snap.TakenAt = time.Now()
		b, _ := json.Marshal(snap)
		if w := do(h, "POST", "/agent/snapshot", string(b), map[string]string{"Authorization": "Bearer " + token}); w.Code/100 != 2 {
			t.Fatalf("report: %d %s", w.Code, w.Body)
		}
	}
	old := time.Now().Add(-time.Hour)
	report(snapshot.Snapshot{Jobs: []snapshot.Job{{ID: good, State: "running"}}, Backups: snapshot.Backups{LastRun: &snapshot.BackupRun{End: old, OK: true}},
		Security: &snapshot.Security{ClamAV: &snapshot.ClamAV{At: old}}})
	if got := whats(s); got != "Scan: \nBackup: \nUpdating: \nInstalling: " {
		t.Errorf("before they end:\n%s", got)
	}
	now := time.Now().Add(time.Second)
	for range 2 {
		report(snapshot.Snapshot{Jobs: []snapshot.Job{{ID: good, State: "done"}, {ID: bad, State: "failed", Error: "no room"}},
			Backups:  snapshot.Backups{LastRun: &snapshot.BackupRun{End: now, Summary: "disk full"}},
			Security: &snapshot.Security{ClamAV: &snapshot.ClamAV{At: now, Infected: 2}}})
	}
	if got := whats(s); got != "Scan: finished, 2 infected files found\nBackup: failed: disk full\nUpdating: failed: no room\nInstalling: finished" {
		t.Errorf("ended:\n%s", got)
	}
}

func TestSuggestedActionsSaySo(t *testing.T) {
	s, h := newTestServer(t)
	_ = s.store.SaveSnapshot(awakeSnap())
	do(h, "POST", "/api/actions?suggested=1", `{"action":"allow_sleep"}`, actor)
	c := s.queue.Next(t.Context())
	agentSays(h, c.ID, `"ok":true`)
	if got := whats(s); !strings.Contains(got, "(suggested by the assistant)") {
		t.Error(got)
	}
}

// Half a line, as a power cut leaves it, doesn't take the next with it.
func TestAuditAfterHalfALine(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "audit.jsonl"), []byte(`{"what":"one"}`+"\n"+`{"what":"tw`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _ := OpenStore(dir)
	_ = s.Audit(AuditEntry{What: "three"})
	s, _ = OpenStore(dir)
	if a := s.RecentAudit(9); len(a) != 2 || a[0].What != "three" {
		t.Errorf("read back: %+v", a)
	}
}

// A key typed for an action isn't in the file of unfinished ones.
func TestQueueFileHoldsNoKeys(t *testing.T) {
	s, _ := newTestServer(t)
	s.queue.Add(&Command{ActionReq: ActionReq{Action: "backup_check", Args: map[string]string{"file": "a"}, secret: "AGE-hush"}, Label: "Checking"})
	b, err := os.ReadFile(filepath.Join(s.store.dir, "queue.json"))
	if err != nil || !strings.Contains(string(b), "Checking") || strings.Contains(string(b), "hush") {
		t.Errorf("queue.json: %v %s", err, b)
	}
}

func TestModelUse(t *testing.T) {
	s, h := newTestServer(t)
	conn := ModelConn{Name: "Lab"}
	for range modelUseKeep + 1 {
		s.modelUse.list = append(s.modelUse.list, ModelUse{Via: "chat"})
	}
	s.noteModelUse("ask", "small", conn, time.Now(), assistant.Reply{TokensIn: 7, Text: "the answer"}, errors.New("broke"))
	w := do(h, "GET", "/api/model-use", "", owner)
	var list []ModelUse
	_ = json.Unmarshal(w.Body.Bytes(), &list)
	if last := list[len(list)-1]; len(list) != modelUseKeep || last.Via != "ask" || last.TokensIn != 7 || last.Error == "" || strings.Contains(w.Body.String(), "the answer") {
		t.Errorf("%d kept, the last: %+v", len(list), last)
	}
}
