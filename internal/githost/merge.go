package githost

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os/exec"
	"strings"
	"time"
)

// Merging a pull request on the server (docs/GIT.md). Until this, every
// commit came from a push. The merge is made inside the bare repository,
// with no working copy (git merge-tree), and the target branch moves only
// if it is still where the merge started from.

// The ways to merge.
const (
	MergeCommit  = "merge"   // the branch's commits and one that joins them
	MergeSquash  = "squash"  // one new commit with all the changes
	MergeForward = "forward" // the branch's own commits, nothing new
)

// MergeCheck says whether a pull request can be merged, and how.
type MergeCheck struct {
	// Clean: the two join without anyone settling anything.
	Clean bool `json:"clean"`
	// Forward: the target has nothing the branch lacks, so it can simply
	// be moved forward.
	Forward bool `json:"forward"`
	// Clashes are the files both sides changed; with none and not Clean,
	// the two share no history.
	Clashes []string `json:"clashes"`
	// OldGit: git here can't merge without a working copy, so only
	// moving forward is on offer.
	OldGit bool `json:"oldGit,omitempty"`
}

// mergeTree joins two commits and returns the tree of the result, or the
// files that clash. tree is "" when they share no history.
func (h *Host) mergeTree(ctx context.Context, name string, commits ...string) (tree string, clashes []string, err error) {
	var out, stderr limitWriter
	out.n, stderr.n = 1<<20, 16<<10
	cmd := exec.CommandContext(ctx, h.git, append([]string{"merge-tree", "--write-tree", "--name-only", "-z", "--no-messages"}, commits...)...)
	cmd.Dir, cmd.Stdout, cmd.Stderr, cmd.Env = h.path(name), &out, &stderr, h.env()
	cmd.WaitDelay = 5 * time.Second
	err = h.runCmd(cmd, box{write: []string{cmd.Dir}})
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return "", nil, Errf(CodeTimeout, "git took too long and was stopped")
	case errors.As(err, &exit) && exit.ExitCode() == 1: // clashes
	case err != nil && strings.Contains(stderr.buf.String(), "unrelated histories"):
		return "", nil, nil
	case err != nil:
		slog.Warn("git merge-tree", "repo", name, "err", err, "stderr", strings.TrimSpace(stderr.buf.String()))
		return "", nil, Errf(CodeGit, "git failed")
	}
	parts := bytes.Split(bytes.TrimRight(out.buf.Bytes(), "\x00"), []byte{0})
	tree = string(parts[0])
	if validCommit(tree) != nil {
		return "", nil, Errf(CodeGit, "git failed")
	}
	for _, f := range parts[1:] {
		clashes = append(clashes, string(f))
	}
	return tree, clashes, nil
}

// CheckMerge says whether a pull request's two commits can be merged.
func (h *Host) CheckMerge(ctx context.Context, name string, p Pull) (MergeCheck, error) {
	ctx, cancel := context.WithTimeout(ctx, browseTimeout)
	defer cancel()
	c := MergeCheck{Clashes: []string{}}
	if h.isAncestor(ctx, h.path(name), p.BaseSHA, p.HeadSHA) {
		c.Clean, c.Forward = true, true
		return c, nil
	}
	if !h.mergesTrees {
		c.OldGit = true
		return c, nil
	}
	tree, clashes, err := h.mergeTree(ctx, name, p.BaseSHA, p.HeadSHA)
	if err != nil {
		return c, err
	}
	c.Clean = tree != "" && len(clashes) == 0
	if clashes != nil {
		c.Clashes = clashes
	}
	return c, nil
}

// MergeInput is how to merge, and in whose name.
type MergeInput struct {
	Method string
	// Who is the person as the panel knows them; Name and Email are who
	// the new commit is made by.
	Who, Name, Email string
}

func validMerge(in MergeInput) error {
	switch in.Method {
	case MergeForward:
		return nil
	case MergeCommit, MergeSquash:
	default:
		return Errf(CodeMergeMethod, "%q isn't a way to merge", in.Method)
	}
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Email) == "" || strings.ContainsAny(in.Name+in.Email, "<>\n\x00") {
		return Errf(CodeMergeWho, "Your Git profile needs a name and an e-mail address before you can merge")
	}
	return nil
}

// lockMerge is held while a target branch is moved: no push runs, and no
// other change to the pull requests.
func (h *Host) lockMerge(name string) (unlock func(), err error) {
	if err := h.need(name); err != nil {
		return nil, err
	}
	// A push or a read holds the repository for a moment at a time, so
	// a short wait is usually enough.
	l := h.rw(name)
	for tries := 0; !l.TryLock(); tries++ {
		if tries == 60 {
			return nil, Errf(CodeMergeMoved, "Something else is changing %s right now. Try again in a moment", name)
		}
		time.Sleep(50 * time.Millisecond)
	}
	own := h.rw("pulls:" + name)
	own.Lock()
	return func() { own.Unlock(); l.Unlock() }, nil
}

// MergePull merges an open pull request into its target branch.
func (h *Host) MergePull(ctx context.Context, name string, n int, in MergeInput) (Pull, error) {
	if err := validMerge(in); err != nil {
		return Pull{}, err
	}
	unlock, err := h.lockMerge(name)
	if err != nil {
		return Pull{}, err
	}
	defer unlock()
	p, err := h.readPull(name, n)
	if err != nil {
		return p, err
	}
	if p.State != PullOpen {
		return p, errPullState(p, "merge it")
	}
	base, head, merged, err := h.mergeResult(ctx, name, p, in)
	if err != nil {
		return p, err
	}
	// Only if the target is still where the merge started from.
	if _, err := h.run(ctx, h.path(name), 4096, "update-ref", "-m", "pull request "+itoa(p.Number), "refs/heads/"+p.Base, merged, base); err != nil {
		return p, Errf(CodeMergeMoved, "%s moved while pull request %d was being merged", p.Base, p.Number)
	}
	return h.landed(ctx, name, p, base, head, merged, in.Method, in.Who, "Merged into "+p.Base+" "+mergeWords[in.Method])
}

