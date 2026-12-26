package githost

import (
	"strings"
	"testing"
)

func TestEditRevertRebase(t *testing.T) {
	h := newHost(t)
	mustCreate(t, h, "notes")
	first := commitFiles(t, h, "notes", map[string]string{"a.txt": "one\ntwo\nthree\n", "dir/b.txt": "b\n"}, "first")
	me := Author{Name: "Owner", Email: "o@example.com"}
	text := func(ref, path string) string {
		b, err := h.Blob(ctx, "notes", ref, path)
		if err != nil {
			t.Fatalf("%s:%s: %v", ref, path, err)
		}
		return b.Text
	}

	// A branch, then an edit on it and a new file.
	if sha, err := h.CreateBranch(ctx, "notes", "work", "main"); err != nil || sha != first {
		t.Fatalf("CreateBranch: %s %v", sha, err)
	}
	if _, err := h.CreateBranch(ctx, "notes", "work", "main"); err == nil {
		t.Error("a branch was made twice")
	}
	old, made, err := h.EditFile(ctx, "notes", "work", "a.txt", []byte("one\ntwo\nthree\nfour\n"), first, "Add four", me)
	if err != nil || old != first || text("work", "a.txt") != "one\ntwo\nthree\nfour\n" || text("main", "a.txt") != "one\ntwo\nthree\n" {
		t.Fatalf("EditFile: %v", err)
	}
	c, _ := h.Commits(ctx, "notes", "work", "", 1)
	if c[0].SHA != made || c[0].Subject != "Add four" || c[0].Author != "Owner" {
		t.Errorf("the commit: %+v", c[0])
	}
	if _, _, err := h.EditFile(ctx, "notes", "work", "new/c.txt", []byte("c\n"), made, "Add c", me); err != nil || text("work", "new/c.txt") != "c\n" {
		t.Fatalf("a new file: %v", err)
	}
	for what, err := range map[string]error{
		"a stale edit":     second(h.EditFile(ctx, "notes", "work", "a.txt", []byte("x\n"), first, "m", me)),
		"no change":        second(h.EditFile(ctx, "notes", "main", "a.txt", []byte("one\ntwo\nthree\n"), "", "m", me)),
		"a binary":         second(h.EditFile(ctx, "notes", "main", "a.txt", []byte("a\x00b"), "", "m", me)),
		"no message":       second(h.EditFile(ctx, "notes", "main", "a.txt", []byte("x\n"), "", " ", me)),
		"a path out":       second(h.EditFile(ctx, "notes", "main", "../x", []byte("x\n"), "", "m", me)),
		"git's own folder": second(h.EditFile(ctx, "notes", "main", "x/.git", []byte("x\n"), "", "m", me)),
		"under a file":     second(h.EditFile(ctx, "notes", "main", "a.txt/x", []byte("x\n"), "", "m", me)),
		"no name":          second(h.EditFile(ctx, "notes", "main", "a.txt", []byte("x\n"), "", "m", Author{})),
		"no such branch":   second(h.EditFile(ctx, "notes", "nope", "a.txt", []byte("x\n"), "", "m", me)),
	} {
		if err == nil {
			t.Errorf("%s was taken", what)
		}
	}

	// main moves on; work is replayed on top of it, its commits kept in order and by their author.
	if _, _, err := h.EditFile(ctx, "notes", "main", "dir/b.txt", []byte("b2\n"), "", "Change b", Author{Name: "Other", Email: "x@example.com"}); err != nil {
		t.Fatal(err)
	}
	was, now, err := h.Rebase(ctx, "notes", "work", "main", Author{Name: "Rebaser", Email: "r@example.com"})
	if err != nil || was == now {
		t.Fatalf("Rebase: %v", err)
	}
	if text("work", "dir/b.txt") != "b2\n" || text("work", "a.txt") != "one\ntwo\nthree\nfour\n" || text("work", "new/c.txt") != "c\n" {
		t.Error("the rebased branch lacks something")
	}
	cs, _ := h.Commits(ctx, "notes", "work", "", 1)
	if len(cs) != 4 || cs[0].Subject != "Add c" || cs[1].Subject != "Add four" || cs[2].Subject != "Change b" || cs[0].Author != "Owner" {
		t.Errorf("the history after: %+v", cs)
	}
	if _, _, err := h.Rebase(ctx, "notes", "work", "main", me); codeOf(err) != CodeSetting {
		t.Errorf("a second rebase: %v", err)
	}

	// Taking back the commit that added "four".
	_, _, err = h.Revert(ctx, "notes", "work", cs[1].SHA, me)
	if err != nil || text("work", "a.txt") != "one\ntwo\nthree\n" || text("work", "new/c.txt") != "c\n" {
		t.Fatalf("Revert: %v", err)
	}
	if c, _ := h.Commits(ctx, "notes", "work", "", 1); !strings.HasPrefix(c[0].Subject, `Revert "Add four"`) {
		t.Errorf("the revert's commit: %+v", c[0])
	}
	// A commit later lines were built on can't be taken back; nor one that isn't on the branch.
	_, m1, _ := h.EditFile(ctx, "notes", "main", "a.txt", []byte("ONE\ntwo\nthree\n"), "", "Shout", me)
	if _, _, err := h.EditFile(ctx, "notes", "main", "a.txt", []byte("ONE!\ntwo\nthree\n"), "", "Shout more", me); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.Revert(ctx, "notes", "main", m1, me); codeOf(err) != CodeMergeClash {
		t.Errorf("a revert that clashes: %v", err)
	}
	if _, _, err := h.Revert(ctx, "notes", "work", m1, me); codeOf(err) != CodeSetting {
		t.Errorf("a revert of a commit elsewhere: %v", err)
	}
	if _, _, err := h.Revert(ctx, "notes", "main", first, me); codeOf(err) != CodeSetting {
		t.Errorf("a revert of the first commit: %v", err)
	}
	// work and main now clash in a.txt? No: work's own commits no longer touch it. A branch that does is refused whole.
	h.CreateBranch(ctx, "notes", "clash", first)
	h.EditFile(ctx, "notes", "clash", "a.txt", []byte("uno\ntwo\nthree\n"), "", "Spanish", me)
	before, _ := h.Commit(ctx, "notes", "clash")
	if _, _, err := h.Rebase(ctx, "notes", "clash", "main", me); codeOf(err) != CodeMergeClash {
		t.Errorf("a rebase that clashes: %v", err)
	}
	if after, _ := h.Commit(ctx, "notes", "clash"); after != before {
		t.Error("a refused rebase moved the branch")
	}
}

func second(_, _ string, err error) error { return err }
