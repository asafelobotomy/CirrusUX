package githost

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// A build's source (docs/BUILDS.md): one .tar.gz holding the commit's
// files, then any other repositories the pipeline asks for, each in its
// own folder, then a .git folder if the pipeline asks for history.

// SourceSpec says what goes into a build's source.
type SourceSpec struct {
	Repo, Commit string
	// Depth is how many commits of history the .git folder holds: 0 for
	// no .git folder, a negative number for all of every branch and tag.
	Depth int
	Extra []ExtraSource
}

// ExtraSource is another repository, at Ref, under the folder Path.
type ExtraSource struct{ Repo, Ref, Path string }

// Source writes a build's source to w.
func (h *Host) Source(ctx context.Context, spec SourceSpec, w io.Writer) error {
	ctx, cancel := context.WithTimeout(ctx, bulkTimeout)
	defer cancel()
	sha, empty, err := h.resolve(ctx, spec.Repo, spec.Commit)
	if err != nil {
		return err
	}
	if empty {
		return Errf(CodeEmpty, "There's nothing to build yet")
	}
	// The .git folder is made before anything is written, so a history that
	// can't be had is told as such, not as a source that ends too early.
	gitDir := ""
	if spec.Depth != 0 {
		if gitDir, err = h.makeGitDir(ctx, spec.Repo, sha, spec.Depth); err != nil {
			return err
		}
		defer os.RemoveAll(gitDir)
	}
	zw := gzip.NewWriter(w)
	tw := tar.NewWriter(zw)
	if err := h.addArchive(ctx, tw, spec.Repo, sha, ""); err != nil {
		return err
	}
	for _, x := range spec.Extra {
		xsha, empty, err := h.resolve(ctx, x.Repo, x.Ref)
		if err != nil {
			return err
		}
		if empty {
			return Errf(CodeEmpty, "%s has no commits yet", x.Repo)
		}
		if err := h.addArchive(ctx, tw, x.Repo, xsha, strings.Trim(x.Path, "/")+"/"); err != nil {
			return err
		}
	}
	if gitDir != "" {
		if err := addGitDir(tw, gitDir); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return zw.Close()
}

// addArchive copies `git archive` of a commit into tw, under prefix.
func (h *Host) addArchive(ctx context.Context, tw *tar.Writer, name, sha, prefix string) error {
	args := []string{"archive", "--format=tar"}
	if prefix != "" {
		args = append(args, "--prefix="+prefix)
	}
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := h.runIn(ctx, h.path(name), pw, append(args, sha)...)
		pw.CloseWithError(err)
		done <- err
	}()
	err := copyTar(tw, tar.NewReader(pr))
	if err == nil {
		// git pads the end of its archive; take that too, so it can finish.
		_, err = io.Copy(io.Discard, pr)
	}
	_ = pr.CloseWithError(err)
	if gerr := <-done; gerr != nil {
		return gerr
	}
	return err
}

func copyTar(tw *tar.Writer, tr *tar.Reader) error {
	for {
		hd, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch hd.Typeflag {
		case tar.TypeReg, tar.TypeDir, tar.TypeSymlink:
		default:
			continue // git's note of the commit ID, and anything else
		}
		out := &tar.Header{Name: hd.Name, Typeflag: hd.Typeflag, Mode: hd.Mode, Size: hd.Size, Linkname: hd.Linkname, ModTime: hd.ModTime}
		if err := tw.WriteHeader(out); err != nil {
			return err
		}
		if hd.Typeflag == tar.TypeReg {
			if _, err := io.Copy(tw, tr); err != nil {
				return err
			}
		}
	}
}

// makeGitDir makes a scratch folder whose .git folder makes the unpacked
// source a checkout of sha: its history (depth commits, or all of it), and
// an index that matches the files, so `git status` is clean and `git
// ls-files` lists them. It is made by fetching from the repository;
// nothing from the repository runs. The caller removes the folder.
func (h *Host) makeGitDir(ctx context.Context, name, sha string, depth int) (tmp string, err error) {
	if tmp, err = os.MkdirTemp(h.home, "source-*"); err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(tmp)
		}
	}()
	git := func(args ...string) error {
		b := box{write: []string{tmp}, read: []string{h.path(name)}}
		return h.execBox(ctx, b, tmp, nil, &limitWriter{n: 1 << 20}, nil, args...)
	}
	from := "file://" + h.path(name)
	fetch := []string{"-c", "protocol.file.allow=always", "-c", "uploadpack.allowAnySHA1InWant=true", "fetch", "--quiet", "--no-write-fetch-head"}
	if depth > 0 {
		fetch = append(fetch, "--depth="+strconv.Itoa(depth), "--no-tags", from, sha)
	} else {
		// sha by itself too: what a pull request would merge is on no
		// branch while its builds run.
		fetch = append(fetch, "--tags", from, "+refs/heads/*:refs/heads/*", sha)
	}
	for _, args := range [][]string{
		{"init", "--quiet", "--initial-branch=build", "."},
		fetch,
		{"update-ref", "--no-deref", "HEAD", sha},
		{"read-tree", sha},
	} {
		if err := git(args...); err != nil {
			return tmp, err
		}
	}
	return tmp, nil
}

// addGitDir copies the .git folder in tmp into tw.
func addGitDir(tw *tar.Writer, tmp string) error {
	root := filepath.Join(tmp, ".git")
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(tmp, p)
		rel = filepath.ToSlash(rel)
		switch {
		case d.IsDir():
			if d.Name() == "hooks" {
				return fs.SkipDir
			}
			return tw.WriteHeader(&tar.Header{Name: rel + "/", Typeflag: tar.TypeDir, Mode: 0o755})
		case !d.Type().IsRegular():
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		if err := tw.WriteHeader(&tar.Header{Name: rel, Typeflag: tar.TypeReg, Mode: 0o644, Size: fi.Size(), ModTime: fi.ModTime()}); err != nil {
			return err
		}
		_, err = io.CopyN(tw, f, fi.Size())
		return err
	})
}
