package githost

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Changes a build proposes (docs/BUILDS.md "Pull requests a build opens"):
// the files it kept become a commit on a branch of the gateway's own,
// which a pull request then brings in. The branch only ever moves
// forward, so protection and copies elsewhere have nothing to refuse.

// proposer is who those commits are by. A branch whose newest commit
// isn't by it has a person's work on it, and is left alone.
var proposer = Author{Name: "CirrusUX", Email: "builds@cirrusux.invalid"}

// Proposal is a set of changed files for a branch.
type Proposal struct {
	Branch, Message string
	// Commit is what the files were made from.
	Commit string
	Files  map[string][]byte
	// Declined is a commit whose version of the files somebody turned
	// down: the same files aren't proposed again. Empty for none.
	Declined string
}

// Propose puts the files on the branch, and returns the branch's commit,
// or "" when there is nothing to propose: the files are as they were, or
// as they were when last turned down.
func (h *Host) Propose(ctx context.Context, name string, in Proposal) (string, error) {
	if err := validBranch(in.Branch); err != nil {
		return "", err
	}
	for file := range in.Files {
		top, _, _ := strings.Cut(file, "/")
		// A dependency's own code can run in the build. What it leaves
		// must not decide what the next build may do.
		if clean, err := cleanPath(file); err != nil || clean != file || file == "" || top == ".cirrus" || top == ".github" || slices.Contains(strings.Split(file, "/"), ".git") {
			return "", Errf(CodePath, "A build can't propose a change to %q", file)
		}
	}
	unlock, err := h.lockMerge(name)
	if err != nil {
		return "", err
	}
	defer unlock()
	p := h.path(name)
	tree, err := h.treeWith(ctx, p, in.Commit, in.Files)
	if err != nil {
		return "", err
	}
	same := func(commit string) bool {
		out, err := h.run(ctx, p, 4096, "rev-parse", "--verify", "--quiet", commit+"^{tree}")
		return err == nil && strings.TrimSpace(string(out)) == tree
	}
	if same(in.Commit) {
		return "", nil
	}
	if in.Declined != "" {
		if was, err := h.treeWith(ctx, p, in.Declined, in.Files); err == nil {
			if out, err := h.run(ctx, p, 4096, "rev-parse", "--verify", "--quiet", in.Declined+"^{tree}"); err == nil && strings.TrimSpace(string(out)) == was {
				return "", nil
			}
		}
	}
	parents, old := in.Commit, strings.Repeat("0", len(in.Commit))
	if h.hasRef(ctx, name, "refs/heads/"+in.Branch) {
		if old, err = h.tip(ctx, p, in.Branch); err != nil {
			return "", err
		}
		out, err := h.run(ctx, p, 4096, "show", "-s", "--format=%ce", old)
		switch {
		case err != nil:
			return "", err
		case strings.TrimSpace(string(out)) != proposer.Email:
			return "", Errf(CodeSetting, "%s has commits somebody else made, so it was left as it is. Merge or delete it", in.Branch)
		case same(old):
			return old, nil
		case h.isAncestor(ctx, p, in.Commit, old):
			parents = old
		case !h.isAncestor(ctx, p, old, in.Commit):
			parents = old + " " + in.Commit
		}
	}
	made, err := h.commitTree(ctx, p, tree, parents, strings.TrimSpace(in.Message)+"\n", proposer, nil)
	if err != nil {
		return "", err
	}
	return made, h.move(ctx, p, in.Branch, made, old)
}

// treeWith is the tree of a commit with some of its files written anew.
func (h *Host) treeWith(ctx context.Context, p, commit string, files map[string][]byte) (string, error) {
	// A throwaway index holds the commit's files with those changed.
	tmp, err := os.MkdirTemp(h.home, "index-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	b := box{write: []string{p, tmp}}
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(tmp, "index")}
	if err := h.execBox(ctx, b, p, nil, &limitWriter{n: 4096}, env, "read-tree", commit); err != nil {
		return "", err
	}
	for _, file := range slices.Sorted(maps.Keys(files)) {
		mode := editMode
		if out, err := h.run(ctx, p, 4096, "ls-tree", "-z", commit, "--", file); err == nil && len(out) > 0 {
			f := strings.Fields(strings.SplitN(string(out), "\t", 2)[0])
			if len(f) != 3 || f[1] != "blob" || f[0] == "120000" {
				return "", Errf(CodePath, "%q is a folder or a link, not a file", file)
			}
			mode = f[0]
		}
		var blob limitWriter
		blob.n = 4096
		if err := h.execIn(ctx, p, bytes.NewReader(files[file]), &blob, nil, "hash-object", "-w", "--stdin"); err != nil {
			return "", err
		}
		if err := h.execBox(ctx, b, p, nil, &limitWriter{n: 4096}, env, "update-index", "--add", "--cacheinfo", mode+","+strings.TrimSpace(blob.buf.String())+","+file); err != nil {
			return "", Errf(CodePath, "%q can't be written there: a file is in the way of one of its folders", file)
		}
	}
	var tree limitWriter
	tree.n = 4096
	if err := h.execBox(ctx, b, p, nil, &tree, env, "write-tree"); err != nil {
		return "", err
	}
	return strings.TrimSpace(tree.buf.String()), nil
}
