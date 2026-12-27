package githost

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Changes made in the panel, with no clone (docs/GIT.md "Changes in the
// panel"): a new branch, an edit of one text file, a commit taken back,
// a branch replayed onto another. Each makes commits the way git would
// and moves the branch only if it is still where it was, under the lock
// a merge takes.

// Author is who a commit made in the panel is by.
type Author struct{ Name, Email string }

func (a Author) valid() error {
	if strings.TrimSpace(a.Name) == "" || strings.TrimSpace(a.Email) == "" || strings.ContainsAny(a.Name+a.Email, "<>\n\x00") {
		return Errf(CodeMergeWho, "Your Git profile needs a name and an e-mail address before you can make commits here")
	}
	return nil
}

const (
	maxEdit    = 1 << 20
	maxMessage = 5000
	maxRebase  = 200
	editMode   = "100644"
)

// CreateBranch makes a branch at a branch, tag or commit.
func (h *Host) CreateBranch(ctx context.Context, name, branch, from string) (string, error) {
	if err := validBranch(branch); err != nil {
		return "", err
	}
	sha, err := h.Commit(ctx, name, from)
	if err != nil {
		return "", err
	}
	return sha, h.RestoreRef(ctx, name, "refs/heads/"+branch, sha)
}

// tip is where a branch is now.
func (h *Host) tip(ctx context.Context, p, branch string) (string, error) {
	if err := validBranch(branch); err != nil {
		return "", err
	}
	out, err := h.run(ctx, p, 4096, "rev-parse", "--verify", "--quiet", "--end-of-options", "refs/heads/"+branch+"^{commit}")
	if err != nil {
		return "", Errf(CodeNoRef, "There is no branch called %s", branch)
	}
	return strings.TrimSpace(string(out)), nil
}

// commitTree makes a commit of tree on parent (none for a first commit), by a (and written by
// writer, when the change was first someone else's).
func (h *Host) commitTree(ctx context.Context, p, tree, parent, msg string, a Author, writer []string) (string, error) {
	when := h.now().UTC().Format(time.RFC3339)
	env := []string{"GIT_COMMITTER_NAME=" + a.Name, "GIT_COMMITTER_EMAIL=" + a.Email, "GIT_COMMITTER_DATE=" + when}
	if len(writer) == 3 {
		env = append(env, "GIT_AUTHOR_NAME="+writer[0], "GIT_AUTHOR_EMAIL="+writer[1], "GIT_AUTHOR_DATE="+writer[2])
	} else {
		env = append(env, "GIT_AUTHOR_NAME="+a.Name, "GIT_AUTHOR_EMAIL="+a.Email, "GIT_AUTHOR_DATE="+when)
	}
	var out limitWriter
	out.n = 4096
	args := []string{"commit-tree", tree}
	if parent != "" {
		args = append(args, "-p", parent)
	}
	if err := h.execIn(ctx, p, strings.NewReader(msg), &out, env, args...); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.buf.String()), nil
}

// move puts a branch at a new commit if it is still at old.
func (h *Host) move(ctx context.Context, p, branch, to, old string) error {
	if _, err := h.run(ctx, p, 4096, "update-ref", "refs/heads/"+branch, to, old); err != nil {
		return Errf(CodeMergeMoved, "%s moved while this was being done. Try again", branch)
	}
	return nil
}

