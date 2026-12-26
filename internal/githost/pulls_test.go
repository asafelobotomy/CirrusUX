package githost

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pullRepo is a repository with main and a branch "work" two commits ahead.
func pullRepo(t *testing.T) (*Host, string) {
	t.Helper()
	h := newHost(t)
	mustCreate(t, h, "notes")
	commitFiles(t, h, "notes", map[string]string{"a.txt": "one\n", "keep.txt": "keep\n"}, "first")
	commitOn(t, h, "notes", "work", map[string]string{"a.txt": "one\ntwo\n"}, "add two")
	head := commitOn(t, h, "notes", "work", map[string]string{"b.txt": "new\n"}, "add b")
	return h, head
}

func TestCompare(t *testing.T) {
	h, head := pullRepo(t)
	// main moves on too: that must not show as something work undid.
	commitFiles(t, h, "notes", map[string]string{"keep.txt": "kept and changed\n"}, "main moves")
	c, err := h.Compare(ctx, "notes", "main", "work")
	if err != nil {
		t.Fatal(err)
	}
	if c.Head != head || c.Ahead != 2 || c.Behind != 1 || len(c.Commits) != 2 || c.Commits[0].Subject != "add b" || c.MergeBase == "" || c.MergeBase == c.Base {
		t.Errorf("comparison: %+v", c)
	}
	var paths []string
	for _, f := range c.Files {
		paths = append(paths, f.Path+":"+f.Change)
	}
	if got := strings.Join(paths, " "); got != "a.txt:modified b.txt:added" {
		t.Errorf("files: %s", got)
	}
	// The other way round, and against itself.
	if c, err := h.Compare(ctx, "notes", "work", "main"); err != nil || c.Ahead != 1 || c.Behind != 2 || len(c.Files) != 1 {
		t.Errorf("reverse: %+v %v", c, err)
	}
	if c, err := h.Compare(ctx, "notes", "main", "main"); err != nil || c.Ahead != 0 || len(c.Files) != 0 || len(c.Commits) != 0 {
		t.Errorf("same: %+v %v", c, err)
	}
	if _, err := h.Compare(ctx, "notes", "main", "nope"); codeOf(err) != CodeNoRef {
		t.Errorf("missing branch: %v", err)
	}
	if _, err := h.Compare(ctx, "notes", "main", "--output=/tmp/x"); codeOf(err) != CodeRefName {
		t.Errorf("an option as a branch: %v", err)
	}
}

