package gateway

import (
	"net/http"
	"strings"
	"testing"

	"cirrusux/internal/build"
	"cirrusux/internal/githost"
)

// waitRepo is a repository whose main has a pipeline, with a branch
// "work" and pull request 1 to bring it into main.
func waitRepo(t *testing.T, pipeline bool) *pushRepo {
	t.Helper()
	p := newPushRepo(t)
	files := map[string]string{"readme": "notes\n"}
	if pipeline {
		files[build.File] = testPipeline
	}
	p.push("main", files)
	p.push("work", map[string]string{"a.txt": "a\n"})
	if w := do(p.h, "PUT", "/api/git/me", `{"name":"Sam Smith","emails":["sam@example.com"]}`, actor); w.Code >= 300 {
		t.Fatalf("profile: %d %s", w.Code, w.Body.String())
	}
	if code := sendJSON(t, p.h, "POST", "/api/git/repos/notes/pulls", `{"title":"Add a","head":"work"}`, nil); code != http.StatusCreated {
		t.Fatalf("open: %d", code)
	}
	return p
}

func (p *pushRepo) pull() githost.Pull {
	p.t.Helper()
	got, err := p.s.git.Pull(p.t.Context(), "notes", 1)
	if err != nil {
		p.t.Fatal(err)
	}
	return got
}

func (p *pushRepo) wait(method string) Command {
	p.t.Helper()
	_, c := postGit(p.t, p.h, ActionReq{Action: "git_pull_wait", Args: map[string]string{"name": "notes", "number": "1", "method": method}})
	return c
}

func (p *pushRepo) tip(branch string) string {
	refs, _ := p.s.git.Refs(p.t.Context(), "notes")
	return refs["refs/heads/"+branch]
}

// buildOf is the newest build of a commit.
func (p *pushRepo) buildOf(sha string) BuildRun {
	p.t.Helper()
	for _, b := range p.s.builds.list("notes") {
		if b.Commit == sha {
			return b
		}
	}
	p.t.Fatalf("no build of %s", sha)
	return BuildRun{}
}

func (p *pushRepo) end(id, state string) {
	p.t.Helper()
	if _, err := p.s.builds.update(id, func(b *BuildRun) error { b.State = state; return nil }); err != nil {
		p.t.Fatal(err)
	}
	p.s.pullWaits(p.t.Context(), "notes")
}

func TestMergeWhenBuildsPass(t *testing.T) {
	p := waitRepo(t, true)
	main := p.tip("main")
	c := p.wait("merge")
	if c.State != "done" || c.Undo == nil || c.Undo.Action != "git_pull_unwait" {
		t.Fatalf("wait: %+v", c)
	}
	w := p.pull().Wait
	if w == nil || w.SHA == "" || p.tip("main") != main {
		t.Fatalf("waiting: %+v, main %s", w, p.tip("main"))
	}
	// What would land is built as a push to main would be, and takes the
	// place of no build of main itself.
	b := p.buildOf(w.SHA)
	if b.Ref != "main" || b.State != build.Queued || !b.Auto || b.Tag {
		t.Fatalf("build: %+v", b)
	}
	p.s.pullWaits(t.Context(), "notes")
	if got := p.pull(); got.Wait == nil || got.State != githost.PullOpen {
		t.Fatalf("still building: %+v", got)
	}
	p.end(b.ID, build.Passed)
	got := p.pull()
	if got.State != githost.PullMerged || got.Wait != nil || got.MergedSHA != w.SHA || p.tip("main") != w.SHA {
		t.Fatalf("landed: %+v, main %s", got, p.tip("main"))
	}
	a := lastAudit(p.s)
	if !strings.Contains(a.What, "its builds passed") || a.UndoAction == nil || a.UndoAction.Action != "git_pull_unmerge" || a.Undo == "" {
		t.Errorf("audit: %+v", a)
	}
	// Nothing was built twice: the commit on main is the one that passed.
	if n := len(p.s.builds.list("notes")); n != 1 {
		t.Errorf("%d builds, want the one", n)
	}
	if _, c := postGit(t, p.h, *a.UndoAction); c.State != "done" || p.tip("main") != main {
		t.Errorf("undo: %+v", c)
	}
}