// EditFile commits new contents for one text file on a branch; a path
// that isn't there yet is made. was is the commit the person was looking
// at: if the branch has moved on since, nothing is changed. It returns
// the commit before and the new one.
func (h *Host) EditFile(ctx context.Context, name, branch, file string, content []byte, was, message string, a Author) (old, made string, err error) {
	if err := a.valid(); err != nil {
		return "", "", err
	}
	file, err = cleanPath(file)
	message = strings.TrimSpace(message)
	switch {
	case err != nil:
		return "", "", err
	case file == "" || strings.HasSuffix(file, "/") || strings.HasPrefix(filepath.Base(file), ".git") && filepath.Base(file) != ".gitignore" && filepath.Base(file) != ".gitattributes" || strings.ContainsAny(file, "\x00\n"):
		return "", "", Errf(CodePath, "%q isn't a file that can be edited here", file)
	case len(content) > maxEdit || !utf8.Valid(content) || bytes.IndexByte(content, 0) >= 0:
		return "", "", Errf(CodePath, "Only text files up to 1 MiB can be edited here")
	case message == "" || len(message) > maxMessage:
		return "", "", Errf(CodeSetting, "Say what changed, in up to %d letters", maxMessage)
	}
	unlock, err := h.lockMerge(name)
	if err != nil {
		return "", "", err
	}
	defer unlock()
	p := h.path(name)
	if old, err = h.tip(ctx, p, branch); err != nil {
		return "", "", err
	}
	if was != "" && was != old {
		return "", "", Errf(CodeMergeMoved, "%s has new commits since you opened the file. Reload it, then make your change again", branch)
	}
	mode := editMode
	if out, err := h.run(ctx, p, 4096, "ls-tree", "-z", old, "--", file); err == nil && len(out) > 0 {
		f := strings.Fields(strings.SplitN(string(out), "\t", 2)[0])
		if len(f) != 3 || f[1] != "blob" || f[0] == "120000" {
			return "", "", Errf(CodePath, "%q is a folder or a link, not a file", file)
		}
		mode = f[0]
	}
	var blob limitWriter
	blob.n = 4096
	if err := h.execIn(ctx, p, bytes.NewReader(content), &blob, nil, "hash-object", "-w", "--stdin"); err != nil {
		return "", "", err
	}
	// A throwaway index holds the branch's files with the one changed.
	tmp, err := os.MkdirTemp(h.home, "index-*")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(tmp)
	b := box{write: []string{p, tmp}}
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(tmp, "index")}
	var tree limitWriter
	tree.n = 4096
	for _, args := range [][]string{{"read-tree", old}, {"update-index", "--add", "--cacheinfo", mode + "," + strings.TrimSpace(blob.buf.String()) + "," + file}} {
		if err := h.execBox(ctx, b, p, nil, &limitWriter{n: 4096}, env, args...); err != nil {
			return "", "", Errf(CodePath, "%q can't be written there: a file is in the way of one of its folders", file)
		}
	}
	if err := h.execBox(ctx, b, p, nil, &tree, env, "write-tree"); err != nil {
		return "", "", err
	}
	if cur, _ := h.run(ctx, p, 4096, "rev-parse", old+"^{tree}"); strings.TrimSpace(string(cur)) == strings.TrimSpace(tree.buf.String()) {
		return "", "", Errf(CodeSetting, "Nothing was changed, so there is nothing to commit")
	}
	if made, err = h.commitTree(ctx, p, strings.TrimSpace(tree.buf.String()), old, message+"\n", a, nil); err != nil {
		return "", "", err
	}
	return old, made, h.move(ctx, p, branch, made, old)
}

// pick replays what commit did to its parent on top of onto, and returns
// the tree. It needs git 2.40.
func (h *Host) pick(ctx context.Context, name, parent, onto, commit string) (string, []string, error) {
	tree, clashes, err := h.mergeTree(ctx, name, "--merge-base="+parent, onto, commit)
	if err != nil {
		return "", nil, Errf(CodeMergeOldGit, "The server's git is too old for this (it needs 2.40). Do it in a clone and push")
	}
	return tree, clashes, nil
}

