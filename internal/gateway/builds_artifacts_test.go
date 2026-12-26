package gateway

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/build"
)

// finishedBuild starts a build of notes and has the agent report it over,
// having kept files.
func finishedBuild(t *testing.T, h http.Handler, kept *build.Artifacts) BuildRun {
	t.Helper()
	w := do(h, "POST", "/api/git/repos/notes/builds", `{"ref":"main"}`, actor)
	if w.Code != http.StatusAccepted {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	var run BuildRun
	json.Unmarshal(w.Body.Bytes(), &run)
	now := time.Now()
	st := build.Status{Job: run.ID, State: build.Passed, Started: now, Finished: &now, Artifacts: kept,
		Steps: []build.StepStatus{{Name: "test", Image: "golang:1.25", State: build.Passed}}}
	b, _ := json.Marshal(map[string]any{"status": st, "from": -1})
	if w := do(h, "POST", "/agent/builds/"+run.ID+"/progress", string(b), agentHdr); w.Code != 200 {
		t.Fatalf("progress: %d %s", w.Code, w.Body)
	}
	return run
}

func TestBuildArtifacts(t *testing.T) {
	s, h, _ := buildServer(t, "artifacts:\n  - dist\n"+testPipeline)
	run := finishedBuild(t, h, &build.Artifacts{Files: 2, Bytes: 9})
	files := "/api/git/builds/" + run.ID + "/artifacts"
	upload := "/agent/builds/" + run.ID + "/artifacts"

	if w := do(h, "GET", files, "", owner); w.Code != http.StatusNotFound {
		t.Errorf("download before the agent sent them: %d", w.Code)
	}
	if w := do(h, "POST", upload, "the pack", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("upload without the agent's token: %d", w.Code)
	}
	if w := do(h, "POST", upload, "the pack", agentHdr); w.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", w.Code, w.Body)
	}
	if w := do(h, "POST", upload, "another", agentHdr); w.Code != http.StatusConflict {
		t.Errorf("a second upload: %d", w.Code)
	}
	var got BuildRun
	getJSON(t, h, "/api/git/builds/"+run.ID, &got)
	if !got.ArtifactsReady || got.Artifacts == nil || got.Artifacts.Files != 2 || got.Artifacts.Bytes != 8 {
		t.Fatalf("after upload: %+v %+v", got, got.Artifacts)
	}
	w := do(h, "GET", files, "", owner)
	if w.Code != 200 || w.Body.String() != "the pack" || !strings.Contains(w.Header().Get("Content-Disposition"), "notes-main-") {
		t.Fatalf("download: %d %q %v", w.Code, w.Body, w.Header())
	}

	// A build that kept nothing takes no upload.
	plain := finishedBuild(t, h, nil)
	if w := do(h, "POST", "/agent/builds/"+plain.ID+"/artifacts", "x", agentHdr); w.Code != http.StatusConflict {
		t.Errorf("upload to a build without files: %d", w.Code)
	}

	// Only the newest builds keep their files.
	for range keepArtifacts {
		r := finishedBuild(t, h, &build.Artifacts{Files: 1, Bytes: 1})
		if w := do(h, "POST", "/agent/builds/"+r.ID+"/artifacts", "x", agentHdr); w.Code != http.StatusOK {
			t.Fatalf("upload: %d", w.Code)
		}
	}
	if w := do(h, "GET", files, "", owner); w.Code != http.StatusNotFound {
		t.Errorf("the oldest build's files are still there: %d", w.Code)
	}
	if _, err := os.Stat(s.builds.artifactsPath(run.ID)); !os.IsNotExist(err) {
		t.Errorf("the oldest pack is still on disk: %v", err)
	}
}

func TestBuildOtherPipeline(t *testing.T) {
	_, h, _ := buildServer(t, testPipeline)
	// No release pipeline in the repository yet.
	w := do(h, "POST", "/api/git/repos/notes/builds", `{"ref":"main","pipeline":"release"}`, actor)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), ".cirrus/release.yml") {
		t.Fatalf("a missing pipeline: %d %s", w.Code, w.Body)
	}
	for _, bad := range []string{"../build", "a/b", "Release", ".hidden"} {
		body, _ := json.Marshal(map[string]string{"ref": "main", "pipeline": bad})
		if w := do(h, "POST", "/api/git/repos/notes/builds", string(body), actor); w.Code != http.StatusBadRequest {
			t.Errorf("pipeline %q: %d", bad, w.Code)
		}
	}
	w = do(h, "POST", "/api/git/repos/notes/builds", `{"ref":"main","pipeline":"build"}`, actor)
	var run BuildRun
	json.Unmarshal(w.Body.Bytes(), &run)
	if w.Code != http.StatusAccepted || run.File != "" {
		t.Fatalf("the default pipeline by name: %d %+v", w.Code, run)
	}
}
