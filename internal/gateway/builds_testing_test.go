package gateway

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/build"
)

// ended records a build of a commit as over, with its results.
func (p *pushRepo) ended(ref, sha, file, state string, rep *build.ReportResult) string {
	p.t.Helper()
	now := time.Now()
	run := &BuildRun{ID: newBuildID(), Repo: "notes", Ref: ref, Commit: sha, File: file, State: state, Created: now, Updated: now, Reports: rep}
	if build.Finished(state) {
		run.Finished = &now
	}
	if err := p.s.builds.add(run); err != nil {
		p.t.Fatal(err)
	}
	return run.ID
}

func TestDefaultBranchTakesOnlyPassedCommits(t *testing.T) {
	p := newPushRepo(t)
	const on = `{"action":"git_build_settings","args":{"name":"notes","on_push":"no","wake":"no","require":"yes"}}`
	p.action(on)
	// The first push makes the branch: nothing could have been built yet.
	p.push("main", map[string]string{build.File: testPipeline})

	runGit(t, p.work, "checkout", "-q", "-b", "side")
	p.push("side", map[string]string{"a.txt": "a"})
	sha := runGit(t, p.work, "rev-parse", "HEAD")
	refused := func(why string) {
		t.Helper()
		out, ok := tryGit(t, p.work, "push", "origin", "side:main", "side:other")
		if ok || !strings.Contains(out, why) || !strings.Contains(out, "CG-220") {
			t.Fatalf("want a refusal saying %q: %v %s", why, ok, out)
		}
		if refs, _ := p.s.git.Refs(t.Context(), "notes"); refs["refs/heads/main"] == sha || refs["refs/heads/other"] != "" {
			t.Fatal("a refused push was kept")
		}
	}
	refused("push this one to another branch first")
	if got := lastAudit(p.s).What; got != "Pushed to notes: main (refused, CG-220)" {
		t.Errorf("audit %q", got)
	}
	p.ended("side", sha, "", build.Running, nil)
	refused("hasn't finished")
	p.ended("side", sha, "", build.Failed, nil)
	refused("failed")
	// Another pipeline passing doesn't stand in for the tests, nor does a tag's build.
	p.ended("side", sha, "nightly", build.Passed, nil)
	refused("failed")
	p.ended("side", sha, "", build.Passed, nil)
	p.ended("side", sha, "nightly", build.Failed, nil)
	refused("failed")
	p.ended("side", sha, "nightly", build.Passed, nil)
	runGit(t, p.work, "push", "-q", "origin", "side:main")

	// A panel that doesn't know the setting leaves it on; undo turns it off.
	p.setBuildSettings("no", "no")
	if !p.s.buildSettings.get("notes").Require {
		t.Error("saving other build settings switched it off")
	}
	p.action(strings.Replace(on, `"yes"`, `"no"`, 1))
	p.push("main", map[string]string{"b.txt": "b"})
}

func TestNotesPipelineMustHaveBuiltIt(t *testing.T) {
	p := newPushRepo(t)
	p.push("main", map[string]string{build.File: testPipeline})
	sha := runGit(t, p.work, "rev-parse", "HEAD")
	p.ended("main", sha, "nightly", build.Passed, nil)
	if why := p.s.notPassed(t.Context(), "notes", sha); !strings.Contains(why, build.File) {
		t.Errorf("only nightly passed: %q", why)
	}
}

func TestBuildAgainRunsTheSameCommit(t *testing.T) {
	s, h, sha := buildServer(t, testPipeline)
	w := do(h, "POST", "/api/git/repos/notes/builds", `{"ref":"main"}`, actor)
	var first, again BuildRun
	json.Unmarshal(w.Body.Bytes(), &first)
	if w := do(h, "POST", "/api/git/builds/"+first.ID+"/again", "", actor); w.Code != http.StatusConflict {
		t.Errorf("again while it waits: %d", w.Code)
	}
	s.builds.update(first.ID, func(b *BuildRun) error { b.State = build.Failed; return nil })
	w = do(h, "POST", "/api/git/builds/"+first.ID+"/again", "", actor)
	json.Unmarshal(w.Body.Bytes(), &again)
	if w.Code != http.StatusAccepted || again.ID == first.ID || again.Commit != sha || again.Ref != "main" || again.State != build.Queued {
		t.Fatalf("%d %+v", w.Code, again)
	}
	if w := do(h, "POST", "/api/git/builds/0000000000000000/again", "", actor); w.Code != http.StatusNotFound {
		t.Errorf("no such build: %d", w.Code)
	}
	// A repository with a pipeline is offered no starter, only told what it has.
	var has struct {
		build.Starter
		Pipelines []string
	}
	if getJSON(t, h, "/api/git/repos/notes/starter", &has); has.Text != "" || len(has.Pipelines) != 1 || has.Pipelines[0] != "build" {
		t.Errorf("starter of a repository with a pipeline: %+v", has)
	}
	_, bare, _ := buildServer(t, "")
	var st build.Starter
	if getJSON(t, bare, "/api/git/repos/notes/starter", &st); st.Kind != "other" || st.File != build.File || st.Text == "" {
		t.Errorf("starter %+v", st)
	}
}

func TestBuildResultsCompared(t *testing.T) {
	p := newPushRepo(t)
	p.push("main", map[string]string{"a": "a"})
	results := func(covered int, fails ...string) *build.ReportResult {
		r := &build.ReportResult{Tests: &build.TestSummary{Total: 9, Failed: len(fails)}, Coverage: &build.Coverage{Covered: covered, Total: 100}}
		for _, f := range fails {
			r.Tests.Failures = append(r.Tests.Failures, build.TestCase{Suite: "s", Name: f})
		}
		return r
	}
	sha := strings.Repeat("a", 40)
	p.ended("main", sha, "", build.Passed, results(70))
	p.ended("side", sha, "", build.Failed, results(10, "old"))
	p.ended("main", sha, "nightly", build.Failed, results(20, "new")) // another pipeline
	id := p.ended("side", sha, "", build.Failed, results(75, "old", "new"))

	var got struct {
		BuildRun
		Compared Comparison
	}
	getJSON(t, p.h, "/api/git/builds/"+id, &got)
	c := got.Compared
	if c.Builds != 2 || len(c.FailedBefore) != 2 || c.FailedBefore[0] != 1 || c.FailedBefore[1] != 0 || c.Coverage == nil || *c.Coverage != 70 || c.CoverageRef != "main" {
		t.Fatalf("%+v", c)
	}
	if len(got.Reports.Tests.Failures) != 2 {
		t.Error("the build doesn't name its failures")
	}
	var list []BuildRun
	getJSON(t, p.h, "/api/git/repos/notes/builds", &list)
	if list[0].Reports.Tests.Failed != 2 || list[0].Reports.Tests.Failures != nil {
		t.Errorf("list %+v", list[0].Reports.Tests)
	}
	if full, _ := p.s.builds.get(id); len(full.Reports.Tests.Failures) != 2 {
		t.Error("listing changed what is kept")
	}
}