// Revert adds a commit to a branch that takes back what one of its
// commits did. It returns the branch's commit before and the new one.
func (h *Host) Revert(ctx context.Context, name, branch, sha string, a Author) (old, made string, err error) {
	if err := a.valid(); err != nil {
		return "", "", err
	}
	if sha, err = h.Commit(ctx, name, sha); err != nil {
		return "", "", err
	}
	unlock, err := h.lockMerge(name)
	if err != nil {
		return "", "", err
	}
	defer unlock()
	p := h.path(name)
	if old, err = h.tip(ctx, p, branch); err != nil {
		return "", "", err
	}
	out, err := h.run(ctx, p, 8192, "show", "-s", "--format=%P%x00%s", sha)
	if err != nil {
		return "", "", err
	}
	parents, subject, _ := strings.Cut(strings.TrimSpace(string(out)), "\x00")
	if len(strings.Fields(parents)) != 1 {
		return "", "", Errf(CodeSetting, "Only a commit with one parent can be taken back here, not a merge or a first commit")
	}
	if !h.isAncestor(ctx, p, sha, old) {
		return "", "", Errf(CodeSetting, "%s isn't in the history of %s", sha[:8], branch)
	}
	// Taking back is replaying the way from the commit to its parent.
	tree, clashes, err := h.pick(ctx, name, sha, old, parents)
	switch {
	case err != nil:
		return "", "", err
	case tree == "" || len(clashes) > 0:
		return "", "", Errf(CodeMergeClash, "Later commits changed the same lines, so %s can't be taken back here: %s", sha[:8], strings.Join(firstN(clashes, 5), ", "))
	}
	msg := "Revert \"" + subject + "\"\n\nThis reverts commit " + sha + ".\n"
	if made, err = h.commitTree(ctx, p, tree, old, msg, a, nil); err != nil {
		return "", "", err
	}
	return old, made, h.move(ctx, p, branch, made, old)
}

func firstN(s []string, n int) []string {
	if len(s) > n {
		return append(append([]string{}, s[:n]...), "and more")
	}
	return s
}

// Rebase replays a branch's own commits on top of another branch, tag or
// commit, so its history follows straight on from there. The branch's
// old commits are replaced: it returns where it was and where it is.
func (h *Host) Rebase(ctx context.Context, name, branch, onto string, a Author) (old, made string, err error) {
	if err := a.valid(); err != nil {
		return "", "", err
	}
	target, err := h.Commit(ctx, name, onto)
	if err != nil {
		return "", "", err
	}
	unlock, err := h.lockMerge(name)
	if err != nil {
		return "", "", err
	}
	defer unlock()
	p := h.path(name)
	if old, err = h.tip(ctx, p, branch); err != nil {
		return "", "", err
	}
	if h.isAncestor(ctx, p, target, old) {
		return "", "", Errf(CodeSetting, "%s already follows on from %s", branch, onto)
	}
	out, err := h.run(ctx, p, 1<<20, "rev-list", "--reverse", "--parents", target+".."+old)
	if err != nil {
		return "", "", err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) > maxRebase {
		return "", "", Errf(CodeSetting, "%s has more than %d commits of its own. Rebase it in a clone and push", branch, maxRebase)
	}
	cur := target
	for _, line := range lines {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if len(f) != 2 {
			return "", "", Errf(CodeSetting, "%s has a merge in it, which can't be replayed here. Rebase it in a clone and push", branch)
		}
		tree, clashes, err := h.pick(ctx, name, f[1], cur, f[0])
		switch {
		case err != nil:
			return "", "", err
		case tree == "" || len(clashes) > 0:
			return "", "", Errf(CodeMergeClash, "Commit %s of %s clashes with %s in %s", f[0][:8], branch, onto, strings.Join(firstN(clashes, 5), ", "))
		}
		meta, err := h.run(ctx, p, 64<<10, "show", "-s", "--format=%an%x00%ae%x00%aI%x00%B", f[0])
		if err != nil {
			return "", "", err
		}
		m := strings.SplitN(string(meta), "\x00", 4)
		if len(m) != 4 {
			return "", "", Errf(CodeGit, "git failed")
		}
		if cur, err = h.commitTree(ctx, p, tree, cur, strings.TrimRight(m[3], "\n")+"\n", a, m[:3]); err != nil {
			return "", "", err
		}
	}
	return old, cur, h.move(ctx, p, branch, cur, old)
}
