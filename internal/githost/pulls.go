package githost

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/fsutil"
)

// Pull requests: a numbered record that says "this branch should go into
// that one" (docs/GIT.md). The records are files inside the repository's
// own folder, so they follow it through a rename, a delete, a restore and
// the backup. The commits of each are kept by refs under refs/cirrus/pr,
// which clients never see, so a pull request can still be read after its
// branch is gone.

const (
	pullsDir = "cirrus-pulls"
	// pullKeep is where a pull request's commits are kept. Not
	// refs/cirrus/pull: Bring in from GitHub clears that (pull.go).
	pullKeep = "refs/cirrus/pr/"

	PullOpen   = "open"
	PullMerged = "merged"
	PullClosed = "closed"

	maxPullTitle  = 200
	maxPullBody   = 64 << 10
	maxPullEvents = 300
	maxPullFile   = 2 << 20
)

// PullEvent is one line of a pull request's history.
type PullEvent struct {
	At  time.Time `json:"at"`
	Who string    `json:"who,omitempty"`
	// Kind is opened, pushed, rewritten, edited, retargeted, merged,
	// closed or reopened.
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// Pull is one pull request.
type Pull struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	// Base is the branch it goes into, Head the branch it brings.
	Base   string `json:"base"`
	Head   string `json:"head"`
	State  string `json:"state"`
	Author string `json:"author"`

	Opened  time.Time `json:"opened"`
	Updated time.Time `json:"updated"`
	// Closed is when it was merged or closed.
	Closed *time.Time `json:"closed,omitempty"`

	// BaseSHA and HeadSHA are the two branches as last seen while it was
	// open. Once it is merged, BaseSHA is the target from before the merge.
	BaseSHA string `json:"baseSha"`
	HeadSHA string `json:"headSha"`
	// MergedSHA is the target branch when it was found to hold the head.
	MergedSHA string `json:"mergedSha,omitempty"`
	// Method is how it was merged, when that was done from the panel:
	// merge, squash or forward. Empty for a merge that arrived by a push.
	Method string `json:"method,omitempty"`
	// Wait is set while a merge waits for builds (merge_wait.go).
	Wait *PullWait `json:"wait,omitempty"`
	// Notes are what people wrote on it (pulls_notes.go); NoteSeq is the
	// number the last one got.
	Notes   []PullNote `json:"notes,omitempty"`
	NoteSeq int        `json:"noteSeq,omitempty"`

	Events []PullEvent `json:"events,omitempty"`
}

func (p *Pull) add(at time.Time, who, kind, text string) {
	p.Updated = at
	p.Events = append(p.Events, PullEvent{At: at, Who: who, Kind: kind, Text: text})
	if n := len(p.Events) - maxPullEvents; n > 0 {
		// The opening stays; the oldest after it go.
		p.Events = append(p.Events[:1], p.Events[1+n:]...)
	}
}

func (p *Pull) end(at time.Time, state string) {
	p.State = state
	p.Closed = &at
	p.Wait = nil
}

func (h *Host) pullFile(name string, n int) string {
	return filepath.Join(h.path(name), pullsDir, strconv.Itoa(n)+".json")
}

func itoa(n int) string { return strconv.Itoa(n) }

func errNoPull(name string, n int) error {
	return Errf(CodeNoPull, "There's no pull request %d in %s", n, name)
}

func errPullRecords(name string, err error) error {
	slog.Error("git: pull request records", "code", CodePullRecords, "repo", name, "err", err)
	return Errf(CodePullRecords, "The pull requests of %s couldn't be read or saved", name)
}

func (h *Host) readPull(name string, n int) (Pull, error) {
	var p Pull
	if n < 1 {
		return p, errNoPull(name, n)
	}
	raw, err := os.ReadFile(h.pullFile(name, n))
	if errors.Is(err, fs.ErrNotExist) {
		return p, errNoPull(name, n)
	}
	if err == nil && len(raw) > maxPullFile {
		err = errors.New("record too large")
	}
	if err == nil {
		err = json.Unmarshal(raw, &p)
	}
	if err != nil {
		return p, errPullRecords(name, err)
	}
	p.Number = n
	return p, nil
}

