package githost

import (
	"strings"
	"testing"
)

func TestSearch(t *testing.T) {
	h := newHost(t)
	mustCreate(t, h, "notes")
	mustCreate(t, h, "other")
	mustCreate(t, h, "empty")
	sha := commitFiles(t, h, "notes", map[string]string{
		"README.md":     "Hello\nThe Needle is here\n",
		"src/needle.go": "package x\n",
		"-odd":          "a needle in a file with a dash\n",
		"bin.dat":       "needle\x00\x01",
	}, "first")
	commitFiles(t, h, "other", map[string]string{"a.txt": "nothing to see\n"}, "first")

	f, err := h.Search(ctx, " needle ", "")
	if err != nil || f.Partial || len(f.Repos) != 1 || f.Repos[0].Repo != "notes" || f.Repos[0].Commit != sha || f.Repos[0].Branch != "main" {
		t.Fatalf("Search: %+v %v", f, err)
	}
	got := map[string]Match{}
	for _, m := range f.Repos[0].Matches {
		got[m.Path+":"+strings.Repeat("L", min(m.Line, 1))] = m
	}
	if m := got["README.md:L"]; m.Line != 2 || m.Text != "The Needle is here" {
		t.Errorf("a line, whatever its case: %+v", got)
	}
	if _, ok := got["src/needle.go:"]; !ok {
		t.Errorf("a file by its name: %+v", got)
	}
	if _, ok := got["-odd:L"]; !ok {
		t.Errorf("a file whose name starts with a dash: %+v", got)
	}
	if _, ok := got["bin.dat:L"]; ok {
		t.Errorf("a binary file was searched: %+v", got)
	}
	// Words that look like options or patterns are only words.
	for _, q := range []string{"--help", "-e", ".*", "[a-z]+"} {
		if f, err := h.Search(ctx, q, "notes"); err != nil || len(f.Repos) != 0 {
			t.Errorf("%q: %+v %v", q, f, err)
		}
	}
	if _, err := h.Search(ctx, "x", ""); !isKind(err, Invalid) {
		t.Errorf("one letter: %v", err)
	}
	if _, err := h.Search(ctx, "needle", "nothing"); !isKind(err, NotFound) {
		t.Errorf("a repository that isn't there: %v", err)
	}
	if f, err := h.Search(ctx, "needle", "empty"); err != nil || len(f.Repos) != 0 {
		t.Errorf("an empty repository: %+v %v", f, err)
	}
}

func TestBlame(t *testing.T) {
	h := newHost(t)
	mustCreate(t, h, "notes")
	one := commitFiles(t, h, "notes", map[string]string{"a.txt": "first\nsecond\nthird\n", "bin.dat": "\x00\x01"}, "Write three lines")
	two := commitFiles(t, h, "notes", map[string]string{"a.txt": "first\nchanged\nthird\n"}, "Change the middle")
	b, err := h.Blame(ctx, "notes", "", "a.txt")
	if err != nil || len(b.Spans) != 3 {
		t.Fatalf("Blame: %+v %v", b, err)
	}
	want := []BlameSpan{{one, 1}, {two, 1}, {one, 1}}
	for i, s := range b.Spans {
		if s != want[i] {
			t.Errorf("span %d: %+v, want %+v", i, s, want[i])
		}
	}
	if c := b.Commits[two]; c.Author != "Test" || c.Subject != "Change the middle" || c.Time.IsZero() {
		t.Errorf("the commit beside its line: %+v", c)
	}
	// At the older commit, all three lines are its own.
	if b, err := h.Blame(ctx, "notes", one, "a.txt"); err != nil || len(b.Spans) != 1 || b.Spans[0] != (BlameSpan{one, 3}) {
		t.Errorf("at the first commit: %+v %v", b, err)
	}
	if _, err := h.Blame(ctx, "notes", "", "bin.dat"); !isKind(err, Invalid) {
		t.Errorf("a binary file: %v", err)
	}
	if _, err := h.Blame(ctx, "notes", "", "missing.txt"); !isKind(err, NotFound) {
		t.Errorf("a file that isn't there: %v", err)
	}
}
