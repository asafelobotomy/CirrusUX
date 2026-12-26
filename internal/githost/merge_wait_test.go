package githost

import "testing"

func TestWaitThenLand(t *testing.T) {
	h, head := pullRepo(t)
	base := commitFiles(t, h, "notes", map[string]string{"keep.txt": "changed\n"}, "main moves")
	openWork(t, h)
	dir := h.path("notes")
	if _, err := h.LandMerge(ctx, "notes", 1); codeOf(err) != CodePullState {
		t.Errorf("landing what doesn't wait: %v", err)
	}
	p, err := h.WaitMerge(ctx, "notes", 1, sam)
	if err != nil {
		t.Fatal(err)
	}
	w := p.Wait
	if p.State != PullOpen || w == nil || w.BaseSHA != base || w.HeadSHA != head || w.Method != MergeCommit || w.Who != "sam" {
		t.Fatalf("waiting: %+v", p)
	}
	// The commit is made and kept, and main hasn't moved.
	if got := gitIn(t, dir, "rev-parse", "refs/cirrus/pr/1/merge"); got != w.SHA || tip(t, h, "main") != base {
		t.Errorf("kept %s, want %s; main at %s", got, w.SHA, tip(t, h, "main"))
	}
	if got := gitIn(t, dir, "log", "-1", "--format=%P", w.SHA); got != base+" "+head {
		t.Errorf("parents: %s", got)
	}
	if !h.WaitStands(ctx, "notes", p) {
		t.Error("the wait should stand")
	}
	p, err = h.LandMerge(ctx, "notes", 1)
	if err != nil {
		t.Fatal(err)
	}
	if p.State != PullMerged || p.Wait != nil || p.MergedSHA != w.SHA || tip(t, h, "main") != w.SHA || p.Method != MergeCommit {
		t.Errorf("landed: %+v", p)
	}
	if h.hasRef(ctx, "notes", "refs/cirrus/pr/1/merge") {
		t.Error("the kept commit should be let go once it has landed")
	}
	// Undo works as for any merge from the panel.
	if _, err := h.UnmergePull(ctx, "notes", 1, "sam"); err != nil || tip(t, h, "main") != base {
		t.Errorf("undo: %v", err)
	}
}

func TestWaitGoesStale(t *testing.T) {
	h, _ := pullRepo(t)
	openWork(t, h)
	p, err := h.WaitMerge(ctx, "notes", 1, mergeAs(MergeSquash))
	if err != nil {
		t.Fatal(err)
	}
	first := p.Wait.SHA
	moved := commitFiles(t, h, "notes", map[string]string{"keep.txt": "changed\n"}, "main moves")
	p, _ = h.Pull(ctx, "notes", 1)
	if p.Wait == nil || h.WaitStands(ctx, "notes", p) {
		t.Fatalf("after main moved: %+v", p.Wait)
	}
	if _, err := h.LandMerge(ctx, "notes", 1); codeOf(err) != CodeMergeMoved || tip(t, h, "main") != moved {
		t.Errorf("landing a stale merge: %v", err)
	}
	// Made anew, it lands on the new main.
	p, err = h.WaitMerge(ctx, "notes", 1, mergeAs(MergeSquash))
	if err != nil || p.Wait.SHA == first || p.Wait.BaseSHA != moved {
		t.Fatalf("again: %+v %v", p.Wait, err)
	}
	if got := gitIn(t, h.path("notes"), "log", "-1", "--format=%P|%s", p.Wait.SHA); got != moved+"|Add two (#1)" {
		t.Errorf("squash: %s", got)
	}
	// Stopping lets the commit go, and closing ends a wait too.
	if p, err = h.StopWait(ctx, "notes", 1, "sam", "Stopped waiting"); err != nil || p.Wait != nil || h.hasRef(ctx, "notes", "refs/cirrus/pr/1/merge") {
		t.Errorf("stop: %+v %v", p.Wait, err)
	}
	if _, err := h.StopWait(ctx, "notes", 1, "sam", "x"); codeOf(err) != CodePullState {
		t.Errorf("stopping twice: %v", err)
	}
	if _, err := h.WaitMerge(ctx, "notes", 1, sam); err != nil {
		t.Fatal(err)
	}
	if p, err = h.ClosePull(ctx, "notes", 1, "sam"); err != nil || p.Wait != nil {
		t.Errorf("close: %+v %v", p.Wait, err)
	}
}
