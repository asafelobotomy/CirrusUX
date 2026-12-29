package githost

import (
	"strings"
	"testing"
)

func TestDeleteRestoreRef(t *testing.T) {
	h := newHost(t)
	mustCreate(t, h, "notes")
	commitFiles(t, h, "notes", map[string]string{"a": "a"}, "One")
	dev := commitOn(t, h, "notes", "dev", map[string]string{"b": "b"}, "Dev")
	work := t.TempDir()
	gitIn(t, work, "clone", "-q", h.path("notes"), ".")
	gitIn(t, work, "tag", "v1")
	gitIn(t, work, "push", "-q", "origin", "v1")

	sha, err := h.DeleteRef(ctx, "notes", "refs/heads/dev")
	if err != nil || sha != dev {
		t.Fatalf("DeleteRef: %q %v (want %s)", sha, err, dev)
	}
	if r, _ := h.Info(ctx, "notes"); len(r.Branches) != 1 {
		t.Errorf("dev still listed: %+v", r.Branches)
	}
	if err := h.RestoreRef(ctx, "notes", "refs/heads/dev", sha); err != nil {
		t.Fatal(err)
	}
	if r, _ := h.Info(ctx, "notes"); len(r.Branches) != 2 {
		t.Errorf("dev not back: %+v", r.Branches)
	}
	if err := h.RestoreRef(ctx, "notes", "refs/heads/dev", sha); !isKind(err, Exists) || err.Error() != "dev already exists (CG-308)" {
		t.Errorf("restore twice: %v", err)
	}
	if _, err := h.DeleteRef(ctx, "notes", "refs/heads/main"); !isKind(err, Denied) || err.Error() != "main is the default branch. Pick another default first (CG-202)" {
		t.Errorf("delete default: %v", err)
	}
	if _, err := h.DeleteRef(ctx, "notes", "refs/heads/x"); !isKind(err, NotFound) {
		t.Errorf("delete missing: %v", err)
	}
	for _, bad := range []string{"refs/remotes/x", "main", "refs/heads/-x", "refs/heads/a..b"} {
		if _, err := h.DeleteRef(ctx, "notes", bad); !isKind(err, Invalid) {
			t.Errorf("DeleteRef(%q): %v", bad, err)
		}
	}

	tagSHA, err := h.DeleteRef(ctx, "notes", "refs/tags/v1")
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := h.Info(ctx, "notes"); len(r.Tags) != 0 {
		t.Errorf("tag still there: %+v", r.Tags)
	}
	if err := h.RestoreRef(ctx, "notes", "refs/tags/v1", tagSHA); err != nil {
		t.Fatal(err)
	}
	if err := h.RestoreRef(ctx, "notes", "refs/tags/v2", "0000000000000000000000000000000000000000"); !isKind(err, NotFound) {
		t.Errorf("restore at a missing commit: %v", err)
	}
}

// A name git itself would refuse to make, or that can't be kept beside
// one that is there, is refused with a code of ours and words that say
// which name is in the way.
func TestNewBranchNames(t *testing.T) {
	h := newHost(t)
	mustCreate(t, h, "notes")
	main := commitFiles(t, h, "notes", map[string]string{"a": "a"}, "One")
	if _, err := h.CreateBranch(ctx, "notes", "feature/one", "main"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"HEAD", ".hidden", "a/.b", "@", "x.lock/y"} {
		if _, err := h.CreateBranch(ctx, "notes", name, "main"); !isKind(err, Invalid) || codeOf(err) != CodeRefName {
			t.Errorf("CreateBranch(%q): %v", name, err)
		}
	}
	if _, err := h.CreateTag(ctx, "notes", "HEAD", "main", "", Tagger{}); codeOf(err) != CodeRefName {
		t.Errorf("a tag called HEAD: %v", err)
	}
	for _, name := range []string{"feature", "feature/one/sub"} {
		_, err := h.CreateBranch(ctx, "notes", name, "main")
		if want := "The name " + name + " can't be used while the branch feature/one exists (CG-308)"; err == nil || err.Error() != want {
			t.Errorf("CreateBranch(%q): %v", name, err)
		}
	}
	if _, err := h.CreateBranch(ctx, "notes", "feature/two", "main"); err != nil {
		t.Errorf("a second branch in the folder: %v", err)
	}
	// Tags clash among themselves only, with or without a message.
	if _, err := h.CreateTag(ctx, "notes", "feature", "main", "", Tagger{}); err != nil {
		t.Errorf("a tag named as a folder of branches: %v", err)
	}
	if _, err := h.CreateTag(ctx, "notes", "feature/v1", "main", "Words", Tagger{Name: "Sam", Email: "sam@example.com"}); codeOf(err) != CodeRefExists {
		t.Errorf("an annotated tag under a tag: %v", err)
	}

	// A branch called HEAD made before this was refused is listed by its
	// own name, and can be deleted.
	gitIn(t, h.path("notes"), "update-ref", "refs/heads/HEAD", main)
	r, err := h.Info(ctx, "notes")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, b := range r.Branches {
		found = found || b.Name == "HEAD"
		if strings.HasPrefix(b.Name, "heads/") {
			t.Errorf("listed as %q", b.Name)
		}
	}
	if !found {
		t.Errorf("HEAD not listed: %+v", r.Branches)
	}
	if _, err := h.DeleteRef(ctx, "notes", "refs/heads/HEAD"); err != nil {
		t.Errorf("deleting the HEAD branch: %v", err)
	}
	if def, err := h.DefaultBranch(ctx, "notes"); err != nil || def != "main" {
		t.Errorf("default branch after: %q %v", def, err)
	}
}
