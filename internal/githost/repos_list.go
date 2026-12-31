package githost

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/fsutil"
)

// Names is the name of every repository, sorted.
func (h *Host) Names() ([]string, error) {
	entries, err := os.ReadDir(h.Dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".git")
		if ok && e.IsDir() && ValidName(name) == nil {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}

// List is every repository, by name. One that git can't read, because it
// is damaged, is still listed, as Unreadable, with what is known of it:
// the others must stay reachable, and so must what its health check said.
func (h *Host) List(ctx context.Context) ([]Summary, error) {
	names, err := h.Names()
	if err != nil {
		return nil, err
	}
	list := make([]Summary, len(names))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			var err error
			if list[i], err = h.summary(ctx, name); err != nil {
				list[i].Unreadable = true
			}
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, Errf(CodeTimeout, "git took too long and was stopped")
	}
	return list, nil
}

func (h *Host) summary(ctx context.Context, name string) (Summary, error) {
	p := h.path(name)
	s := Summary{Name: name, Size: h.size(p), Health: h.ReadHealth(name)}
	if b, err := os.ReadFile(filepath.Join(p, "description")); err == nil {
		d := strings.TrimSpace(string(b))
		if !strings.HasPrefix(d, "Unnamed repository;") {
			s.Description = d
		}
	}
	out, err := h.run(ctx, p, 4096, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return s, err
	}
	s.DefaultBranch = strings.TrimSpace(string(out))
	out, err = h.run(ctx, p, 4096, "for-each-ref", "--sort=-committerdate", "--count=1", "--format=%(committerdate:unix)", "refs/heads")
	if err != nil {
		return s, err
	}
	if t, ok := unixTime(strings.TrimSpace(string(out))); ok {
		s.LastCommit = &t
	} else {
		s.Empty = true
	}
	return s, nil
}

// The years a time can have in JSON, 1 to 9999, in Unix seconds.
const minUnix, maxUnix = -62135596800, 253402300799

// unixTime reads a time git printed. A commit can carry any date at all, and
// one JSON can't hold would leave the whole answer it is in empty (the list
// of every repository, for one), so it is kept within those years.
func unixTime(s string) (time.Time, bool) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(min(max(n, minUnix), maxUnix), 0).UTC(), true
}

// sizeTTL is how long a folder's size is kept. A push shows up in the
// list's size after that long at most.
const sizeTTL = 60 * time.Second

type sizeEntry struct {
	n  int64
	at time.Time
}

// size is dirSize, remembered for sizeTTL so a listing doesn't walk
// every repository each time.
func (h *Host) size(p string) int64 {
	h.mu.Lock()
	e, ok := h.sizes[p]
	h.mu.Unlock()
	if ok && h.now().Sub(e.at) < sizeTTL {
		return e.n
	}
	n := dirSize(p)
	h.mu.Lock()
	if h.sizes == nil || len(h.sizes) > 1000 {
		h.sizes = map[string]sizeEntry{}
	}
	h.sizes[p] = sizeEntry{n, h.now()}
	h.mu.Unlock()
	return n
}

func dirSize(p string) int64 {
	var n int64
	_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if i, err := d.Info(); err == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return n
}

// Info is a repository with its branches and tags, newest first.
func (h *Host) Info(ctx context.Context, name string) (Repo, error) {
	if err := h.need(name); err != nil {
		return Repo{}, err
	}
	s, err := h.summary(ctx, name)
	if err != nil {
		return h.unreadable(ctx, name, s, err)
	}
	r := Repo{Summary: s, Branches: []Branch{}, Tags: []Tag{}, Protect: h.protect(ctx, h.path(name)), ProtectTags: h.protectTags(ctx, h.path(name)), Rules: h.pushRules(ctx, h.path(name)), Links: h.links(ctx, h.path(name))}
	out, err := h.run(ctx, h.path(name), refsLimit, "for-each-ref", "--sort=-committerdate",
		"--format=%(refname:lstrip=2)%00%(objectname)%00%(committerdate:unix)%00%(subject)", "refs/heads")
	if err != nil {
		return h.unreadable(ctx, name, s, err)
	}
	for _, f := range records(out, 4) {
		t, _ := unixTime(f[2])
		r.Branches = append(r.Branches, Branch{Name: f[0], Commit: f[1], Time: t, Subject: f[3]})
	}
	if r.Tags, err = h.tags(ctx, name); err != nil {
		return h.unreadable(ctx, name, s, err)
	}
	if r.Others, err = h.otherRefs(ctx, name); err != nil {
		return h.unreadable(ctx, name, s, err)
	}
	return r, nil
}

