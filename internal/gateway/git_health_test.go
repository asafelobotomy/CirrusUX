package gateway

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// seedCommit gives an empty repository one commit.
func seedCommit(t *testing.T, s *Server, repo string) {
	t.Helper()
	work := t.TempDir()
	runGit(t, work, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(work, "a.txt"), "one\n")
	runGit(t, work, "add", "-A")
	runGit(t, work, "commit", "-q", "-m", "first")
	runGit(t, work, "push", "-q", filepath.Join(s.cfg.GitDir, repo+".git"), "main")
}

// losePacks removes a repository's packed objects, as a disk fault would.
func losePacks(t *testing.T, s *Server, repo string) {
	t.Helper()
	packs, _ := filepath.Glob(filepath.Join(s.cfg.GitDir, repo+".git", "objects", "pack", "*.pack"))
	if len(packs) == 0 {
		t.Fatal("no packs to lose")
	}
	for _, p := range packs {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGitCheckAction(t *testing.T) {
	s, h := newGitServer(t)
	if err := s.git.Create(t.Context(), "notes", ""); err != nil {
		t.Fatal(err)
	}
	code, c := postGit(t, h, ActionReq{Action: "git_check", Args: map[string]string{"name": "notes"}})
	if code != http.StatusAccepted || c.State != "done" || len(c.Output) != 1 || !strings.Contains(c.Output[0], "No damage found") || c.Undo != nil {
		t.Fatalf("a sound repository: %d %+v", code, c)
	}
	if e := lastAudit(s); e.What != "Checked the health of notes" {
		t.Errorf("Activity: %+v", e)
	}
	w := do(h, "GET", "/api/git/repos", "", actor)
	if !strings.Contains(w.Body.String(), `"health":{"checked":`) || !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Errorf("the list doesn't say: %s", w.Body.String())
	}
	if code, c := postGit(t, h, ActionReq{Action: "git_check", Args: map[string]string{"name": "Not A Name"}}); code != http.StatusBadRequest {
		t.Errorf("a bad name: %d %+v", code, c)
	}
}

func TestHealthDue(t *testing.T) {
	s, h := newGitServer(t, func(c *Config) { c.GitCheckDays = 7 })
	ctx := t.Context()
	for _, name := range []string{"fine", "hurt"} {
		if err := s.git.Create(ctx, name, ""); err != nil {
			t.Fatal(err)
		}
	}
	seedCommit(t, s, "hurt")
	now := time.Now()
	s.healthDue(ctx, now)
	for _, name := range []string{"fine", "hurt"} {
		if v := s.git.ReadHealth(name); v == nil || !v.OK {
			t.Fatalf("%s after the first round: %+v", name, v)
		}
	}
	first := s.git.ReadHealth("fine").Checked

	// Nothing is due the day after.
	losePacks(t, s, "hurt")
	s.healthDue(ctx, now.Add(24*time.Hour))
	if v := s.git.ReadHealth("hurt"); !v.OK {
		t.Error("checked again before it was due")
	}
	// A week on, both are, and the damage is found and written down.
	s.healthDue(ctx, now.Add(8*24*time.Hour))
	if v := s.git.ReadHealth("hurt"); v.OK || len(v.Problems) == 0 {
		t.Errorf("the damage wasn't found: %+v", v)
	}
	if v := s.git.ReadHealth("fine"); !v.OK || !v.Checked.After(first) {
		t.Errorf("fine wasn't checked again: %+v", v)
	}
	// One damaged repository doesn't take the list away.
	if w := do(h, "GET", "/api/git/repos", "", actor); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"unreadable":true`) || !strings.Contains(w.Body.String(), `"name":"fine"`) {
		t.Errorf("the list with a damaged repository: %d %s", w.Code, w.Body.String())
	}
	// Nor its own page: it opens, marked, with what the check said.
	if w := do(h, "GET", "/api/git/repos/hurt", "", actor); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"unreadable":true`) || !strings.Contains(w.Body.String(), `"problems"`) {
		t.Errorf("the page of a damaged repository: %d %s", w.Code, w.Body.String())
	}
	if e := lastAudit(s); e.Who != healthWho || !strings.Contains(e.What, "The health check of hurt found damage") || !strings.Contains(e.What, "CG-315") {
		t.Errorf("Activity: %+v", e)
	}
}

func TestGitTrashEmpty(t *testing.T) {
	s, h := newGitServer(t)
	if err := s.git.Create(t.Context(), "notes", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.git.Delete(t.Context(), "notes"); err != nil {
		t.Fatal(err)
	}
	if code, c := postGit(t, h, ActionReq{Action: "git_trash_empty", Args: map[string]string{"days": "0"}}); code != http.StatusBadRequest {
		t.Errorf("0 days: %d %+v", code, c)
	}
	code, c := postGit(t, h, ActionReq{Action: "git_trash_empty", Args: map[string]string{"days": "30"}})
	if code != http.StatusAccepted || c.State != "done" || len(c.Output) != 1 || c.Output[0] != "Nothing was that old" {
		t.Fatalf("too new to go: %d %+v", code, c)
	}
	if list, _ := s.git.ListTrash(); len(list) != 1 {
		t.Errorf("a new one was deleted: %+v", list)
	}
}
