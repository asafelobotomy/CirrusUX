package githost

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCheckSoundRepository(t *testing.T) {
	h := newHost(t)
	mustCreate(t, h, "notes")
	if h.ReadHealth("notes") != nil {
		t.Error("a repository that was never checked has a result")
	}
	commitFiles(t, h, "notes", map[string]string{"a.txt": "one\n"}, "first")
	v, err := h.Check(ctx, "notes")
	if err != nil || !v.OK || !v.Tidied || len(v.Problems) != 0 || v.Checked.IsZero() {
		t.Fatalf("Check: %+v %v", v, err)
	}
	// Tidying packed what the push left loose.
	if packs, _ := filepath.Glob(filepath.Join(h.path("notes"), "objects", "pack", "*.pack")); len(packs) == 0 {
		t.Error("nothing was packed")
	}
	kept := h.ReadHealth("notes")
	if kept == nil || !kept.OK || !kept.Checked.Equal(v.Checked) {
		t.Errorf("kept: %+v", kept)
	}
	list, err := h.List(ctx)
	if err != nil || len(list) != 1 || list[0].Health == nil || !list[0].Health.OK {
		t.Errorf("the list doesn't carry it: %+v %v", list, err)
	}
	// The result follows a rename.
	if err := h.Rename(ctx, "notes", "journal"); err != nil {
		t.Fatal(err)
	}
	if h.ReadHealth("journal") == nil {
		t.Error("the result didn't follow the rename")
	}
}

func TestCheckFindsDamage(t *testing.T) {
	h := newHost(t)
	mustCreate(t, h, "notes")
	commitFiles(t, h, "notes", map[string]string{"a.txt": "one\n"}, "first")
	// Lose the file's contents, as a disk fault would.
	blob := gitIn(t, h.path("notes"), "rev-parse", "main:a.txt")
	if err := os.Remove(filepath.Join(h.path("notes"), "objects", blob[:2], blob[2:])); err != nil {
		t.Fatal(err)
	}
	v, err := h.Check(ctx, "notes")
	if err != nil || v.OK || v.Tidied || len(v.Problems) == 0 {
		t.Fatalf("Check: %+v %v", v, err)
	}
	if !strings.Contains(strings.Join(v.Problems, "\n"), blob) {
		t.Errorf("the lost object isn't named: %q", v.Problems)
	}
	if kept := h.ReadHealth("notes"); kept == nil || kept.OK {
		t.Errorf("kept: %+v", kept)
	}
	if _, err := h.Check(ctx, "nothing"); !isKind(err, NotFound) {
		t.Errorf("a repository that isn't there: %v", err)
	}
}

func TestProblemLines(t *testing.T) {
	text := "Checking object directories\nwarning in tree abc: zeroPaddedFilemode\n\nmissing blob 1234\n" + strings.Repeat("error: bad\n", 20)
	got := problemLines(text)
	if len(got) != maxProblems+1 || got[0] != "missing blob 1234" || got[maxProblems] != "and more" {
		t.Errorf("problemLines: %q", got)
	}
	if got := problemLines("warning: only this\n"); len(got) != 1 || !strings.Contains(got[0], "without saying") {
		t.Errorf("nothing said: %q", got)
	}
}

func TestOtherRefs(t *testing.T) {
	h := newHost(t)
	mustCreate(t, h, "notes")
	sha := commitFiles(t, h, "notes", map[string]string{"a.txt": "one\n"}, "first")
	gitIn(t, h.path("notes"), "update-ref", "refs/notes/commits", sha)
	gitIn(t, h.path("notes"), "update-ref", "refs/cirrus/pr/1/head", sha)
	gitIn(t, h.path("notes"), "tag", "v1", sha)
	r, err := h.Info(ctx, "notes")
	if err != nil || len(r.Others) != 1 || r.Others[0].Name != "refs/notes/commits" || r.Others[0].Commit != sha {
		t.Errorf("Others: %+v %v", r.Others, err)
	}
}

func TestEmptyTrash(t *testing.T) {
	h := newHost(t)
	now := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return now }
	mustCreate(t, h, "old")
	if _, err := h.Delete(ctx, "old"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(40 * 24 * time.Hour)
	mustCreate(t, h, "new")
	if _, err := h.Delete(ctx, "new"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.EmptyTrash(ctx, 0); !isKind(err, Invalid) {
		t.Errorf("0 days: %v", err)
	}
	gone, err := h.EmptyTrash(ctx, 30)
	if err != nil || len(gone) != 1 || gone[0] != "old" {
		t.Fatalf("EmptyTrash: %q %v", gone, err)
	}
	if left, _ := h.ListTrash(); len(left) != 1 || left[0].Name != "new" {
		t.Errorf("left: %+v", left)
	}
}