// unreadable is what Info answers for a repository git failed on: its
// name and what its health check said, marked Unreadable, so its page
// still opens and its Settings can show the damage. Anything but git
// failing (a timeout, say) stays an error.
func (h *Host) unreadable(ctx context.Context, name string, s Summary, err error) (Repo, error) {
	var e *Error
	if ctx.Err() != nil || !errors.As(err, &e) || e.Kind != Failed {
		return Repo{}, err
	}
	s.Name, s.Unreadable = name, true
	if s.Health == nil {
		s.Health = h.ReadHealth(name)
	}
	return Repo{Summary: s, Branches: []Branch{}, Tags: []Tag{}}, nil
}

// tags is a repository's tags, newest first.
func (h *Host) tags(ctx context.Context, name string) ([]Tag, error) {
	list := []Tag{}
	out, err := h.run(ctx, h.path(name), refsLimit, "for-each-ref", "--sort=-creatordate",
		"--format=%(refname:lstrip=2)%00%(objectname)%00%(*objectname)%00%(creatordate:unix)%00%(taggername)%00%(if)%(contents:signature)%(then)1%(end)%00%(contents:subject)", "refs/tags")
	if err != nil {
		return list, err
	}
	for _, f := range records(out, 7) {
		t, _ := unixTime(f[3])
		tag := Tag{Name: f[0], Commit: f[1], Time: t}
		if f[2] != "" { // an annotated tag: the commit it points at
			tag.Commit, tag.Annotated, tag.Tagger, tag.Signed, tag.Subject = f[2], true, f[4], f[5] != "", f[6]
		}
		list = append(list, tag)
	}
	return list, nil
}

// records splits git's output into lines of n NUL-separated fields.
func records(out []byte, n int) [][]string {
	var rs [][]string
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.SplitN(line, "\x00", n); len(f) == n {
			rs = append(rs, f)
		}
	}
	return rs
}

// SetDescription changes the description and returns the old one.
func (h *Host) SetDescription(ctx context.Context, name, desc string) (string, error) {
	if err := checkDescription(desc); err != nil {
		return "", err
	}
	if err := h.need(name); err != nil {
		return "", err
	}
	unlock, err := h.lock(name)
	if err != nil {
		return "", err
	}
	defer unlock()
	s, err := h.summary(ctx, name)
	if err != nil {
		return "", err
	}
	return s.Description, fsutil.WriteFile(filepath.Join(h.path(name), "description"), []byte(desc), 0o600)
}

// SetDefaultBranch points HEAD at another branch and returns the old one.
func (h *Host) SetDefaultBranch(ctx context.Context, name, branch string) (string, error) {
	if err := validBranch(branch); err != nil {
		return "", err
	}
	if err := h.need(name); err != nil {
		return "", err
	}
	unlock, err := h.lock(name)
	if err != nil {
		return "", err
	}
	defer unlock()
	p := h.path(name)
	if _, err := h.run(ctx, p, 4096, "rev-parse", "--verify", "--quiet", "--end-of-options", "refs/heads/"+branch); err != nil {
		return "", Errf(CodeNoRef, "There's no branch called %s in %s", branch, name)
	}
	out, err := h.run(ctx, p, 4096, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return "", err
	}
	if _, err := h.run(ctx, p, 4096, "symbolic-ref", "HEAD", "refs/heads/"+branch); err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
