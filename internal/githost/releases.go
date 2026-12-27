package githost

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"cirrusux/internal/fsutil"
)

// Releases (docs/BUILDS.md): a tag with a title, notes and files to
// download. They are kept inside the repository's own folder, which git
// leaves alone, so they follow it through a rename, a delete and a
// restore, and are backed up with it. Each has a folder there: its
// release.json, and a file for each download.

const (
	releasesDir     = "cirrus-releases"
	maxReleaseTitle = 200
	// MaxReleaseNotes is the longest a release's notes can be.
	MaxReleaseNotes = 100 << 10
	// MaxReleaseFiles is the most files a release offers.
	MaxReleaseFiles = 200
)

// Release is one release of a repository.
type Release struct {
	ID  string `json:"id"`
	Tag string `json:"tag"`
	// Target is where a draft's tag will be made when it is published, if
	// the tag isn't there by then.
	Target string `json:"target,omitempty"`
	// Commit is what the tag named when the release was published.
	Commit string `json:"commit,omitempty"`
	Title  string `json:"title"`
	Notes  string `json:"notes"`
	// NotesWritten: the notes are the ones Notes writes, not a person's.
	NotesWritten bool       `json:"notesWritten,omitempty"`
	Draft        bool       `json:"draft"`
	Prerelease   bool       `json:"prerelease"`
	Who          string     `json:"who"`
	Created      time.Time  `json:"created"`
	Published    *time.Time `json:"published,omitempty"`
	// Build is the build that made it, if one did.
	Build  string         `json:"build,omitempty"`
	Files  []ReleaseFile  `json:"files"`
	GitHub *ReleaseGitHub `json:"github,omitempty"`
	// Aur are the AUR packages of this version (aur.go).
	Aur []AurPackage `json:"aur,omitempty"`
	// Deleted is when it was deleted; it can be put back for keepFor.
	Deleted *time.Time `json:"deleted,omitempty"`
}

// ReleaseFile is one file a release offers.
type ReleaseFile struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Size    int64      `json:"size"`
	SHA256  string     `json:"sha256"`
	Added   time.Time  `json:"added"`
	Who     string     `json:"who"`
	Deleted *time.Time `json:"deleted,omitempty"`
}

// ReleaseGitHub is a release's copy on GitHub: wanted, and how it went.
type ReleaseGitHub struct {
	Want  bool       `json:"want"`
	URL   string     `json:"url,omitempty"`
	Error string     `json:"error,omitempty"`
	At    *time.Time `json:"at,omitempty"`
}

var (
	releaseIDRe  = regexp.MustCompile(`^[0-9a-f]{16}$`)
	prereleaseRe = regexp.MustCompile(`^v?[0-9]+(\.[0-9]+)+-`)
	versionRe    = regexp.MustCompile(`^v?([0-9]{1,9})\.([0-9]{1,9})(?:\.([0-9]{1,9}))?(?:[-+].*)?$`)
)

// IsPrerelease reports whether a tag names a version before a release,
// such as v1.2.0-rc.1.
func IsPrerelease(tag string) bool { return prereleaseRe.MatchString(tag) }

func newReleaseID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (h *Host) releasePath(name, id string) string {
	return filepath.Join(h.path(name), releasesDir, id)
}

func (r Release) check() error {
	if err := validBranch(r.Tag); err != nil {
		return err
	}
	if utf8.RuneCountInString(r.Title) > maxReleaseTitle || strings.ContainsFunc(r.Title, func(c rune) bool { return c < 0x20 || c == 0x7f }) {
		return Errf(CodeReleaseText, "A release's title is one line of up to %d characters", maxReleaseTitle)
	}
	if len(r.Notes) > MaxReleaseNotes || !utf8.ValidString(r.Notes) {
		return Errf(CodeReleaseText, "A release's notes are text of up to %d KB", MaxReleaseNotes>>10)
	}
	return nil
}

func saveRelease(dir string, r Release) error {
	if err := fsutil.WriteJSON(filepath.Join(dir, "release.json"), r, 0o600); err != nil {
		return errSaving("the release", err)
	}
	return nil
}