// mergeResult is the commit a merge of p would land as, made but on no
// branch yet, with the two branch tips it was made from.
func (h *Host) mergeResult(ctx context.Context, name string, p Pull, in MergeInput) (base, head, merged string, err error) {
	tips, err := h.branchTips(ctx, name)
	if err != nil {
		return "", "", "", err
	}
	base, head = tips[p.Base], tips[p.Head]
	for b, sha := range map[string]string{p.Base: base, p.Head: head} {
		if sha == "" {
			return base, head, "", Errf(CodePullNoBranch, "There's no branch called %s in %s", b, name)
		}
	}
	dir := h.path(name)
	if h.isAncestor(ctx, dir, head, base) {
		return base, head, "", Errf(CodePullNothing, "%s already holds everything %s has", p.Base, p.Head)
	}
	forward := h.isAncestor(ctx, dir, base, head)
	switch {
	case in.Method == MergeForward && !forward:
		return base, head, "", Errf(CodeMergeForward, "%s has commits that %s lacks, so it can't simply be moved forward", p.Base, p.Head)
	case in.Method == MergeForward:
		return base, head, head, nil
	case !h.mergesTrees:
		return base, head, "", Errf(CodeMergeOldGit, "git on the gateway is too old to merge here: it needs 2.38 or newer")
	}
	tree, clashes, err := h.mergeTree(ctx, name, base, head)
	if err != nil {
		return base, head, "", err
	}
	if tree == "" || len(clashes) > 0 {
		return base, head, "", errClash(p, clashes)
	}
	merged, err = h.commitMerge(ctx, name, p, in, tree, base, head)
	return base, head, merged, err
}

var mergeWords = map[string]string{MergeCommit: "with a merge commit", MergeSquash: "as one squashed commit", MergeForward: "by moving it forward"}

func errClash(p Pull, clashes []string) error {
	if len(clashes) == 0 {
		return Errf(CodeMergeClash, "%s and %s share no history, so they can't be merged here", p.Head, p.Base)
	}
	shown := clashes
	if len(shown) > 5 {
		shown = append(append([]string{}, shown[:5]...), "and more")
	}
	return Errf(CodeMergeClash, "%s and %s clash in %s", p.Head, p.Base, strings.Join(shown, ", "))
}

// commitMerge makes the commit a merge or a squash lands as.
func (h *Host) commitMerge(ctx context.Context, name string, p Pull, in MergeInput, tree, base, head string) (string, error) {
	msg := "Merge pull request #" + itoa(p.Number) + ": " + p.Title + "\n\nBrings " + p.Head + " into " + p.Base + ".\n"
	args := []string{"commit-tree", tree, "-p", base, "-p", head}
	if in.Method == MergeSquash {
		msg = p.Title + " (#" + itoa(p.Number) + ")\n"
		if p.Body != "" {
			msg += "\n" + p.Body + "\n"
		}
		args = []string{"commit-tree", tree, "-p", base}
	}
	when := h.now().UTC().Format(time.RFC3339)
	env := []string{"GIT_AUTHOR_NAME=" + in.Name, "GIT_AUTHOR_EMAIL=" + in.Email, "GIT_AUTHOR_DATE=" + when,
		"GIT_COMMITTER_NAME=" + in.Name, "GIT_COMMITTER_EMAIL=" + in.Email, "GIT_COMMITTER_DATE=" + when}
	var out limitWriter
	out.n = 4096
	if err := h.execIn(ctx, h.path(name), strings.NewReader(msg), &out, env, args...); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.buf.String()), nil
}

// UnmergePull takes back a merge made from the panel: the target branch
// goes back to where it was, and the pull request is open again. Only
// while the merge is still the target's newest commit.
func (h *Host) UnmergePull(ctx context.Context, name string, n int, who string) (Pull, error) {
	unlock, err := h.lockMerge(name)
	if err != nil {
		return Pull{}, err
	}
	defer unlock()
	p, err := h.readPull(name, n)
	if err != nil {
		return p, err
	}
	if p.State != PullMerged || p.Method == "" {
		return p, Errf(CodeMergeUndo, "Pull request %d wasn't merged from the panel, so there is no merge to undo", p.Number)
	}
	tips, err := h.branchTips(ctx, name)
	if err != nil {
		return p, err
	}
	if tips[p.Base] != p.MergedSHA || tips[p.Head] != p.HeadSHA {
		return p, Errf(CodeMergeUndo, "%s or %s has moved since pull request %d was merged, so the merge can't be undone", p.Base, p.Head, p.Number)
	}
	if _, err := h.run(ctx, h.path(name), 4096, "update-ref", "-m", "undo pull request "+itoa(p.Number), "refs/heads/"+p.Base, p.BaseSHA, p.MergedSHA); err != nil {
		return p, Errf(CodeMergeMoved, "%s moved while the merge was being undone", p.Base)
	}
	p.State, p.Closed, p.MergedSHA, p.Method = PullOpen, nil, "", ""
	p.add(h.now().UTC(), who, "reopened", "The merge was undone: "+p.Base+" is back where it was")
	return p, h.writePull(name, p)
}
