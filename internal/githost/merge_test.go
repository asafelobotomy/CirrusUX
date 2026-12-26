package githost

import (
	"strings"
	"testing"
)

var sam = MergeInput{Method: MergeCommit, Who: "sam", Name: "Sam Smith", Email: "sam@example.com"}

func mergeAs(method string) MergeInput {
	in := sam
	in.Method = method
	return in
}

func tip(t *testing.T, h *Host, branch string) string {
	t.Helper()
	return gitIn(t, h.path("notes"), "rev-parse", "refs/heads/"+branch)
}

func TestMergeCommit(t *testing.T) {
	h, head := pullRepo(t)
	// main has moved on, in another file: a real merge, and a clean one.
	base := commitFiles(t, h, "notes", map[string]string{"keep.txt": "changed\n"}, "main moves")
	openWork(t, h)
	p, _ := h.Pull(ctx, "notes", 1)
	if c, err := h.CheckMerge(ctx, "notes", p); err != nil || !c.Clean || c.Forward || len(c.Clashes) != 0 {
		t.Fatalf("check: %+v %v", c, err)
	}
	if _, err := h.MergePull(ctx, "notes", 1, mergeAs(MergeForward)); codeOf(err) != CodeMergeForward {
		t.Errorf("forward over a moved target: %v", err)
	}
	p, err := h.MergePull(ctx, "notes", 1, sam)
	if err != nil {
		t.Fatal(err)
	}
	merged := tip(t, h, "main")
	if p.State != PullMerged || p.MergedSHA != merged || p.Method != MergeCommit || p.BaseSHA != base || p.HeadSHA != head {
		t.Errorf("merged: %+v", p)
	}
	dir := h.path("notes")
	if got := gitIn(t, dir, "log", "-1", "--format=%P|%an|%ae|%cn|%s", merged); got != base+" "+head+"|Sam Smith|sam@example.com|Sam Smith|Merge pull request #1: Add two" {
		t.Errorf("merge commit: %s", got)
	}
	// Both sides' work is in the result, and the repository is sound.
	for file, want := range map[string]string{"a.txt": "one\ntwo", "b.txt": "new", "keep.txt": "changed"} {
		if got := gitIn(t, dir, "show", merged+":"+file); got != want {
			t.Errorf("%s: %q", file, got)
		}
	}
	gitIn(t, dir, "fsck", "--strict", "--no-dangling")
	if _, err := h.MergePull(ctx, "notes", 1, sam); codeOf(err) != CodePullState {
		t.Errorf("merging twice: %v", err)
	}
	// What it brought is still its own two commits.
	if c, err := h.PullChanges(ctx, "notes", p); err != nil || c.Ahead != 2 || len(c.Files) != 2 {
		t.Errorf("changes after the merge: %+v %v", c, err)
	}
}

func TestMergeSquashAndForward(t *testing.T) {
	h, head := pullRepo(t)
	base := tip(t, h, "main")
	openWork(t, h)
	p, _ := h.Pull(ctx, "notes", 1)
	if c, err := h.CheckMerge(ctx, "notes", p); err != nil || !c.Clean || !c.Forward {
		t.Fatalf("check: %+v %v", c, err)
	}
	if _, err := h.EditPull(ctx, "notes", 1, PullEdit{Body: new("Why it matters.")}); err != nil {
		t.Fatal(err)
	}
	p, err := h.MergePull(ctx, "notes", 1, mergeAs(MergeSquash))
	if err != nil {
		t.Fatal(err)
	}
	dir := h.path("notes")
	if got := gitIn(t, dir, "log", "-1", "--format=%P|%s|%b", p.MergedSHA); got != base+"|Add two (#1)|Why it matters." {
		t.Errorf("squash commit: %q", got)
	}
	if got := gitIn(t, dir, "show", p.MergedSHA+":b.txt"); got != "new" {
		t.Errorf("squash lost a file: %q", got)
	}
	// A squash leaves the branch's own commits out of the target, and the
	// pull request stays merged all the same.
	if ch, err := h.SyncPulls(ctx, "notes", ""); err != nil || len(ch) != 0 {
		t.Errorf("after a squash: %v %v", ch, err)
	}

	// Moving forward makes no commit.
	h2, head2 := pullRepo(t)
	openWork(t, h2)
	p, err = h2.MergePull(ctx, "notes", 1, MergeInput{Method: MergeForward, Who: "sam"}) // needs no name
	if err != nil || p.MergedSHA != head2 || tip(t, h2, "main") != head2 || p.Method != MergeForward {
		t.Errorf("forward: %+v %v", p, err)
	}
	_ = head
}

