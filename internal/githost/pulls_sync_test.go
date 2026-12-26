package githost

import (
	"strings"
	"testing"
)

func openWork(t *testing.T, h *Host) {
	t.Helper()
	if _, err := h.OpenPull(ctx, "notes", PullInput{Title: "Add two", Head: "work"}); err != nil {
		t.Fatal(err)
	}
}

func kinds(changes []PullChange) string {
	var ks []string
	for _, c := range changes {
		ks = append(ks, c.Kind)
	}
	return strings.Join(ks, " ")
}

func TestSyncFollowsTheBranch(t *testing.T) {
	h, _ := pullRepo(t)
	openWork(t, h)
	if ch, err := h.SyncPulls(ctx, "notes", ""); err != nil || len(ch) != 0 {
		t.Fatalf("nothing moved: %v %v", ch, err)
	}
	head := commitOn(t, h, "notes", "work", map[string]string{"c.txt": "c\n"}, "add c")
	ch, err := h.SyncPulls(ctx, "notes", "sam")
	if err != nil || kinds(ch) != "pushed" || ch[0].Text != "1 commit added" || ch[0].Pull.HeadSHA != head {
		t.Fatalf("pushed: %+v %v", ch, err)
	}
	if got := gitIn(t, h.path("notes"), "rev-parse", "refs/cirrus/pr/1/head"); got != head {
		t.Errorf("kept head: %s", got)
	}
	// The target moving on is noted without an event.
	base := commitFiles(t, h, "notes", map[string]string{"keep.txt": "changed\n"}, "main moves")
	if ch, err := h.SyncPulls(ctx, "notes", ""); err != nil || len(ch) != 0 {
		t.Fatalf("target moved: %v %v", ch, err)
	}
	p, _ := h.Pull(ctx, "notes", 1)
	if p.BaseSHA != base || len(p.Events) != 2 || p.Events[1].Who != "sam" {
		t.Errorf("after target moved: %+v", p)
	}
	// A rewritten branch.
	work := t.TempDir()
	gitIn(t, work, "clone", "-q", h.path("notes"), ".")
	gitIn(t, work, "checkout", "-q", "work")
	gitIn(t, work, "commit", "-q", "--amend", "-m", "add c, reworded")
	gitIn(t, work, "push", "-q", "--force", "origin", "work")
	if ch, err := h.SyncPulls(ctx, "notes", ""); err != nil || kinds(ch) != "rewritten" {
		t.Fatalf("rewritten: %+v %v", ch, err)
	}
}

func TestSyncSeesAMerge(t *testing.T) {
	h, head := pullRepo(t)
	openWork(t, h)
	old, _ := h.Pull(ctx, "notes", 1)
	// Merged on someone's computer, and main pushed.
	work := t.TempDir()
	gitIn(t, work, "clone", "-q", h.path("notes"), ".")
	gitIn(t, work, "merge", "-q", "--no-ff", "-m", "merge work", "origin/work")
	gitIn(t, work, "push", "-q", "origin", "main")
	merged := gitIn(t, work, "rev-parse", "HEAD")
	ch, err := h.SyncPulls(ctx, "notes", "sam")
	if err != nil || kinds(ch) != "merged" {
		t.Fatalf("merged: %+v %v", ch, err)
	}
	p := ch[0].Pull
	if p.State != PullMerged || p.MergedSHA != merged || p.HeadSHA != head || p.BaseSHA != old.BaseSHA || p.Closed == nil {
		t.Errorf("merged: %+v", p)
	}
	// What it brought can still be read, also once its branch is gone.
	if _, err := h.DeleteRef(ctx, "notes", "refs/heads/work"); err != nil {
		t.Fatal(err)
	}
	if ch, err := h.SyncPulls(ctx, "notes", ""); err != nil || len(ch) != 0 {
		t.Errorf("a merged one is left alone: %v %v", ch, err)
	}
	c, err := h.PullChanges(ctx, "notes", p)
	if err != nil || c.Ahead != 2 || len(c.Files) != 2 {
		t.Errorf("changes of a merged one: %+v %v", c, err)
	}
	if _, err := h.ReopenPull(ctx, "notes", 1, ""); codeOf(err) != CodePullState {
		t.Errorf("reopening a merged one: %v", err)
	}
}

func TestSyncSeesAFastForward(t *testing.T) {
	h, head := pullRepo(t)
	openWork(t, h)
	work := t.TempDir()
	gitIn(t, work, "clone", "-q", h.path("notes"), ".")
	gitIn(t, work, "push", "-q", "origin", "origin/work:refs/heads/main")
	ch, err := h.SyncPulls(ctx, "notes", "")
	if err != nil || kinds(ch) != "merged" || ch[0].Pull.MergedSHA != head {
		t.Fatalf("fast-forward: %+v %v", ch, err)
	}
}

func TestSyncClosesWhenABranchGoes(t *testing.T) {
	h, _ := pullRepo(t)
	openWork(t, h)
	sha, err := h.DeleteRef(ctx, "notes", "refs/heads/work")
	if err != nil {
		t.Fatal(err)
	}
	p, err := h.Pull(ctx, "notes", 1) // reading brings it up to date
	if err != nil || p.State != PullClosed || !strings.Contains(p.Events[len(p.Events)-1].Text, "was deleted") {
		t.Fatalf("branch deleted: %+v %v", p, err)
	}
	if c, err := h.PullChanges(ctx, "notes", p); err != nil || c.Ahead != 2 {
		t.Errorf("changes of a closed one: %+v %v", c, err)
	}
	if _, err := h.ReopenPull(ctx, "notes", 1, ""); codeOf(err) != CodePullNoBranch {
		t.Errorf("reopen without its branch: %v", err)
	}
	if err := h.RestoreRef(ctx, "notes", "refs/heads/work", sha); err != nil {
		t.Fatal(err)
	}
	if p, err := h.ReopenPull(ctx, "notes", 1, ""); err != nil || p.State != PullOpen {
		t.Errorf("reopen with its branch back: %+v %v", p, err)
	}
}

func TestSyncClosesABranchMovedBack(t *testing.T) {
	h, _ := pullRepo(t)
	openWork(t, h)
	work := t.TempDir()
	gitIn(t, work, "clone", "-q", h.path("notes"), ".")
	gitIn(t, work, "push", "-q", "--force", "origin", "origin/main:refs/heads/work")
	ch, err := h.SyncPulls(ctx, "notes", "")
	if err != nil || kinds(ch) != "closed" || ch[0].Pull.State != PullClosed {
		t.Fatalf("moved back: %+v %v", ch, err)
	}
}
