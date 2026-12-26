package githost

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func codeOf(err error) Code {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func relHost(t *testing.T) (*Host, string) {
	t.Helper()
	h := newHost(t)
	mustCreate(t, h, "notes")
	return h, commitFiles(t, h, "notes", map[string]string{"a.txt": "1"}, "First")
}

func TestCreateTag(t *testing.T) {
	h, first := relHost(t)
	second := commitFiles(t, h, "notes", map[string]string{"a.txt": "2"}, "Second")
	by := Tagger{"Sam <x>\nY", "sam@example.com"}
	if sha, err := h.CreateTag(ctx, "notes", "v1.0.0", first, "The first\n\n# not a comment", by); err != nil || sha != first {
		t.Fatalf("annotated: %s %v", sha, err)
	}
	if sha, err := h.CreateTag(ctx, "notes", "plain", "main", "", by); err != nil || sha != second {
		t.Fatalf("plain: %s %v", sha, err)
	}
	if got := gitIn(t, h.path("notes"), "for-each-ref", "--format=%(contents)", "refs/tags/v1.0.0"); got != "The first\n\n# not a comment" {
		t.Errorf("message: %q", got)
	}
	r, err := h.Info(ctx, "notes")
	if err != nil || len(r.Tags) != 2 {
		t.Fatalf("tags: %+v %v", r.Tags, err)
	}
	for _, tag := range r.Tags {
		switch tag.Name {
		case "v1.0.0":
			if !tag.Annotated || tag.Commit != first || tag.Subject != "The first" || tag.Tagger != "Sam xY" || tag.Signed {
				t.Errorf("v1.0.0: %+v", tag)
			}
		case "plain":
			if tag.Annotated || tag.Commit != second || tag.Subject != "" {
				t.Errorf("plain: %+v", tag)
			}
		}
	}
	for _, c := range []struct {
		tag, target, message string
		want                 Code
	}{
		{"v1.0.0", "", "", CodeRefExists}, {"v1.0.0", "", "again", CodeRefExists}, {"-d", "", "", CodeRefName}, {"a b", "", "x", CodeRefName},
		{"new", "nowhere", "", CodeNoRef}, {"new", "--all", "", CodeRefName}, {"new", "", strings.Repeat("x", maxTagMessage+1), CodeSetting},
	} {
		if _, err := h.CreateTag(ctx, "notes", c.tag, c.target, c.message, by); codeOf(err) != c.want {
			t.Errorf("%q at %q: %v, want %s", c.tag, c.target, err, c.want)
		}
	}
	mustCreate(t, h, "bare")
	if _, err := h.CreateTag(ctx, "bare", "v1", "", "", by); codeOf(err) != CodeEmpty {
		t.Errorf("an empty repository: %v", err)
	}
}

func TestNotes(t *testing.T) {
	h, first := relHost(t)
	notes := func(ref, tag string) string {
		t.Helper()
		s, err := h.Notes(ctx, "notes", ref, tag)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := notes("", "v1.0.0"); !strings.HasPrefix(got, "The first release.") || !strings.Contains(got, "- First (") {
		t.Errorf("first: %q", got)
	}
	h.Tag(ctx, "notes", "v1.0.0", first)
	rc := commitFiles(t, h, "notes", map[string]string{"a.txt": "2"}, "Second")
	h.Tag(ctx, "notes", "v1.1.0-rc.1", rc)
	last := commitFiles(t, h, "notes", map[string]string{"a.txt": "3"}, "Third")
	h.Tag(ctx, "notes", "v1.1.0", last) // the release's own tag isn't the one before it
	if got := notes("v1.1.0", "v1.1.0"); !strings.HasPrefix(got, "Changes since v1.0.0:") || !strings.Contains(got, "- Second (") || !strings.Contains(got, "- Third (") || strings.Contains(got, "First") {
		t.Errorf("a full release: %q", got)
	}
	if got := notes(last, "v1.1.0-rc.2"); !strings.HasPrefix(got, "Changes since v1.1.0-rc.1:") || strings.Contains(got, "Second") {
		t.Errorf("a pre-release: %q", got)
	}
}

func TestReleaseLife(t *testing.T) {
	h, sha := relHost(t)
	now := time.Now()
	h.now = func() time.Time { return now }
	add := func(r Release) (Release, error) { return h.AddRelease("notes", r) }
	r, err := add(Release{Tag: "v1.0.0", Commit: sha, Title: "One", Who: "sam"})
	if err != nil || r.Published == nil {
		t.Fatalf("add: %+v %v", r, err)
	}
	if _, err := add(Release{Tag: "v1.0.0"}); codeOf(err) != CodeReleaseExists {
		t.Errorf("a second for the tag: %v", err)
	}
	if _, err := add(Release{Tag: "v2", Title: "a\nb"}); codeOf(err) != CodeReleaseText {
		t.Errorf("a title of two lines: %v", err)
	}
	if _, err := add(Release{Tag: "../x"}); codeOf(err) != CodeRefName {
		t.Errorf("a bad tag: %v", err)
	}

	f, err := h.AddReleaseFile("notes", r.ID, "app 1.bin", "sam", strings.NewReader("hello"))
	if err != nil || f.Size != 5 || f.SHA256 != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
		t.Fatalf("file: %+v %v", f, err)
	}
	for name, want := range map[string]Code{"app 1.bin": CodeReleaseFileExists, "a/b": CodeReleaseFileName, "..": CodeReleaseFileName, ".x": CodeReleaseFileName, "": CodeReleaseFileName, "a\nb": CodeReleaseFileName} {
		if _, err := h.AddReleaseFile("notes", r.ID, name, "sam", strings.NewReader("x")); codeOf(err) != want {
			t.Errorf("file %q: %v, want %s", name, err, want)
		}
	}
	// Half a file isn't kept, nor what came of it.
	if _, err := h.AddReleaseFile("notes", r.ID, "half", "sam", io.MultiReader(strings.NewReader("ha"), iotest.ErrReader(errors.New("gone")))); codeOf(err) != CodeReleaseUpload {
		t.Errorf("half: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(h.releasePath("notes", r.ID), uploadPrefix+"*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}

	// It follows the repository through a rename and a delete.
	if err := h.Rename(ctx, "notes", "diary"); err != nil {
		t.Fatal(err)
	}
	id, err := h.Delete(ctx, "diary")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Restore(ctx, id); err != nil {
		t.Fatal(err)
	}
	read := func() string {
		r, err := h.ReleaseOf("diary", "v1.0.0")
		if err != nil {
			return string(codeOf(err))
		}
		f, _, err := h.OpenReleaseFile("diary", r, "app 1.bin")
		if err != nil {
			return string(codeOf(err))
		}
		defer f.Close()
		b, _ := io.ReadAll(f)
		return string(b)
	}
	if got := read(); got != "hello" {
		t.Fatalf("after a rename and a restore: %q", got)
	}

	// Deleting a file, and a release, can be undone.
	step := func(err error, want string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if got := read(); got != want {
			t.Errorf("read %q, want %q", got, want)
		}
	}
	step(h.DeleteReleaseFile("diary", r.ID, "app 1.bin"), string(CodeNoReleaseFile))
	step(h.RestoreReleaseFile("diary", r.ID, "app 1.bin"), "hello")
	step(h.DeleteRelease("diary", r.ID), string(CodeNoRelease))
	step(h.RestoreRelease("diary", r.ID), "hello")
	step(h.DeleteRelease("diary", r.ID), string(CodeNoRelease))
	other, err := h.AddRelease("diary", Release{Tag: "v1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.RestoreRelease("diary", r.ID); codeOf(err) != CodeReleaseExists {
		t.Errorf("restored over another: %v", err)
	}
	// After thirty days it goes for good, at the next change.
	g, _ := h.AddReleaseFile("diary", other.ID, "b", "sam", strings.NewReader("b"))
	h.DeleteReleaseFile("diary", other.ID, "b")
	now = now.Add(keepFor + time.Hour)
	if _, err := h.ChangeRelease("diary", other.ID, func(r *Release) error { r.Title = "New"; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{h.releasePath("diary", r.ID), filepath.Join(h.releasePath("diary", other.ID), g.ID)} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", p, err)
		}
	}
	if o, err := h.Release("diary", other.ID); err != nil || o.Title != "New" {
		t.Errorf("the one that stays: %+v %v", o, err)
	}
}

func TestLatestRelease(t *testing.T) {
	r := func(tag string) Release { return Release{Tag: tag} }
	for _, c := range []struct {
		list []Release // newest first
		want string
	}{
		{nil, ""},
		{[]Release{r("v1.0.9"), r("v1.10.0"), r("v1.9.0")}, "v1.10.0"},
		{[]Release{r("nightly"), r("v1.0")}, "v1.0"},
		{[]Release{r("spring"), r("winter")}, "spring"},
		{[]Release{{Tag: "v3.0.0", Draft: true}, {Tag: "v2.0.0-rc.1", Prerelease: true}, r("v1.0.0")}, "v1.0.0"},
		{[]Release{{Tag: "v2.0.0-rc.1", Prerelease: true}}, ""},
	} {
		if got, ok := LatestRelease(c.list); got.Tag != c.want || ok != (c.want != "") {
			t.Errorf("%v: %q %v, want %q", c.list, got.Tag, ok, c.want)
		}
	}
	for tag, want := range map[string]bool{"v1.2.0-rc.1": true, "1.0-beta": true, "v1.2.0": false, "app-1.0": false, "2026-12-26": false} {
		if IsPrerelease(tag) != want {
			t.Errorf("%s: pre-release %v", tag, !want)
		}
	}
}