func TestMergeRefusals(t *testing.T) {
	h, _ := pullRepo(t)
	// Both sides change the same line.
	base := commitFiles(t, h, "notes", map[string]string{"a.txt": "one\nother\n"}, "main changes a too")
	openWork(t, h)
	p, _ := h.Pull(ctx, "notes", 1)
	c, err := h.CheckMerge(ctx, "notes", p)
	if err != nil || c.Clean || strings.Join(c.Clashes, ",") != "a.txt" {
		t.Fatalf("check: %+v %v", c, err)
	}
	for name, in := range map[string]MergeInput{"merge": sam, "squash": mergeAs(MergeSquash)} {
		if _, err := h.MergePull(ctx, "notes", 1, in); codeOf(err) != CodeMergeClash || !strings.Contains(err.Error(), "a.txt") {
			t.Errorf("%s over a clash: %v", name, err)
		}
	}
	if tip(t, h, "main") != base {
		t.Error("a refused merge moved main")
	}
	for name, c := range map[string]struct {
		in   MergeInput
		want Code
	}{
		"unknown way": {mergeAs("rebase"), CodeMergeMethod},
		"no name":     {MergeInput{Method: MergeCommit, Email: "sam@example.com"}, CodeMergeWho},
		"no e-mail":   {MergeInput{Method: MergeSquash, Name: "Sam"}, CodeMergeWho},
		"odd name":    {MergeInput{Method: MergeCommit, Name: "Sam <x>", Email: "sam@example.com"}, CodeMergeWho},
	} {
		if _, err := h.MergePull(ctx, "notes", 1, c.in); codeOf(err) != c.want {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := h.MergePull(ctx, "notes", 9, sam); codeOf(err) != CodeNoPull {
		t.Errorf("no such pull request: %v", err)
	}
	// While a push runs, nothing is merged.
	unlock, err := h.LockPush("notes")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.MergePull(ctx, "notes", 1, sam); codeOf(err) != CodeMergeMoved {
		t.Errorf("during a push: %v", err)
	}
	unlock()
	// A git too old to merge without a working copy says so.
	h.mergesTrees = false
	if c, err := h.CheckMerge(ctx, "notes", p); err != nil || !c.OldGit || c.Clean {
		t.Errorf("old git check: %+v %v", c, err)
	}
	if _, err := h.MergePull(ctx, "notes", 1, sam); codeOf(err) != CodeMergeOldGit {
		t.Errorf("old git: %v", err)
	}
}

func TestMergeUnrelated(t *testing.T) {
	h, _ := pullRepo(t)
	work := t.TempDir()
	gitIn(t, work, "init", "-q", "-b", "other")
	gitIn(t, work, "commit", "-q", "--allow-empty", "-m", "apart")
	gitIn(t, work, "push", "-q", h.path("notes"), "other")
	if _, err := h.OpenPull(ctx, "notes", PullInput{Title: "Apart", Head: "other"}); err != nil {
		t.Fatal(err)
	}
	p, _ := h.Pull(ctx, "notes", 1)
	if c, err := h.CheckMerge(ctx, "notes", p); err != nil || c.Clean || len(c.Clashes) != 0 {
		t.Errorf("check: %+v %v", c, err)
	}
	if _, err := h.MergePull(ctx, "notes", 1, sam); codeOf(err) != CodeMergeClash || !strings.Contains(err.Error(), "share no history") {
		t.Errorf("unrelated: %v", err)
	}
}

func TestUnmerge(t *testing.T) {
	h, _ := pullRepo(t)
	base := commitFiles(t, h, "notes", map[string]string{"keep.txt": "changed\n"}, "main moves")
	openWork(t, h)
	if _, err := h.UnmergePull(ctx, "notes", 1, "sam"); codeOf(err) != CodeMergeUndo {
		t.Errorf("undoing an open one: %v", err)
	}
	if _, err := h.MergePull(ctx, "notes", 1, sam); err != nil {
		t.Fatal(err)
	}
	p, err := h.UnmergePull(ctx, "notes", 1, "sam")
	if err != nil || p.State != PullOpen || p.MergedSHA != "" || p.Closed != nil || tip(t, h, "main") != base {
		t.Fatalf("undo: %+v %v", p, err)
	}
	// It is a plain open pull request again, and can be merged again.
	if p, err := h.Pull(ctx, "notes", 1); err != nil || p.State != PullOpen {
		t.Fatalf("after undo: %+v %v", p, err)
	}
	if _, err := h.MergePull(ctx, "notes", 1, sam); err != nil {
		t.Fatal(err)
	}
	// Once something is pushed on top, the merge stays.
	commitFiles(t, h, "notes", map[string]string{"later.txt": "later\n"}, "on top")
	if _, err := h.UnmergePull(ctx, "notes", 1, "sam"); codeOf(err) != CodeMergeUndo {
		t.Errorf("undo under newer commits: %v", err)
	}
	// A merge that arrived by a push has nothing to undo here.
	h2, _ := pullRepo(t)
	openWork(t, h2)
	work := t.TempDir()
	gitIn(t, work, "clone", "-q", h2.path("notes"), ".")
	gitIn(t, work, "push", "-q", "origin", "origin/work:refs/heads/main")
	if _, err := h2.SyncPulls(ctx, "notes", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h2.UnmergePull(ctx, "notes", 1, "sam"); codeOf(err) != CodeMergeUndo {
		t.Errorf("undoing a pushed merge: %v", err)
	}
}
