package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/build"
)

// finishedBuild starts a build of notes and has the agent report it
// passed, with a log, kept files and a signed record beside it.
func keptBuild(t *testing.T, s *Server, h http.Handler) BuildRun {
	t.Helper()
	w := do(h, "POST", "/api/git/repos/notes/builds", `{"ref":"main"}`, actor)
	var run BuildRun
	json.Unmarshal(w.Body.Bytes(), &run)
	if w.Code != http.StatusAccepted {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	if _, err := s.builds.appendLog(run.ID, 0, []byte("secret words of notes")); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	_, err := s.builds.update(run.ID, func(b *BuildRun) error {
		b.State, b.Finished = build.Passed, &now
		b.Artifacts, b.ArtifactsReady, b.Record = &build.Artifacts{Files: 1}, true, true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{s.builds.artifactsPath(run.ID), s.builds.recordPath(run.ID), s.builds.recordPath(run.ID) + ".sig"} {
		writeFile(t, p, "kept")
	}
	return run
}

// buildRoutes is every way the panel reads a build by its id.
func buildRoutes(id string) []string {
	base := "/api/git/builds/" + id
	return []string{base, base + "/log", base + "/artifacts", base + "/record", base + "/record/sig"}
}

func buildsListed(t *testing.T, h http.Handler, path string) []BuildRun {
	t.Helper()
	var list []BuildRun
	getJSON(t, h, path, &list)
	return list
}

func TestBuildsFollowRename(t *testing.T) {
	s, h, _ := buildServer(t, testPipeline)
	run := keptBuild(t, s, h)
	if _, c := postGit(t, h, ActionReq{Action: "git_rename", Args: map[string]string{"name": "notes", "to": "diary"}}); c.State != "done" {
		t.Fatalf("rename: %+v", c)
	}
	if list := buildsListed(t, h, "/api/git/repos/diary/builds"); len(list) != 1 || list[0].ID != run.ID || list[0].Repo != "diary" {
		t.Fatalf("the builds didn't follow the rename: %+v", list)
	}
	if list := buildsListed(t, h, "/api/git/builds"); len(list) != 1 || list[0].Repo != "diary" {
		t.Errorf("every repository's builds: %+v", list)
	}
	for _, p := range buildRoutes(run.ID) {
		if w := do(h, "GET", p, "", actor); w.Code != http.StatusOK {
			t.Errorf("%s after the rename: %d %s", p, w.Code, w.Body)
		}
	}
	// The old name is no repository: its builds route says so.
	if w := do(h, "GET", "/api/git/repos/notes/builds", "", actor); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "CG-301") {
		t.Errorf("builds of a name that is gone: %d %s", w.Code, w.Body)
	}
	// A restart reads the new name from the build's file.
	if got, ok := openBuilds(s.builds.dir).runs[run.ID]; !ok || got.Repo != "diary" {
		t.Errorf("after a restart: %+v", got)
	}
	// A new repository under the old name has none of them.
	if _, c := postGit(t, h, ActionReq{Action: "git_create", Args: map[string]string{"name": "notes"}}); c.State != "done" {
		t.Fatalf("create: %+v", c)
	}
	if list := buildsListed(t, h, "/api/git/repos/notes/builds"); len(list) != 0 {
		t.Errorf("a new repository has another one's builds: %+v", list)
	}
	if list := buildsListed(t, h, "/api/git/repos/diary/builds"); len(list) != 1 {
		t.Errorf("the renamed repository lost its builds: %+v", list)
	}
}

func TestBuildsOfDeletedRepository(t *testing.T) {
	s, h, _ := buildServer(t, testPipeline)
	run := keptBuild(t, s, h)
	_, del := postGit(t, h, ActionReq{Action: "git_delete", Args: map[string]string{"name": "notes"}})
	if del.State != "done" || del.Undo == nil {
		t.Fatalf("delete: %+v", del)
	}
	gone := func(when string) {
		t.Helper()
		for _, p := range buildRoutes(run.ID) {
			if w := do(h, "GET", p, "", actor); w.Code != http.StatusNotFound {
				t.Errorf("%s %s: %d %s", p, when, w.Code, w.Body)
			}
		}
		for _, p := range []string{"/cancel", "/again"} {
			if w := do(h, "POST", "/api/git/builds/"+run.ID+p, "", actor); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "CG-601") {
				t.Errorf("%s %s: %d %s", p, when, w.Code, w.Body)
			}
		}
		if list := buildsListed(t, h, "/api/git/builds"); len(list) != 0 {
			t.Errorf("every repository's builds %s: %+v", when, list)
		}
	}
	gone("while the repository is deleted")
	if w := do(h, "GET", "/api/git/repos/notes/builds", "", actor); w.Code != http.StatusNotFound {
		t.Errorf("builds of a deleted repository: %d %s", w.Code, w.Body)
	}

	// A new repository takes the name: the old builds aren't its own.
	if _, c := postGit(t, h, ActionReq{Action: "git_create", Args: map[string]string{"name": "notes"}}); c.State != "done" {
		t.Fatalf("create: %+v", c)
	}
	if list := buildsListed(t, h, "/api/git/repos/notes/builds"); len(list) != 0 {
		t.Fatalf("a new repository has the deleted one's builds: %+v", list)
	}
	gone("under a new repository of that name")
	secret, _, err := s.gitTokens.Create("owner@example.com", "new", "read", "notes", 0)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.SetBasicAuth("x", secret)
	tok := map[string]string{"Authorization": r.Header.Get("Authorization")}
	if w := do(h, "GET", "/git/notes/builds/"+run.ID, "", tok); w.Code != http.StatusNotFound {
		t.Errorf("a token of the new repository read the old build: %d %s", w.Code, w.Body)
	}

	// The new one makes way, and the old one comes back with its builds.
	if _, c := postGit(t, h, ActionReq{Action: "git_rename", Args: map[string]string{"name": "notes", "to": "other"}}); c.State != "done" {
		t.Fatalf("rename: %+v", c)
	}
	if _, c := postGit(t, h, *del.Undo); c.State != "done" {
		t.Fatalf("restore: %+v", c)
	}
	if list := buildsListed(t, h, "/api/git/repos/notes/builds"); len(list) != 1 || list[0].ID != run.ID || list[0].Repo != "notes" {
		t.Fatalf("restored without its builds: %+v", list)
	}
	for _, p := range buildRoutes(run.ID) {
		if w := do(h, "GET", p, "", actor); w.Code != http.StatusOK {
			t.Errorf("%s after the restore: %d %s", p, w.Code, w.Body)
		}
	}
	if list := buildsListed(t, h, "/api/git/repos/other/builds"); len(list) != 0 {
		t.Errorf("the other repository's builds: %+v", list)
	}
}

func TestBuildsGoWithPurge(t *testing.T) {
	s, h, _ := buildServer(t, testPipeline)
	run := keptBuild(t, s, h)
	_, del := postGit(t, h, ActionReq{Action: "git_delete", Args: map[string]string{"name": "notes"}})
	if del.State != "done" {
		t.Fatalf("delete: %+v", del)
	}
	if _, err := os.Stat(s.builds.logPath(run.ID)); err != nil {
		t.Fatalf("a deleted repository's build log is kept for a restore: %v", err)
	}
	trash := del.Undo.Args["trash"]
	if _, c := postGit(t, h, ActionReq{Action: "git_purge", Args: map[string]string{"trash": trash, "confirm": "notes"}}); c.State != "done" {
		t.Fatalf("delete for good: %+v", c)
	}
	if _, ok := s.builds.peek(run.ID); ok {
		t.Error("the build outlived its repository")
	}
	for _, p := range []string{s.builds.dir + "/" + run.ID + ".json", s.builds.logPath(run.ID), s.builds.artifactsPath(run.ID),
		s.builds.recordPath(run.ID), s.builds.recordPath(run.ID) + ".sig"} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s is still there", p)
		}
	}
}

