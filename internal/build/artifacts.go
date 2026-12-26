package build

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
)

// Artifacts are the files a pipeline asks to keep when its build ends
// (artifacts: in the pipeline file). The helper packs them from the
// workspace, the agent sends the pack to the gateway, and the panel offers
// it as a download (docs/BUILDS.md).

const (
	MaxArtifactPaths = 20
	// MaxArtifactFiles is the most files one build keeps.
	MaxArtifactFiles = 5000
)

// ArtifactsFile is the pack's name in a build's folder on the server.
const ArtifactsFile = "artifacts.tar.gz"

// Artifacts is what a build kept: how many files, and the pack's size.
type Artifacts struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

// A path in the workspace, with * and ? for parts of a name.
var artifactRe = regexp.MustCompile(`^[A-Za-z0-9._*?-][A-Za-z0-9._*? /+@-]{0,199}$`)

func checkArtifacts(list []string) error { return checkPaths("artifacts", list) }

func checkPaths(what string, list []string) error {
	if len(list) > MaxArtifactPaths {
		return fmt.Errorf("%s: up to %d", what, MaxArtifactPaths)
	}
	for _, a := range list {
		clean := strings.TrimSuffix(a, "/")
		if !artifactRe.MatchString(clean) || slices.Contains(strings.Split(clean, "/"), "..") || strings.Contains(clean, "//") {
			return fmt.Errorf("%s: %q isn't a file or folder in the repository, such as dist or build/*.tar.gz", what, a)
		}
	}
	return nil
}

// ErrArtifactsTooLarge is Collect's answer when the files are over its limit.
var ErrArtifactsTooLarge = fmt.Errorf("the files are over the size limit")

// Collect packs the files under dir that patterns name into w, as a
// gzipped tar. Folders are taken whole. Only regular files are kept; links
// are left out, and nothing outside dir is read, whatever the build left
// there (the caller is root; the workspace is not to be trusted). It
// stops with ErrArtifactsTooLarge once the files add up to more than
// maxBytes, or number more than MaxArtifactFiles.
func Collect(dir string, patterns []string, w io.Writer, maxBytes int64) (files int, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	names, err := matchFiles(root, patterns)
	if err != nil {
		return 0, fmt.Errorf("artifacts: %v", err)
	}
	if len(names) > MaxArtifactFiles {
		return 0, ErrArtifactsTooLarge
	}
	zw := gzip.NewWriter(w)
	tw := tar.NewWriter(zw)
	var total int64
	for _, name := range names {
		n, err := packFile(root, tw, name, maxBytes-total)
		if err != nil {
			return 0, err
		}
		total += n
	}
	if err := tw.Close(); err != nil {
		return 0, err
	}
	return len(names), zw.Close()
}

// matchFiles names the regular files under root that patterns name, sorted,
// each once. Folders are taken whole; links are left out.
func matchFiles(root *os.Root, patterns []string) ([]string, error) {
	fsys := root.FS()
	var names []string
	seen := map[string]bool{}
	for _, p := range patterns {
		matches, err := fs.Glob(fsys, strings.TrimSuffix(p, "/"))
		if err != nil {
			return nil, fmt.Errorf("%q: %v", p, err)
		}
		for _, m := range matches {
			if fi, err := root.Lstat(m); err != nil || fi.Mode()&fs.ModeSymlink != 0 {
				continue
			}
			_ = fs.WalkDir(fsys, m, func(name string, d fs.DirEntry, err error) error {
				if err == nil && d.Type().IsRegular() && !seen[name] {
					seen[name] = true
					names = append(names, name)
				}
				return nil
			})
		}
	}
	slices.Sort(names)
	return names, nil
}

// packFile adds one regular file to tw, refusing one over left bytes.
func packFile(root *os.Root, tw *tar.Writer, name string, left int64) (int64, error) {
	f, err := root.Open(name)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if !fi.Mode().IsRegular() {
		return 0, nil
	}
	if fi.Size() > left {
		return 0, ErrArtifactsTooLarge
	}
	mode := int64(0o644)
	if fi.Mode()&0o111 != 0 {
		mode = 0o755
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: mode, Size: fi.Size(), ModTime: fi.ModTime()}); err != nil {
		return 0, err
	}
	// Exactly the size the header gave, whatever the file does meanwhile.
	n, err := io.CopyN(tw, f, fi.Size())
	return n, err
}
