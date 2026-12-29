package githost

import (
	"context"
	"strconv"
	"strings"
	"time"
)

// splitRef checks a full branch or tag ref and returns its kind ("branch"
// or "tag") and short name.
func splitRef(ref string) (kind, short string, err error) {
	switch {
	case strings.HasPrefix(ref, "refs/heads/"):
		kind, short = "branch", strings.TrimPrefix(ref, "refs/heads/")
	case strings.HasPrefix(ref, "refs/tags/"):
		kind, short = "tag", strings.TrimPrefix(ref, "refs/tags/")
	default:
		return "", "", Errf(CodeRefName, "%q isn't a branch or tag", ref)
	}
	if err := validBranch(short); err != nil {
		return "", "", err
	}
	return kind, short, nil
}

// DeleteRef deletes a branch or tag (not the default branch) and returns
// what it pointed at, for the undo.
func (h *Host) DeleteRef(ctx context.Context, name, ref string) (string, error) {
	kind, short, err := splitRef(ref)
	if err != nil {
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
	out, err := h.run(ctx, p, 4096, "rev-parse", "--verify", "--quiet", "--end-of-options", ref)
	if err != nil {
		return "", Errf(CodeNoRef, "There's no %s called %s in %s", kind, short, name)
	}
	sha := strings.TrimSpace(string(out))
	if kind == "branch" {
		head, err := h.run(ctx, p, 4096, "symbolic-ref", "HEAD")
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(string(head)) == ref {
			return "", Errf(CodeDeleteDefault, "%s is the default branch. Pick another default first", short)
		}
	}
	// Deleting a ref deletes its reflog too, so nothing would hold its
	// commits through a gc. A hidden ref keeps them for keepFor.
	if err := h.pruneKeeps(ctx, p); err != nil {
		return "", err
	}
	keep := "refs/cirrus/deleted/" + strconv.FormatInt(h.now().Unix(), 10) + "/" + strings.TrimPrefix(ref, "refs/")
	if _, err := h.run(ctx, p, 4096, "update-ref", keep, sha); err != nil {
		return "", err
	}
	if _, err := h.run(ctx, p, 4096, "update-ref", "-d", ref, sha); err != nil {
		return "", err
	}
	return sha, nil
}

// keepFor is how long a deleted branch or tag can be restored.
const keepFor = 30 * 24 * time.Hour

// pruneKeeps drops keeping refs older than keepFor.
func (h *Host) pruneKeeps(ctx context.Context, p string) error {
	out, err := h.run(ctx, p, refsLimit, "for-each-ref", "--format=%(refname)", "refs/cirrus/deleted")
	if err != nil {
		return err
	}
	for _, ref := range strings.Fields(string(out)) {
		stamp, _, _ := strings.Cut(strings.TrimPrefix(ref, "refs/cirrus/deleted/"), "/")
		n, err := strconv.ParseInt(stamp, 10, 64)
		if err != nil || h.now().Sub(time.Unix(n, 0)) <= keepFor {
			continue
		}
		if _, err := h.run(ctx, p, 4096, "update-ref", "-d", ref); err != nil {
			return err
		}
	}
	return nil
}

// RestoreRef puts a deleted branch or tag back at sha, if that is still
// in the repository and the name is free.
func (h *Host) RestoreRef(ctx context.Context, name, ref, sha string) error {
	kind, short, err := splitRef(ref)
	if err != nil {
		return err
	}
	if err := validNewRef(short); err != nil {
		return err
	}
	if err := validCommit(sha); err != nil {
		return err
	}
	if err := h.need(name); err != nil {
		return err
	}
	unlock, err := h.lock(name)
	if err != nil {
		return err
	}
	defer unlock()
	p := h.path(name)
	if _, err := h.run(ctx, p, 4096, "rev-parse", "--verify", "--quiet", "--end-of-options", ref); err == nil {
		return Errf(CodeRefExists, "%s already exists", short)
	}
	if err := h.roomFor(ctx, p, kind, short); err != nil {
		return err
	}
	if _, err := h.run(ctx, p, 4096, "cat-file", "-e", sha+"^{commit}"); err != nil {
		return Errf(CodeCommitGone, "The commit %s is gone, so %s can't be restored", sha[:min(len(sha), 12)], short)
	}
	_, err = h.run(ctx, p, 4096, "update-ref", ref, sha, "")
	return err
}

// roomFor refuses a new branch or tag whose name can't be kept beside
// one that is there (feature beside feature/one). git would refuse it
// too, but only with words of its own (CG-904).
func (h *Host) roomFor(ctx context.Context, p, kind, short string) error {
	dir := "refs/heads/"
	if kind == "tag" {
		dir = "refs/tags/"
	}
	out, err := h.run(ctx, p, refsLimit, "for-each-ref", "--format=%(refname)", strings.TrimSuffix(dir, "/"))
	if err != nil {
		return err
	}
	var there []string
	for _, r := range strings.Fields(string(out)) {
		there = append(there, strings.TrimPrefix(r, dir))
	}
	if clash := nameClash(short, there); clash != "" {
		return Errf(CodeRefExists, "The name %s can't be used while the %s %s exists", short, kind, clash)
	}
	return nil
}

// Refs is every branch and tag of a repository, by its full name
// (refs/heads/main, refs/tags/v1), with the object it points at. It is
// cheaper than Info, for work done on every push.
func (h *Host) Refs(ctx context.Context, name string) (map[string]string, error) {
	if err := h.need(name); err != nil {
		return nil, err
	}
	out, err := h.run(ctx, h.path(name), refsLimit, "for-each-ref", "--format=%(refname)%00%(objectname)", "refs/heads", "refs/tags")
	if err != nil {
		return nil, err
	}
	heads := map[string]string{}
	for _, f := range records(out, 2) {
		heads[f[0]] = f[1]
	}
	return heads, nil
}
