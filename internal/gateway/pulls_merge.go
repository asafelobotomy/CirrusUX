package gateway

import (
	"context"
	"strconv"

	"cirrusux/internal/githost"
	"cirrusux/internal/snapshot"
)

// Merging a pull request from the panel, and taking that back
// (docs/GIT.md). Both are actions: confirmed, written to Activity, and the
// merge with an Undo. A merge counts as a push: it starts what a push to
// the branch starts.

var mergeLabels = map[string]string{
	githost.MergeCommit: "with a merge commit", githost.MergeSquash: "as one squashed commit", githost.MergeForward: "by moving the branch forward",
}

func checkPullAction(a gitArgs, _ *snapshot.Snapshot) error {
	if err := githost.ValidName(a["name"]); err != nil {
		return err
	}
	if n, err := strconv.Atoi(a["number"]); err != nil || n < 1 || strconv.Itoa(n) != a["number"] {
		return githost.Errf(githost.CodeNoPull, "There's no pull request %q in %s", a["number"], a["name"])
	}
	return nil
}

func checkMergeAction(a gitArgs, snap *snapshot.Snapshot) error {
	if mergeLabels[a["method"]] == "" {
		return githost.Errf(githost.CodeMergeMethod, "%q isn't a way to merge", a["method"])
	}
	return checkPullAction(a, snap)
}

func init() {
	actionSpecs["git_pull_merge"] = actionSpec{
		label: func(a gitArgs) string {
			return "Merged pull request " + a["number"] + " of " + a["name"] + " " + mergeLabels[a["method"]]
		},
		check: checkMergeAction,
		local: mergePull,
	}
	actionSpecs["git_pull_unmerge"] = actionSpec{
		label: func(a gitArgs) string { return "Undid the merge of pull request " + a["number"] + " of " + a["name"] },
		check: checkPullAction,
		local: unmergePull,
	}
}

func mergePull(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
	repo, who := a["name"], a["by"]
	n, _ := strconv.Atoi(a["number"])
	s.syncPulls(ctx, repo, "")
	if open, err := s.git.Pull(ctx, repo, n); err == nil && open.State == githost.PullOpen {
		if why := s.mergeNeedsBuilds(ctx, repo, open, a["method"]); why != "" {
			return nil, nil, githost.Errf(githost.CodeMergeBuilds, "%s only takes commits that passed their builds: %s. Use Merge when builds pass", open.Base, why)
		}
	}
	before := s.pushRefs(ctx, repo)
	p, err := s.git.MergePull(ctx, repo, n, s.mergeAs(who, a["method"]))
	if err != nil {
		return nil, nil, err
	}
	// Other pull requests this one carried along are merged now too.
	s.syncPulls(ctx, repo, who)
	go s.afterPush(repo, who, before, false)
	out := []string{p.Head + " is in " + p.Base + " as " + p.MergedSHA[:min(len(p.MergedSHA), 12)]}
	return gitUndo("git_pull_unmerge", gitArgs{"name": repo, "number": a["number"]}), out, nil
}

func unmergePull(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
	repo := a["name"]
	n, _ := strconv.Atoi(a["number"])
	p, err := s.git.Pull(ctx, repo, n)
	if err != nil {
		return nil, nil, err
	}
	// What GitHub was given is never taken back there, so a merge that
	// was copied stays.
	if p.MergedSHA != "" && s.mirror != nil && s.mirror.pushed(repo, headsPrefix+p.Base) == p.MergedSHA {
		return nil, nil, githost.Errf(githost.CodeMergeUndo, "The merge of pull request %d was already copied to GitHub, so it can't be undone here", n)
	}
	if _, err := s.git.UnmergePull(ctx, repo, n, a["by"]); err != nil {
		return nil, nil, err
	}
	return nil, []string{p.Base + " is back at " + p.BaseSHA[:min(len(p.BaseSHA), 12)]}, nil
}