func errSaving(what string, err error) error {
	slog.Error("git: saving "+what, "code", CodeSave, "err", err)
	return Errf(CodeSave, "Saving %s failed", what)
}

// readReleases reads every release of a repository, deleted ones too.
func (h *Host) readReleases(name string) ([]Release, error) {
	if err := h.need(name); err != nil {
		return nil, err
	}
	dir := filepath.Join(h.path(name), releasesDir)
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var list []Release
	for _, e := range entries {
		if !e.IsDir() || !releaseIDRe.MatchString(e.Name()) {
			continue
		}
		var r Release
		raw, err := os.ReadFile(filepath.Join(dir, e.Name(), "release.json"))
		if err != nil || json.Unmarshal(raw, &r) != nil || r.ID != e.Name() {
			slog.Warn("git: skipping a release that can't be read", "repo", name, "id", e.Name())
			continue
		}
		list = append(list, r)
	}
	slices.SortFunc(list, func(a, b Release) int { return b.when().Compare(a.when()) })
	return list, nil
}

func (r Release) when() time.Time {
	if r.Published != nil {
		return *r.Published
	}
	return r.Created
}

// live is the release as people see it, without its deleted files.
func (r Release) live() Release {
	files := []ReleaseFile{}
	for _, f := range r.Files {
		if f.Deleted == nil {
			files = append(files, f)
		}
	}
	r.Files = files
	return r
}

// Releases is a repository's releases, newest first, drafts included.
func (h *Host) Releases(name string) ([]Release, error) {
	all, err := h.readReleases(name)
	out := []Release{}
	for _, r := range all {
		if r.Deleted == nil {
			out = append(out, r.live())
		}
	}
	return out, err
}

// LatestRelease is the one a "latest" link means: of the published
// releases that aren't pre-releases, the highest version, or the newest
// where the tags aren't versions. ok is false when there is none.
func LatestRelease(list []Release) (latest Release, ok bool) {
	var top [3]int
	versioned := false
	for _, r := range list { // newest first
		if r.Draft || r.Prerelease {
			continue
		}
		v, isVersion := versionOf(r.Tag)
		switch {
		case !ok, isVersion && !versioned, isVersion && slices.Compare(v[:], top[:]) > 0:
			latest, top, versioned, ok = r, v, isVersion, true
		}
	}
	return latest, ok
}

