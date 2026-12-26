package gateway

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppCommandsAreKeptInFull(t *testing.T) {
	cfg := testConfig()
	cfg.Changelog = filepath.Join(t.TempDir(), "CHANGELOG.md")
	if err := os.WriteFile(cfg.Changelog, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s, h := newTestServerWith(t, cfg)
	app := MCPApp{Name: "Desk", Owner: "ana"}
	id := s.logCommand(app, "alice", ": "+strings.Repeat("x", 400)+"\nrm -r /srv/x TOKEN=abc", "in PASSWORD=abc")
	e := s.store.RecentAudit(1)[0]
	if !strings.HasPrefix(e.What, "Ran a command as alice (by the app Desk, the first 300 of 430 characters, with 15 bytes of input): : xxx") || e.Result != noEnd || !e.Full {
		t.Errorf("before it ends: %+v", e)
	}
	w := do(h, "GET", "/api/changelog/"+id, "", owner)
	var c fullCommand
	_ = json.Unmarshal(w.Body.Bytes(), &c)
	if w.Code != 200 || !strings.HasSuffix(c.Command, "x\nrm -r /srv/x TOKEN=[secret]") || c.Input != "in PASSWORD=[secret]" {
		t.Errorf("in full: %d %s", w.Code, w.Body)
	}
	if st, err := os.Stat(s.commandFile(id)); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("its file: %v %v", st, err)
	}
	for _, bad := range []string{"0123456789abcdef", "..%2Fmcp"} {
		if w := do(h, "GET", "/api/changelog/"+bad, "", owner); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
	s.logCommandEnd(id, app, errors.New("exit code 7"))
	short := s.logCommand(app, "alice", "id", "")
	s.logCommandEnd(short, app, notStarted{errors.New("no key")})

	next, _ := restarted(t, s) // the ends are read back too
	for _, s := range []*Server{s, next} {
		a := s.store.RecentAudit(5)
		if len(a) != 2 || a[1].Result != "exit code 7" || a[0].Result != "didn't start: no key" || a[0].Full || a[0].What != "Ran a command as alice (by the app Desk): id" {
			t.Errorf("ended: %+v", a)
		}
	}
	if b, _ := os.ReadFile(cfg.Changelog); strings.Count(string(b), "\n") != 4 || !strings.Contains(string(b), "The command (by the app Desk) ended: exit code 7") {
		t.Errorf("the changelog file:\n%s", b)
	}
}

// An entry's end may be in the file after the one that was archived.
func TestAuditSurvivesArchiving(t *testing.T) {
	dir := t.TempDir()
	s, _ := OpenStore(dir)
	_ = s.Audit(AuditEntry{ID: "a", What: "one"})
	_ = os.Rename(filepath.Join(dir, "audit.jsonl"), filepath.Join(dir, "audit-20261101-000000.jsonl"))
	_ = s.EndAudit("a", "exit code 0")
	_ = s.Audit(AuditEntry{What: "two"})
	s, _ = OpenStore(dir)
	if a := s.RecentAudit(9); len(a) != 2 || a[1].What != "one" || a[1].Result != "exit code 0" {
		t.Errorf("read back: %+v", a)
	}
}