func (h *Host) writePull(name string, p Pull) error {
	raw, err := json.MarshalIndent(p, "", " ")
	if err == nil {
		dir := filepath.Join(h.path(name), pullsDir)
		if err = os.MkdirAll(dir, 0o700); err == nil {
			err = fsutil.WriteFile(h.pullFile(name, p.Number), raw, 0o600)
		}
	}
	if err != nil {
		return errPullRecords(name, err)
	}
	return nil
}

// pullNumbers are the numbers in use, smallest first.
func (h *Host) pullNumbers(name string) ([]int, error) {
	entries, err := os.ReadDir(filepath.Join(h.path(name), pullsDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, errPullRecords(name, err)
	}
	var ns []int
	for _, e := range entries {
		base, ok := strings.CutSuffix(e.Name(), ".json")
		if n, err := strconv.Atoi(base); ok && err == nil && n > 0 && strconv.Itoa(n) == base {
			ns = append(ns, n)
		}
	}
	sort.Ints(ns)
	return ns, nil
}

// allPulls reads every pull request, newest first.
func (h *Host) allPulls(name string) ([]Pull, error) {
	ns, err := h.pullNumbers(name)
	if err != nil {
		return nil, err
	}
	list := make([]Pull, 0, len(ns))
	for i := len(ns) - 1; i >= 0; i-- {
		p, err := h.readPull(name, ns[i])
		if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, nil
}

// lockPulls lets one change to a repository's pull requests run at a
// time, and none while the repository is renamed or deleted. Pushes go on.
func (h *Host) lockPulls(name string) (unlock func(), err error) {
	if err := h.need(name); err != nil {
		return nil, err
	}
	shared, err := h.LockPush(name)
	if err != nil {
		return nil, Errf(CodeRepoBusy, "Another change to %s is still running", name)
	}
	own := h.rw("pulls:" + name)
	own.Lock()
	return func() { own.Unlock(); shared() }, nil
}

// branchTips is each branch's commit.
func (h *Host) branchTips(ctx context.Context, name string) (map[string]string, error) {
	out, err := h.run(ctx, h.path(name), refsLimit, "for-each-ref", "--format=%(refname:lstrip=2)%00%(objectname)", "refs/heads")
	if err != nil {
		return nil, err
	}
	tips := map[string]string{}
	for _, f := range records(out, 2) {
		tips[f[0]] = f[1]
	}
	return tips, nil
}

// keepPull points the hidden refs of a pull request at its two commits.
func (h *Host) keepPull(ctx context.Context, name string, p Pull) error {
	script := "update " + pullKeep + strconv.Itoa(p.Number) + "/head " + p.HeadSHA + "\n" +
		"update " + pullKeep + strconv.Itoa(p.Number) + "/base " + p.BaseSHA + "\n"
	// The commit a waiting merge would land as is kept only while it waits.
	if p.Wait != nil {
		script += "update " + pullKeep + strconv.Itoa(p.Number) + "/merge " + p.Wait.SHA + "\n"
	} else if h.hasRef(ctx, name, pullKeep+strconv.Itoa(p.Number)+"/merge") {
		script += "delete " + pullKeep + strconv.Itoa(p.Number) + "/merge\n"
	}
	return h.execIn(ctx, h.path(name), strings.NewReader(script), &limitWriter{n: 4096}, nil, "update-ref", "--stdin")
}

// Pulls lists a repository's pull requests, newest first, without their
// histories. They are brought up to date with the branches first.
func (h *Host) Pulls(ctx context.Context, name string) ([]Pull, error) {
	if _, err := h.SyncPulls(ctx, name, ""); err != nil && !isBusy(err) {
		return nil, err
	}
	list, err := h.allPulls(name)
	for i := range list {
		list[i].Events, list[i].Notes = nil, nil
	}
	return list, err
}

// Pull is one pull request, up to date with its branches.
func (h *Host) Pull(ctx context.Context, name string, n int) (Pull, error) {
	if _, err := h.SyncPulls(ctx, name, ""); err != nil && !isBusy(err) {
		return Pull{}, err
	}
	return h.readPull(name, n)
}

// PullChanges is what a pull request brings: its commits and changes, as
// its branches last stood while it was open.
func (h *Host) PullChanges(ctx context.Context, name string, p Pull) (Comparison, error) {
	ctx, cancel := context.WithTimeout(ctx, browseTimeout)
	defer cancel()
	return h.compare(ctx, name, Comparison{Base: p.BaseSHA, Head: p.HeadSHA, Commits: []Commit{}, Files: []FileDiff{}})
}

func isBusy(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Kind == Busy
}
