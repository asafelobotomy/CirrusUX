package githost

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// What the panel's year of commits and Git profile are counted from: the
// author, e-mail and time of each commit any branch reaches.

const (
	// maxHistory is how many commits back a repository is counted.
	maxHistory   = 50000
	historyLimit = 24 << 20
	recentLimit  = 200
	// maxLastWalk is how far back a folder's last changes are looked for.
	maxLastWalk = 1000
)

// Authored is who wrote a commit, and when.
type Authored struct {
	At    time.Time
	Name  string
	Email string // lower case
}

// RecentCommit is one of a repository's newest commits, with a branch
// that holds it.
type RecentCommit struct {
	Commit
	Ref string `json:"ref"`
}

// History is every commit in a repository's branches, newest first.
type History struct {
	Commits []Authored
	Recent  []RecentCommit
}

type historyEntry struct {
	tips string
	h    History
}

// History reads a repository's commits. The answer is kept until a branch
// moves, so a page that asks often costs one look at the branches.
func (h *Host) History(ctx context.Context, name string) (History, error) {
	if err := h.need(name); err != nil {
		return History{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, browseTimeout)
	defer cancel()
	p := h.path(name)
	refs, err := h.run(ctx, p, refsLimit, "for-each-ref", "--format=%(objectname) %(refname)", "refs/heads")
	if err != nil {
		return History{}, err
	}
	if len(bytes.TrimSpace(refs)) == 0 {
		return History{}, nil
	}
	// The default branch is part of the answer (below), so of its key too.
	def := ""
	if d, err := h.run(ctx, p, 4096, "symbolic-ref", "--short", "HEAD"); err == nil {
		def = strings.TrimSpace(string(d))
	}
	sum := sha256.Sum256(append(refs, def...))
	tips := hex.EncodeToString(sum[:])
	h.mu.Lock()
	e, ok := h.history[p]
	h.mu.Unlock()
	if ok && e.tips == tips {
		return e.h, nil
	}
	out, err := h.run(ctx, p, historyLimit, "log", "--branches", "--max-count="+strconv.Itoa(maxHistory), "--format=%at%x00%ae%x00%an")
	if err != nil {
		return History{}, err
	}
	var res History
	for _, f := range records(out, 3) {
		if t, ok := unixTime(f[0]); ok {
			res.Commits = append(res.Commits, Authored{At: t, Email: strings.ToLower(f[1]), Name: f[2]})
		}
	}
	out, err = h.run(ctx, p, 4<<20, "log", "--branches", "--source", "--max-count="+strconv.Itoa(recentLimit), "--format=%S%x00"+commitFormat)
	if err != nil {
		return History{}, err
	}
	// git names the branch it happened to reach a commit from, often one
	// cut later. A commit the default branch holds is shown under that.
	onDefault := map[string]bool{}
	if def != "" {
		shas, _ := h.run(ctx, p, 1<<20, "log", "--max-count="+strconv.Itoa(recentLimit), "--format=%H", "refs/heads/"+def, "--")
		for _, sha := range strings.Fields(string(shas)) {
			onDefault[sha] = true
		}
	}
	for _, f := range records(out, 7) {
		c := RecentCommit{Commit: commitFrom(f[1:]), Ref: strings.TrimPrefix(f[0], "refs/heads/")}
		if onDefault[c.SHA] {
			c.Ref = def
		}
		res.Recent = append(res.Recent, c)
	}
	h.mu.Lock()
	if h.history == nil || len(h.history) > 500 {
		h.history = map[string]historyEntry{}
	}
	h.history[p] = historyEntry{tips, res}
	h.mu.Unlock()
	return res, nil
}

// LastChange is the newest commit that touched a file or folder.
type LastChange struct {
	SHA     string    `json:"sha"`
	Subject string    `json:"subject"`
	Time    time.Time `json:"time"`
}

// LastChanges finds, for each entry of a folder, the newest commit that
// touched it. An entry last changed further back than maxLastWalk commits
// is left out.
func (h *Host) LastChanges(ctx context.Context, name, ref, path string) (map[string]LastChange, error) {
	t, err := h.Tree(ctx, name, ref, path)
	if err != nil || t.Empty {
		return map[string]LastChange{}, err
	}
	path, _ = cleanPath(path) // Tree has checked it
	ctx, cancel := context.WithTimeout(ctx, browseTimeout)
	defer cancel()
	want := make(map[string]bool, len(t.Entries))
	for _, e := range t.Entries {
		want[e.Name] = true
	}
	prefix := ""
	args := []string{"--literal-pathspecs", "-c", "core.quotePath=false", "log", "--max-count=" + strconv.Itoa(maxLastWalk),
		"--format=%x01%H%x00%ct%x00%s", "--name-only", "--no-renames", t.Commit}
	if path != "" {
		prefix = path + "/"
		args = append(args, "--", path)
	}
	found := map[string]LastChange{}
	// Reading stops as soon as every entry has its commit.
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	w := &lineWriter{}
	var at LastChange
	w.line = func(line string) {
		if head, ok := strings.CutPrefix(line, "\x01"); ok {
			if f := strings.SplitN(head, "\x00", 3); len(f) == 3 {
				when, _ := unixTime(f[1])
				at = LastChange{SHA: f[0], Subject: f[2], Time: when}
			}
			return
		}
		rest, ok := strings.CutPrefix(line, prefix)
		if !ok || line == "" {
			return
		}
		entry, _, _ := strings.Cut(rest, "/")
		if _, done := found[entry]; !done && want[entry] {
			found[entry] = at
			if len(found) == len(want) {
				w.done = true
				stop()
			}
		}
	}
	if err := h.runIn(ctx, h.path(name), w, args...); err != nil && !w.done {
		// Worth showing the folder without them.
		slog.Warn("git: last changes", "repo", name, "err", err)
	}
	return found, nil
}

// lineWriter hands on what is written to it a line at a time.
type lineWriter struct {
	line func(string)
	part []byte
	done bool
}

func (w *lineWriter) Write(p []byte) (int, error) {
	n := len(p)
	for !w.done {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			if len(w.part)+len(p) < 64<<10 {
				w.part = append(w.part, p...)
			}
			break
		}
		w.line(string(append(w.part, p[:i]...)))
		w.part, p = w.part[:0], p[i+1:]
	}
	return n, nil
}