// Emptying Deleted repositories takes the builds of what it deletes, and
// leaves those of a repository deleted too recently.
func TestBuildsGoWithEmptiedTrash(t *testing.T) {
	s, h, _ := buildServer(t, testPipeline)
	run := keptBuild(t, s, h)
	s.builds.rename("notes", trashBuilds("notes-20200101T000000Z"))
	kept := &BuildRun{ID: "00000000000000aa", Repo: "notes", State: build.Passed, Created: time.Now()}
	if err := s.builds.add(kept); err != nil {
		t.Fatal(err)
	}
	_, del := postGit(t, h, ActionReq{Action: "git_delete", Args: map[string]string{"name": "notes"}})
	if del.State != "done" {
		t.Fatalf("delete: %+v", del)
	}
	if _, c := postGit(t, h, ActionReq{Action: "git_trash_empty", Args: map[string]string{"days": "30", "confirm": "empty"}}); c.State != "done" {
		t.Fatalf("empty: %+v", c)
	}
	if _, ok := s.builds.peek(run.ID); ok {
		t.Error("a build of a repository that is gone for good is kept")
	}
	if b, ok := s.builds.peek(kept.ID); !ok || b.Repo != trashBuilds(del.Undo.Args["trash"]) {
		t.Errorf("a build of a repository still in Deleted repositories: %+v %v", b, ok)
	}
}

// Builds left under a name by a version that didn't move them belong to
// no repository: no route serves them, and a new repository clears them.
func TestBuildsLeftBehindAreHidden(t *testing.T) {
	s, h, _ := buildServer(t, testPipeline)
	old := &BuildRun{ID: "00000000000000bb", Repo: "gone", State: build.Passed, Created: time.Now(), Commit: strings.Repeat("a", 40)}
	if err := s.builds.add(old); err != nil {
		t.Fatal(err)
	}
	if w := do(h, "GET", "/api/git/builds/"+old.ID, "", actor); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "CG-601") {
		t.Errorf("a build of no repository: %d %s", w.Code, w.Body)
	}
	if w := do(h, "GET", "/api/git/repos/gone/builds", "", actor); w.Code != http.StatusNotFound {
		t.Errorf("builds of no repository: %d %s", w.Code, w.Body)
	}
	if _, c := postGit(t, h, ActionReq{Action: "git_create", Args: map[string]string{"name": "gone"}}); c.State != "done" {
		t.Fatalf("create: %+v", c)
	}
	if list := buildsListed(t, h, "/api/git/repos/gone/builds"); len(list) != 0 {
		t.Errorf("a new repository has builds: %+v", list)
	}
}
