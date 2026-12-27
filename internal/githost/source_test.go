package githost

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// unpack writes a source into a folder, as the server's helper does.
func unpack(t *testing.T, src []byte) string {
	t.Helper()
	dir := t.TempDir()
	zr, err := gzip.NewReader(bytes.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	for {
		hd, err := tr.Next()
		if err == io.EOF {
			return dir
		}
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, hd.Name)
		switch hd.Typeflag {
		case tar.TypeDir:
			os.MkdirAll(p, 0o755)
		case tar.TypeReg:
			os.MkdirAll(filepath.Dir(p), 0o755)
			body, _ := io.ReadAll(tr)
			if err := os.WriteFile(p, body, 0o644); err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatalf("%s: unexpected entry type %c", hd.Name, hd.Typeflag)
		}
	}
}

func TestSourceWithHistoryAndOtherRepositories(t *testing.T) {
	h := newHost(t)
	mustCreate(t, h, "app")
	mustCreate(t, h, "kit")
	commitFiles(t, h, "app", map[string]string{"a.txt": "one"}, "First")
	sha := commitFiles(t, h, "app", map[string]string{"a.txt": "two", "src/main.c": "int main;"}, "Second")
	commitFiles(t, h, "kit", map[string]string{"check.sh": "echo kit v1"}, "Kit one")
	work := t.TempDir()
	gitIn(t, work, "clone", "-q", h.path("kit"), ".")
	gitIn(t, work, "tag", "v1")
	gitIn(t, work, "push", "-q", "origin", "v1")
	commitFiles(t, h, "kit", map[string]string{"check.sh": "echo kit v2"}, "Kit two")

	// Plain: the files, no .git folder.
	var plain bytes.Buffer
	if err := h.Source(ctx, SourceSpec{Repo: "app", Commit: sha}, &plain); err != nil {
		t.Fatal(err)
	}
	dir := unpack(t, plain.Bytes())
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "two" {
		t.Errorf("a.txt = %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
		t.Error("a plain source has a .git folder")
	}

	// With history, and the kit at its tag in its own folder.
	var full bytes.Buffer
	spec := SourceSpec{Repo: "app", Commit: sha, Depth: 50, Extra: []ExtraSource{{Repo: "kit", Ref: "v1", Path: "deps/kit"}}}
	if err := h.Source(ctx, spec, &full); err != nil {
		t.Fatal(err)
	}
	dir = unpack(t, full.Bytes())
	if b, _ := os.ReadFile(filepath.Join(dir, "deps/kit/check.sh")); string(b) != "echo kit v1" {
		t.Errorf("the kit at v1 = %q", b)
	}
	if got := gitIn(t, dir, "rev-parse", "HEAD"); got != sha {
		t.Errorf("HEAD = %s, want %s", got, sha)
	}
	if got := gitIn(t, dir, "log", "--format=%s"); got != "Second\nFirst" {
		t.Errorf("history = %q", got)
	}
	if got := gitIn(t, dir, "ls-files"); got != "a.txt\nsrc/main.c" {
		t.Errorf("ls-files = %q", got)
	}
	// Only what the pipeline added shows as new; the commit's files are clean.
	if got := gitIn(t, dir, "status", "--porcelain"); got != "?? deps/" {
		t.Errorf("status = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git/hooks")); !os.IsNotExist(err) {
		t.Error("the .git folder brings hooks")
	}
	if ents, _ := filepath.Glob(filepath.Join(h.home, "source-*")); len(ents) != 0 {
		t.Errorf("scratch folders left behind: %v", ents)
	}

	// All of the history brings the tags and branches.
	gitIn(t, work, "remote", "add", "app", h.path("app"))
	gitIn(t, work, "fetch", "-q", "app")
	gitIn(t, work, "tag", "v0.1.0", "app/main~1")
	gitIn(t, work, "push", "-q", "app", "v0.1.0")
	var all bytes.Buffer
	if err := h.Source(ctx, SourceSpec{Repo: "app", Commit: sha, Depth: -1}, &all); err != nil {
		t.Fatal(err)
	}
	dir = unpack(t, all.Bytes())
	if got := gitIn(t, dir, "describe", "--tags"); !strings.HasPrefix(got, "v0.1.0-1-g") {
		t.Errorf("describe = %q", got)
	}

	// So does all the history of a commit on no branch, as what a waiting
	// pull request would merge is.
	gitIn(t, work, "checkout", "-q", "--detach", "app/main")
	gitIn(t, work, "commit", "-q", "--allow-empty", "-m", "Merged")
	merged := gitIn(t, work, "rev-parse", "HEAD")
	gitIn(t, h.path("app"), "fetch", "-q", work, "HEAD:refs/cirrus/pr/1/merge")
	all.Reset()
	if err := h.Source(ctx, SourceSpec{Repo: "app", Commit: merged, Depth: -1}, &all); err != nil {
		t.Fatal(err)
	}
	dir = unpack(t, all.Bytes())
	if got := gitIn(t, dir, "log", "--format=%s"); got != "Merged\nSecond\nFirst" {
		t.Errorf("the merge's history = %q", got)
	}

	// A repository or ref that isn't there is refused.
	for _, x := range []ExtraSource{{Repo: "missing", Path: "x"}, {Repo: "kit", Ref: "v9", Path: "x"}} {
		if err := h.Source(ctx, SourceSpec{Repo: "app", Commit: sha, Extra: []ExtraSource{x}}, io.Discard); err == nil {
			t.Errorf("source %+v was accepted", x)
		}
	}
}