func TestMergeWaitEndsWhenBuildFails(t *testing.T) {
	p := waitRepo(t, true)
	main := p.tip("main")
	p.wait("squash")
	w := p.pull().Wait
	p.end(p.buildOf(w.SHA).ID, build.Failed)
	got := p.pull()
	if got.State != githost.PullOpen || got.Wait != nil || p.tip("main") != main {
		t.Fatalf("after a failed build: %+v", got)
	}
	if ev := got.Events[len(got.Events)-1]; ev.Kind != "stopped" || !strings.Contains(ev.Text, "the build of the merged result failed") {
		t.Errorf("event: %+v", ev)
	}
	if a := lastAudit(p.s); !strings.Contains(a.What, "Didn't merge pull request 1 of notes") {
		t.Errorf("audit: %+v", a)
	}
	// Stopping by hand, and stopping what doesn't wait.
	p.wait("merge")
	if _, c := postGit(t, p.h, ActionReq{Action: "git_pull_unwait", Args: map[string]string{"name": "notes", "number": "1"}}); c.State != "done" || p.pull().Wait != nil {
		t.Errorf("unwait: %+v", c)
	}
	if _, c := postGit(t, p.h, ActionReq{Action: "git_pull_unwait", Args: map[string]string{"name": "notes", "number": "1"}}); c.State != "failed" || !strings.Contains(c.Error, "CG-707") {
		t.Errorf("unwait twice: %+v", c)
	}
}

func TestMergeWaitStartsOverWhenABranchMoves(t *testing.T) {
	p := waitRepo(t, true)
	p.wait("merge")
	first := p.pull().Wait
	p.push("work", map[string]string{"b.txt": "b\n"})
	waitFor(t, "a new merged result and its build", func() bool {
		w := p.pull().Wait
		if w == nil || w.SHA == first.SHA {
			return false
		}
		for _, b := range p.s.builds.list("notes") {
			if b.Commit == w.SHA {
				return true
			}
		}
		return false
	})
	second := p.pull().Wait
	if second.HeadSHA != p.tip("work") || p.buildOf(second.SHA).State != build.Queued {
		t.Fatalf("second: %+v", second)
	}
	// The first result passing lands nothing: it isn't what would merge now.
	p.end(p.buildOf(first.SHA).ID, build.Passed)
	if got := p.pull(); got.State != githost.PullOpen {
		t.Fatalf("landed a stale result: %+v", got)
	}
	// A branch that now clashes ends the wait.
	runGit(t, p.work, "checkout", "-q", "main")
	p.push("main", map[string]string{"a.txt": "another a\n"})
	waitFor(t, "the wait to end", func() bool { return p.pull().Wait == nil })
	if got := p.pull(); got.State != githost.PullOpen || !strings.Contains(got.Events[len(got.Events)-1].Text, "clash") {
		t.Errorf("after a clash: %+v", got.Events[len(got.Events)-1])
	}
}

func TestMergeWaitNeedsSomethingToBuild(t *testing.T) {
	p := waitRepo(t, false)
	if c := p.wait("merge"); c.State != "failed" || !strings.Contains(c.Error, "CG-719") {
		t.Fatalf("wait with no pipeline: %+v", c)
	}
	if got := p.pull(); got.Wait != nil || got.State != githost.PullOpen {
		t.Errorf("left waiting: %+v", got)
	}
}

func TestRequiredBuildsHoldAMerge(t *testing.T) {
	p := waitRepo(t, true)
	p.action(`{"action":"git_build_settings","args":{"name":"notes","on_push":"no","wake":"no","require":"yes"}}`)
	var v pullView
	if getJSON(t, p.h, "/api/git/repos/notes/pulls/1", &v); !v.MustWait || !v.CanWait {
		t.Errorf("view: must %v can %v", v.MustWait, v.CanWait)
	}
	merge := func(method string) Command {
		_, c := postGit(t, p.h, ActionReq{Action: "git_pull_merge", Args: map[string]string{"name": "notes", "number": "1", "method": method}})
		return c
	}
	for _, method := range []string{"merge", "squash", "forward"} {
		if c := merge(method); c.State != "failed" || !strings.Contains(c.Error, "CG-718") {
			t.Fatalf("%s without builds: %+v", method, c)
		}
	}
	// The branch's own commit passed where it is: moving main forward to
	// it needs no new build, either way of asking.
	p.ended("work", p.tip("work"), "", build.Passed, nil)
	if c := p.wait("forward"); c.State != "done" || p.pull().State != githost.PullMerged || p.tip("main") != p.tip("work") {
		t.Fatalf("forward to a passed commit: %+v", c)
	}
}