func versionOf(tag string) (v [3]int, ok bool) {
	m := versionRe.FindStringSubmatch(tag)
	if m == nil {
		return v, false
	}
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

// Release is one release, by its id.
func (h *Host) Release(name, id string) (Release, error) {
	return h.findRelease(name, id, func(r Release) bool { return r.ID == id })
}

// ReleaseOf is a tag's release.
func (h *Host) ReleaseOf(name, tag string) (Release, error) {
	return h.findRelease(name, tag, func(r Release) bool { return r.Tag == tag })
}

func (h *Host) findRelease(name, what string, is func(Release) bool) (Release, error) {
	list, err := h.Releases(name)
	if err != nil {
		return Release{}, err
	}
	if i := slices.IndexFunc(list, is); i >= 0 {
		return list[i], nil
	}
	return Release{}, Errf(CodeNoRelease, "There's no release %s in %s", what, name)
}

// AddRelease keeps a new release. A tag has one release at most.
func (h *Host) AddRelease(name string, r Release) (Release, error) {
	if err := r.check(); err != nil {
		return Release{}, err
	}
	unlock, err := h.LockPush(name) // no rename or delete meanwhile
	if err != nil {
		return Release{}, err
	}
	defer unlock()
	h.releaseMu.Lock()
	defer h.releaseMu.Unlock()
	all, err := h.readReleases(name)
	if err != nil {
		return Release{}, err
	}
	if err := freeTag(all, name, r.Tag); err != nil {
		return Release{}, err
	}
	h.pruneReleases(name, all)
	r.ID, r.Created, r.Files, r.Deleted = newReleaseID(), h.now().UTC(), []ReleaseFile{}, nil
	if !r.Draft {
		r.Published = &r.Created
	}
	dir := h.releasePath(name, r.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Release{}, errSaving("the release", err)
	}
	return r, saveRelease(dir, r)
}

func freeTag(all []Release, name, tag string) error {
	if slices.ContainsFunc(all, func(x Release) bool { return x.Deleted == nil && x.Tag == tag }) {
		return Errf(CodeReleaseExists, "%s already has a release for the tag %s", name, tag)
	}
	return nil
}

// ChangeRelease changes a release. change gets it with its deleted files.
func (h *Host) ChangeRelease(name, id string, change func(*Release) error) (Release, error) {
	return h.changeRelease(name, id, false, change)
}

func (h *Host) changeRelease(name, id string, deleted bool, change func(*Release) error) (Release, error) {
	unlock, err := h.LockPush(name)
	if err != nil {
		return Release{}, err
	}
	defer unlock()
	h.releaseMu.Lock()
	defer h.releaseMu.Unlock()
	all, err := h.readReleases(name)
	if err != nil {
		return Release{}, err
	}
	i := slices.IndexFunc(all, func(r Release) bool { return r.ID == id && (r.Deleted != nil) == deleted })
	if i < 0 {
		return Release{}, Errf(CodeNoRelease, "There's no release %s in %s", id, name)
	}
	r := all[i]
	if deleted {
		if err := freeTag(all, name, r.Tag); err != nil {
			return Release{}, err
		}
	}
	if err := change(&r); err != nil {
		return Release{}, err
	}
	if err := r.check(); err != nil {
		return Release{}, err
	}
	if !r.Draft && r.Published == nil {
		now := h.now().UTC()
		r.Published = &now
	}
	if err := saveRelease(h.releasePath(name, id), r); err != nil {
		return Release{}, err
	}
	h.pruneReleases(name, all)
	return r.live(), nil
}

// DeleteRelease takes a release away. Its files are kept for keepFor, so
// that RestoreRelease can put it back. The tag stays.
func (h *Host) DeleteRelease(name, id string) error {
	_, err := h.ChangeRelease(name, id, func(r *Release) error {
		now := h.now().UTC()
		r.Deleted = &now
		return nil
	})
	return err
}

// RestoreRelease puts a deleted release back, unless its tag has another.
func (h *Host) RestoreRelease(name, id string) error {
	_, err := h.changeRelease(name, id, true, func(r *Release) error {
		r.Deleted = nil
		return nil
	})
	return err
}

// pruneReleases removes for good what was deleted longer ago than
// keepFor, and uploads that never finished. The caller holds releaseMu.
func (h *Host) pruneReleases(name string, all []Release) {
	old := func(at *time.Time) bool { return at != nil && h.now().Sub(*at) > keepFor }
	for _, r := range all {
		dir := h.releasePath(name, r.ID)
		if old(r.Deleted) {
			_ = os.RemoveAll(dir)
			continue
		}
		uploads, _ := filepath.Glob(filepath.Join(dir, uploadPrefix+"*"))
		for _, u := range uploads {
			if st, err := os.Stat(u); err == nil && h.now().Sub(st.ModTime()) > 24*time.Hour {
				_ = os.Remove(u)
			}
		}
		if !slices.ContainsFunc(r.Files, func(f ReleaseFile) bool { return old(f.Deleted) }) {
			continue
		}
		// Read again: the caller may just have changed this one.
		raw, err := os.ReadFile(filepath.Join(dir, "release.json"))
		if err != nil || json.Unmarshal(raw, &r) != nil {
			continue
		}
		gone := r.Files
		r.Files = slices.DeleteFunc(slices.Clone(r.Files), func(f ReleaseFile) bool { return old(f.Deleted) })
		if saveRelease(dir, r) == nil {
			for _, f := range gone {
				if old(f.Deleted) {
					_ = os.Remove(filepath.Join(dir, f.ID))
				}
			}
		}
	}
}

// TagCommits is the commit each tag of a repository names.
func (h *Host) TagCommits(ctx context.Context, name string) (map[string]string, error) {
	if err := h.need(name); err != nil {
		return nil, err
	}
	tags, err := h.tags(ctx, name)
	m := make(map[string]string, len(tags))
	for _, t := range tags {
		m[t.Name] = t.Commit
	}
	return m, err
}