func TestCompareUnrelated(t *testing.T) {
	h, _ := pullRepo(t)
	work := t.TempDir()
	gitIn(t, work, "init", "-q", "-b", "other")
	if err := os.WriteFile(filepath.Join(work, "z.txt"), []byte("z\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, work, "add", "-A")
	gitIn(t, work, "commit", "-q", "-m", "apart")
	gitIn(t, work, "push", "-q", h.path("notes"), "other")
	c, err := h.Compare(ctx, "notes", "main", "other")
	if err != nil || c.MergeBase != "" || c.Ahead != 1 || len(c.Files) == 0 {
		t.Errorf("unrelated: %+v %v", c, err)
	}
}

func TestOpenPull(t *testing.T) {
	h, head := pullRepo(t)
	p, err := h.OpenPull(ctx, "notes", PullInput{Title: "  Add   two\n", Body: "Why.\r\n", Head: "work", Who: "sam"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Number != 1 || p.Title != "Add two" || p.Body != "Why." || p.Base != "main" || p.State != PullOpen || p.HeadSHA != head || p.Author != "sam" || len(p.Events) != 1 {
		t.Errorf("opened: %+v", p)
	}
	// Its commits are kept where clients don't see them.
	if got := gitIn(t, h.path("notes"), "rev-parse", "refs/cirrus/pr/1/head"); got != head {
		t.Errorf("kept head: %s", got)
	}
	if out := gitIn(t, t.TempDir(), "ls-remote", h.path("notes")); strings.Contains(out, "refs/cirrus") {
		t.Errorf("hidden refs are shown: %s", out)
	}
	for name, c := range map[string]struct {
		in   PullInput
		want Code
	}{
		"same two again":  {PullInput{Title: "x", Head: "work"}, CodePullExists},
		"no title":        {PullInput{Title: " ", Head: "work"}, CodePullText},
		"long title":      {PullInput{Title: strings.Repeat("x", 201), Head: "work"}, CodePullText},
		"huge body":       {PullInput{Title: "x", Body: strings.Repeat("x", maxPullBody+1), Head: "work"}, CodePullText},
		"one branch":      {PullInput{Title: "x", Head: "main"}, CodePullBranches},
		"no such branch":  {PullInput{Title: "x", Head: "gone"}, CodePullNoBranch},
		"no such target":  {PullInput{Title: "x", Head: "work", Base: "gone"}, CodePullNoBranch},
		"nothing to give": {PullInput{Title: "x", Head: "main", Base: "work"}, CodePullNothing},
		"option as name":  {PullInput{Title: "x", Head: "-x"}, CodeRefName},
	} {
		if _, err := h.OpenPull(ctx, "notes", c.in); codeOf(err) != c.want {
			t.Errorf("%s: got %v, want %s", name, err, c.want)
		}
	}
	if _, err := h.OpenPull(ctx, "nope", PullInput{Title: "x", Head: "work"}); codeOf(err) != CodeNoRepo {
		t.Errorf("no repository: %v", err)
	}
	// Another branch gets the next number, and the list is newest first.
	commitOn(t, h, "notes", "side", map[string]string{"c.txt": "c\n"}, "side")
	if p, err := h.OpenPull(ctx, "notes", PullInput{Title: "Side", Head: "side"}); err != nil || p.Number != 2 {
		t.Fatalf("second: %+v %v", p, err)
	}
	list, err := h.Pulls(ctx, "notes")
	if err != nil || len(list) != 2 || list[0].Number != 2 || list[0].Events != nil {
		t.Errorf("list: %+v %v", list, err)
	}
	c, err := h.PullChanges(ctx, "notes", p)
	if err != nil || c.Ahead != 2 || len(c.Files) != 2 {
		t.Errorf("changes: %+v %v", c, err)
	}
	if _, err := h.Pull(ctx, "notes", 9); codeOf(err) != CodeNoPull {
		t.Errorf("no such number: %v", err)
	}
}

func TestEditCloseReopenPull(t *testing.T) {
	h, _ := pullRepo(t)
	commitOn(t, h, "notes", "next", map[string]string{"n.txt": "n\n"}, "next")
	if _, err := h.OpenPull(ctx, "notes", PullInput{Title: "Add two", Head: "work"}); err != nil {
		t.Fatal(err)
	}
	title, body, base := "Better", "Because.", "next"
	p, err := h.EditPull(ctx, "notes", 1, PullEdit{Title: &title, Body: &body, Base: &base, Who: "sam"})
	if err != nil || p.Title != "Better" || p.Body != "Because." || p.Base != "next" || len(p.Events) != 4 {
		t.Fatalf("edit: %+v %v", p, err)
	}
	empty := ""
	if _, err := h.EditPull(ctx, "notes", 1, PullEdit{Title: &empty}); codeOf(err) != CodePullText {
		t.Errorf("empty title: %v", err)
	}
	same := "work"
	if _, err := h.EditPull(ctx, "notes", 1, PullEdit{Base: &same}); codeOf(err) != CodePullBranches {
		t.Errorf("into itself: %v", err)
	}
	p, err = h.ClosePull(ctx, "notes", 1, "sam")
	if err != nil || p.State != PullClosed || p.Closed == nil {
		t.Fatalf("close: %+v %v", p, err)
	}
	if _, err := h.ClosePull(ctx, "notes", 1, "sam"); codeOf(err) != CodePullState {
		t.Errorf("close twice: %v", err)
	}
	back := "main"
	if _, err := h.EditPull(ctx, "notes", 1, PullEdit{Base: &back}); codeOf(err) != CodePullState {
		t.Errorf("retarget while closed: %v", err)
	}
	// A closed one doesn't stand in the way of a new one, but the new
	// one stands in the way of reopening it.
	if _, err := h.OpenPull(ctx, "notes", PullInput{Title: "Again", Head: "work", Base: "next"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ReopenPull(ctx, "notes", 1, "sam"); codeOf(err) != CodePullExists {
		t.Errorf("reopen beside its twin: %v", err)
	}
	if _, err := h.ClosePull(ctx, "notes", 2, "sam"); err != nil {
		t.Fatal(err)
	}
	p, err = h.ReopenPull(ctx, "notes", 1, "sam")
	if err != nil || p.State != PullOpen || p.Closed != nil {
		t.Errorf("reopen: %+v %v", p, err)
	}
	if _, err := h.ReopenPull(ctx, "notes", 1, "sam"); codeOf(err) != CodePullState {
		t.Errorf("reopen an open one: %v", err)
	}
}

func TestPullsFollowARename(t *testing.T) {
	h, _ := pullRepo(t)
	if _, err := h.OpenPull(ctx, "notes", PullInput{Title: "Add two", Head: "work"}); err != nil {
		t.Fatal(err)
	}
	if err := h.Rename(ctx, "notes", "diary"); err != nil {
		t.Fatal(err)
	}
	if p, err := h.Pull(ctx, "diary", 1); err != nil || p.Title != "Add two" {
		t.Errorf("after rename: %+v %v", p, err)
	}
	// A damaged record is a coded failure, not a crash or an empty list.
	if err := os.WriteFile(h.pullFile("diary", 1), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Pulls(ctx, "diary"); codeOf(err) != CodePullRecords {
		t.Errorf("damaged record: %v", err)
	}
}

func TestPullNotes(t *testing.T) {
	h, _ := pullRepo(t)
	openWork(t, h)
	if _, err := h.AddNote(ctx, "notes", 1, "sam", "  \n"); codeOf(err) != CodePullText {
		t.Errorf("empty note: %v", err)
	}
	if _, err := h.AddNote(ctx, "notes", 1, "sam", strings.Repeat("x", maxPullNote+1)); codeOf(err) != CodePullText {
		t.Errorf("long note: %v", err)
	}
	if _, err := h.AddNote(ctx, "notes", 2, "sam", "x"); codeOf(err) != CodeNoPull {
		t.Errorf("no such pull request: %v", err)
	}
	h.AddNote(ctx, "notes", 1, "sam", "First\r\nline two")
	p, err := h.AddNote(ctx, "notes", 1, "sam", "Second")
	if err != nil || len(p.Notes) != 2 || p.Notes[0].Body != "First\nline two" || p.Notes[0].ID != 1 || p.Notes[1].ID != 2 || p.Notes[1].Who != "sam" {
		t.Fatalf("notes: %+v %v", p.Notes, err)
	}
	if _, err := h.DeleteNote(ctx, "notes", 1, 7); codeOf(err) != CodeNoNote {
		t.Errorf("no such note: %v", err)
	}
	// A number isn't given twice, and the list leaves notes out.
	h.DeleteNote(ctx, "notes", 1, 2)
	p, _ = h.AddNote(ctx, "notes", 1, "sam", "Third")
	if len(p.Notes) != 2 || p.Notes[1].ID != 3 {
		t.Errorf("after a delete: %+v", p.Notes)
	}
	if list, _ := h.Pulls(ctx, "notes"); len(list) != 1 || list[0].Notes != nil {
		t.Errorf("list: %+v", list)
	}
	// A closed one still takes notes.
	h.ClosePull(ctx, "notes", 1, "sam")
	if p, err := h.AddNote(ctx, "notes", 1, "sam", "Why it was closed"); err != nil || len(p.Notes) != 3 {
		t.Errorf("note on a closed one: %v", err)
	}
}
