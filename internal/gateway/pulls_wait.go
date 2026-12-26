package gateway

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/githost"
	"cirrusux/internal/people"
)

// Merge when builds pass (docs/GIT.md). The commit the merge would land
// as is made first and built as a push to the target branch would be.
// When those builds pass, the branch moves to exactly that commit; when
// one fails, the wait ends and nothing moves. A branch that moves in the
// meantime means a new commit, built again.

func init() {
	actionSpecs["git_pull_wait"] = actionSpec{
		label: func(a gitArgs) string {
			return "Set pull request " + a["number"] + " of " + a["name"] + " to merge " + mergeLabels[a["method"]] + " once its builds pass"
		},
		check: checkMergeAction,
		local: waitPull,
	}
	actionSpecs["git_pull_unwait"] = actionSpec{
		label: func(a gitArgs) string {
			return "Stopped pull request " + a["number"] + " of " + a["name"] + " waiting to merge"
		},
		check: checkPullAction,
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			n, _ := strconv.Atoi(a["number"])
			s.pullWaitMu.Lock()
			defer s.pullWaitMu.Unlock()
			_, err := s.git.StopWait(ctx, a["name"], n, a["by"], "Stopped waiting to merge")
			return nil, nil, err
		},
	}
}

// mergeAs is how who merges: in the name they gave on their Git profile.
func (s *Server) mergeAs(who, method string) githost.MergeInput {
	in := githost.MergeInput{Method: method, Who: who}
	me := s.gitPeople.get(who)
	if in.Name = me.Name; in.Name == "" {
		in.Name = who
	}
	if len(me.Emails) > 0 {
		in.Email = me.Emails[0]
	}
	return in
}

func waitPull(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
	repo, who := a["name"], a["by"]
	n, _ := strconv.Atoi(a["number"])
	if s.builds == nil {
		return nil, nil, githost.Errf(githost.CodeMergeNoBuild, "Builds are off on this server, so there is nothing to wait for")
	}
	s.syncPulls(ctx, repo, "")
	s.pullWaitMu.Lock()
	defer s.pullWaitMu.Unlock()
	p, err := s.git.WaitMerge(ctx, repo, n, s.mergeAs(who, a["method"]))
	if err != nil {
		return nil, nil, err
	}
	out, err := s.startWait(ctx, repo, p)
	if err != nil {
		_, _ = s.git.StopWait(ctx, repo, n, who, "Stopped waiting to merge: nothing builds what would land on "+p.Base)
		return nil, nil, err
	}
	return gitUndo("git_pull_unwait", gitArgs{"name": repo, "number": a["number"]}), []string{out}, nil
}

// startWait gets the commit a waiting pull request would land as built,
// or lands it at once if its builds have passed already (a branch moved
// forward to a commit that was built where it is). The caller holds
// pullWaitMu.
func (s *Server) startWait(ctx context.Context, repo string, p githost.Pull) (string, error) {
	w := p.Wait
	s.pullWaiting.Store(repo, true)
	switch why, running := s.buildsStand(ctx, repo, w.SHA); {
	case why == "":
		if err := s.landWait(ctx, repo, p); err != nil {
			return "", err
		}
		return "Its builds had passed already: " + p.Head + " is in " + p.Base, nil
	case running:
		return "The builds of " + w.SHA[:min(len(w.SHA), 12)] + " are under way", nil
	}
	started := 0
	for _, pipeline := range s.pushPipelines(ctx, repo, w.SHA) {
		if started < maxPushBuilds && s.autoBuild(ctx, repo, headsPrefix+p.Base, w.SHA, pipeline, w.Who, false, false) {
			started++
		}
	}
	if started == 0 {
		return "", githost.Errf(githost.CodeMergeNoBuild, "No pipeline in %s builds %s, so there is nothing to wait for. Merge it straight away instead", p.Head, p.Base)
	}
	s.dispatchBuilds()
	if len(s.builds.waiting()) > 0 {
		s.wakeForBuilds(repo, w.Who)
	}
	return "Building what would land on " + p.Base + " (" + w.SHA[:min(len(w.SHA), 12)] + ")", nil
}

// landWait moves the target branch to the built commit. It starts what a
// push starts but for builds: these were the builds.
func (s *Server) landWait(ctx context.Context, repo string, p githost.Pull) error {
	before, _ := s.git.Refs(ctx, repo)
	done, err := s.git.LandMerge(ctx, repo, p.Number)
	if err != nil {
		return err
	}
	e := AuditEntry{Who: p.Wait.Who, Area: people.Code, What: "Merged " + pullLabel(repo, done) + " " + mergeLabels[done.Method] + ": its builds passed",
		UndoAction: gitUndo("git_pull_unmerge", gitArgs{"name": repo, "number": strconv.Itoa(p.Number)})}
	e.Undo = s.label(actionSpecs[e.UndoAction.Action], e.UndoAction.Args)
	s.record(e)
	s.syncPullsOnly(ctx, repo, p.Wait.Who) // others this one carried along
	if after, err := s.git.Refs(ctx, repo); err == nil && before != nil {
		s.tagRelease(ctx, repo, p.Wait.Who, before, after)
	}
	return nil
}

