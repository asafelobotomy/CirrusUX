package gateway

import (
	"testing"
)

// A deleted repository's secrets, webhooks, settings, copy address and
// tokens wait with it: a new repository of its name has none of them, and
// restoring the old one brings them back.
func TestWhatIsKeptWaitsWithADeletedRepository(t *testing.T) {
	s, h, _ := buildServer(t, testPipeline)
	if _, err := s.secrets.set("notes", "API_KEY", "a secret value"); err != nil {
		t.Fatal(err)
	}
	if err := s.webhooks.add("notes", "https://hooks.example.net/in", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.buildSettings.set("notes", BuildSettings{Require: true}); err != nil {
		t.Fatal(err)
	}
	s.mirror.mu.Lock()
	s.mirror.f.Repos = map[string]MirrorRepo{"notes": {URL: "https://git.example.net/me/notes"}}
	s.mirror.mu.Unlock()
	if _, _, err := s.gitTokens.Create("owner@example.com", "old", "read-write", "notes", 0); err != nil {
		t.Fatal(err)
	}
	has := func(name string) (n int) {
		n += len(s.secrets.list(name))
		if s.webhooks.has(name) {
			n++
		}
		if s.buildSettings.get(name).Require {
			n++
		}
		s.mirror.mu.Lock()
		if _, ok := s.mirror.f.Repos[name]; ok {
			n++
		}
		s.mirror.mu.Unlock()
		for _, tok := range s.gitTokens.List("owner@example.com") {
			if tok.Repo == name {
				n++
			}
		}
		return n
	}
	if has("notes") != 5 {
		t.Fatalf("the test's own setting up: %d of 5 kept", has("notes"))
	}

	_, del := postGit(t, h, ActionReq{Action: "git_delete", Args: map[string]string{"name": "notes"}})
	if del.State != "done" || del.Undo == nil {
		t.Fatalf("delete: %+v", del)
	}
	if has("notes") != 0 {
		t.Errorf("%d things are still kept under the name of a deleted repository", has("notes"))
	}
	if _, c := postGit(t, h, ActionReq{Action: "git_create", Args: map[string]string{"name": "notes"}}); c.State != "done" {
		t.Fatalf("create: %+v", c)
	}
	if has("notes") != 0 {
		t.Fatalf("a new repository got %d things of the deleted one", has("notes"))
	}
	// The new one moves out of the way, and the old one comes back whole.
	if _, c := postGit(t, h, ActionReq{Action: "git_rename", Args: map[string]string{"name": "notes", "to": "notes2"}}); c.State != "done" {
		t.Fatalf("rename: %+v", c)
	}
	if _, c := postGit(t, h, ActionReq{Action: "git_restore", Args: del.Undo.Args}); c.State != "done" {
		t.Fatalf("restore: %+v", c)
	}
	if has("notes") != 5 {
		t.Errorf("restored with %d of 5 things", has("notes"))
	}
	if has("notes2") != 0 {
		t.Errorf("the new repository has %d things of the restored one", has("notes2"))
	}

	// Deleted for good: nothing waits any more.
	_, del = postGit(t, h, ActionReq{Action: "git_delete", Args: map[string]string{"name": "notes"}})
	if del.State != "done" {
		t.Fatalf("second delete: %+v", del)
	}
	if len(s.waitingNames()) != 1 {
		t.Fatalf("waiting: %v", s.waitingNames())
	}
	args := map[string]string{"trash": del.Undo.Args["trash"], "confirm": "notes"}
	if _, c := postGit(t, h, ActionReq{Action: "git_purge", Args: args}); c.State != "done" {
		t.Fatalf("purge: %+v", c)
	}
	if left := s.waitingNames(); len(left) != 0 {
		t.Errorf("still kept after the repository went for good: %v", left)
	}
}

// What waits for a deleted repository goes when the trash is emptied by age.
func TestWhatWaitsGoesWithAnEmptiedTrash(t *testing.T) {
	s, h, _ := buildServer(t, testPipeline)
	if _, err := s.secrets.set("notes", "API_KEY", "a secret value"); err != nil {
		t.Fatal(err)
	}
	_, del := postGit(t, h, ActionReq{Action: "git_delete", Args: map[string]string{"name": "notes"}})
	if del.State != "done" {
		t.Fatalf("delete: %+v", del)
	}
	s.repoSweep()
	if len(s.waitingNames()) != 1 {
		t.Fatalf("a sweep took what a deleted repository still waits for: %v", s.waitingNames())
	}
	if err := s.git.Purge(t.Context(), del.Undo.Args["trash"], "notes"); err != nil {
		t.Fatal(err)
	}
	s.repoSweep()
	if left := s.waitingNames(); len(left) != 0 {
		t.Errorf("left after the sweep: %v", left)
	}
}