// stopWait ends a wait that can't end in a merge, and says why.
func (s *Server) stopWait(ctx context.Context, repo string, p githost.Pull, why string) {
	if _, err := s.git.StopWait(ctx, repo, p.Number, "", "Stopped waiting to merge: "+why); err != nil {
		slog.Warn("pull requests: ending a wait", "repo", repo, "number", p.Number, "err", err)
		return
	}
	s.record(AuditEntry{Who: p.Wait.Who, Area: people.Code, What: "Didn't merge " + pullLabel(repo, p) + ": " + why})
}

// pullWaits moves a repository's waiting pull requests on: lands those
// whose builds passed, ends the wait of those whose builds failed, and
// starts over for those whose branches moved.
func (s *Server) pullWaits(ctx context.Context, repo string) {
	if s.builds == nil || s.git == nil || !s.pullWaitMu.TryLock() {
		return
	}
	defer s.pullWaitMu.Unlock()
	pulls, err := s.git.Pulls(ctx, repo)
	if err != nil {
		return
	}
	waiting := false
	for _, p := range pulls {
		if p.State != githost.PullOpen || p.Wait == nil {
			continue
		}
		waiting = true
		if !s.git.WaitStands(ctx, repo, p) {
			again, err := s.git.WaitMerge(ctx, repo, p.Number, s.mergeAs(p.Wait.Who, p.Wait.Method))
			if e := gitCoded(err); err != nil && (e.Kind == githost.Busy || e.Code == githost.CodeMergeMoved) {
				// A push is still being answered, or one just landed: look
				// again once it is done.
				time.AfterFunc(2*time.Second, func() { s.pullWaitsSoon(repo) })
				continue
			} else if err != nil {
				s.stopWait(ctx, repo, p, "after a branch moved, "+lowerFirst(e.Msg))
				continue
			}
			if _, err := s.startWait(ctx, repo, again); err != nil {
				s.stopWait(ctx, repo, again, lowerFirst(gitCoded(err).Msg))
			}
			continue
		}
		switch why, running := s.buildsStand(ctx, repo, p.Wait.SHA); {
		case why == "":
			if err := s.landWait(ctx, repo, p); err != nil {
				slog.Info("pull requests: landing a built merge", "repo", repo, "number", p.Number, "err", err)
			}
		case running:
		case strings.HasPrefix(why, "push this one"):
			s.stopWait(ctx, repo, p, "the builds of the merged result are no longer kept")
		default:
			s.stopWait(ctx, repo, p, strings.Replace(why, "this one", "the merged result", 1))
		}
	}
	if !waiting {
		s.pullWaiting.Delete(repo)
	}
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// pullWaitsSoon is pullWaits for after a build ended.
func (s *Server) pullWaitsSoon(repo string) {
	ctx, cancel := context.WithTimeout(s.baseContext(), 2*time.Minute)
	defer cancel()
	s.pullWaits(ctx, repo)
}

// pullWaitsDue looks at the repositories with a waiting pull request: a
// build that was cancelled or gave up tells nobody. With all set it looks
// at every repository, as after a restart.
func (s *Server) pullWaitsDue(ctx context.Context, all bool) {
	if all {
		repos, err := s.git.List(ctx)
		if err != nil {
			return
		}
		for _, r := range repos {
			s.pullWaits(ctx, r.Name)
		}
		return
	}
	s.pullWaiting.Range(func(k, _ any) bool {
		s.pullWaits(ctx, k.(string))
		return true
	})
}

// mergeNeedsBuilds is why a merge from the panel has to wait for builds,
// or "": the target is a default branch that only takes passed commits,
// and what would land isn't one.
func (s *Server) mergeNeedsBuilds(ctx context.Context, repo string, p githost.Pull, method string) string {
	if s.builds == nil || !s.buildSettings.get(repo).Require {
		return ""
	}
	if def, err := s.git.DefaultBranch(ctx, repo); err != nil || def != p.Base {
		return ""
	}
	if method != githost.MergeForward {
		return "what the merge would put there hasn't been built"
	}
	refs, _ := s.git.Refs(ctx, repo)
	why := s.notPassed(ctx, repo, refs[headsPrefix+p.Head])
	if strings.HasPrefix(why, "push this one") {
		why = "the newest commit of " + p.Head + " hasn't been built"
	}
	return strings.Replace(why, "this one", "the newest commit of "+p.Head, 1)
}
