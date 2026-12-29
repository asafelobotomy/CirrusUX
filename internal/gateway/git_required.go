package gateway

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"cirrusux/internal/build"
	"cirrusux/internal/githost"
)

// Pushes the gateway refuses itself: those that would make a branch or
// tag called HEAD, those that would move a protected tag, and those that
// would move the default branch to a commit whose builds haven't passed
// (docs/GIT.md).

// refusal is why a push is refused: the refs at fault, each with the
// same reason, and what to say of the others in the push.
type refusal struct {
	code githost.Code
	refs map[string]bool
	why  string
	rest string
	// unread is set when the push's list of changes couldn't be read, so
	// it can't be shown to be allowed: what to say, and to write down.
	unread, unreadLog string
}

// refuses is why a push with this head is refused, or nil.
func (s *Server) refuses(ctx context.Context, repo string, head githost.PushHead) *refusal {
	// git's server side would store refs/heads/HEAD, though no clone can
	// check such a branch out. Deleting one that is there stays allowed.
	named := &refusal{code: githost.CodePushName, refs: map[string]bool{}, why: "git keeps the name HEAD for itself: push it under another name", rest: "not done: the same push makes a branch or tag called HEAD"}
	for _, c := range head.Commands {
		if githost.RefusedNewRef(c.Ref) && !c.Deletes() {
			named.refs[c.Ref] = true
		}
	}
	if len(named.refs) > 0 {
		return named
	}
	if tags, unreadable := s.git.RefusedTags(ctx, repo, head); unreadable {
		return &refusal{code: githost.CodeTagsUnread, unread: "Tags are protected in " + repo + ", and this push couldn't be checked against them",
			unreadLog: "Refused a push to " + repo + " that couldn't be checked against its protected tags"}
	} else if len(tags) > 0 {
		x := &refusal{code: githost.CodeTagProtected, refs: map[string]bool{}, why: "this tag is protected: a push can't move or delete it", rest: "not done: the same push changes a protected tag"}
		for _, t := range tags {
			x.refs[t] = true
		}
		return x
	}
	return s.refusesUnbuilt(ctx, repo, head)
}

// refusesUnbuilt holds the default branch to commits that passed, where
// the repository asks for that. Making the branch is always allowed: there
// is nothing it could have been built from.
func (s *Server) refusesUnbuilt(ctx context.Context, repo string, head githost.PushHead) *refusal {
	if s.builds == nil || !s.buildSettings.get(repo).Require {
		return nil
	}
	if !head.OK {
		return &refusal{code: githost.CodeBuildsUnread, unread: "The default branch of " + repo + " only takes commits that passed their builds, and this push couldn't be checked for that",
			unreadLog: "Refused a push to " + repo + " that couldn't be checked for commits without a passed build"}
	}
	def, err := s.git.DefaultBranch(ctx, repo)
	if err != nil {
		return &refusal{code: githost.CodeBuildsUnread, unread: "The default branch of " + repo + " couldn't be read, so this push couldn't be checked",
			unreadLog: "Refused a push to " + repo + " whose default branch couldn't be read"}
	}
	for _, c := range head.Commands {
		if c.Ref != headsPrefix+def || c.Creates() || c.Deletes() {
			continue // git refuses the delete itself
		}
		if why := s.notPassed(ctx, repo, c.New); why != "" {
			return &refusal{code: githost.CodeBuildRequired, refs: map[string]bool{c.Ref: true},
				why: def + " only takes commits that passed their builds: " + why, rest: "not done: the same push moves " + def}
		}
	}
	return nil
}

// notPassed is why commit sha doesn't count as passed, or "". Its newest
// build under each pipeline has to have passed, .cirrus/build.yml's among
// them if the commit has one. Builds of tags don't count: they are
// releases of what is already here.
func (s *Server) notPassed(ctx context.Context, repo, sha string) string {
	why, _ := s.buildsStand(ctx, repo, sha)
	return why
}

// buildsStand is notPassed, and whether waiting could still change the
// answer: a build of the commit is waiting or running.
func (s *Server) buildsStand(ctx context.Context, repo, sha string) (why string, waiting bool) {
	seen := map[string]bool{}
	for _, b := range s.builds.list(repo) { // newest first
		if b.Commit != sha || b.Tag || seen[b.File] {
			continue
		}
		seen[b.File] = true
		switch {
		case !build.Finished(b.State):
			return "the build of this one hasn't finished", true
		case b.State != build.Passed:
			return "the build of this one " + map[string]string{build.Failed: "failed", build.Cancelled: "was cancelled"}[b.State], false
		}
	}
	if len(seen) == 0 {
		return "push this one to another branch first, and build it there", false
	}
	if !seen[""] {
		_, err := s.git.Blob(ctx, repo, sha, build.File)
		var gerr *githost.Error
		if !errors.As(err, &gerr) || gerr.Kind != githost.NotFound {
			return build.File + " hasn't built this one", false
		}
	}
	return "", false
}

// refusePush answers a push the gateway refuses, in git's own words for a
// refused change, so the client shows which branch or tag and why.
// Nothing of the push is kept: git never sees it. It returns what to
// write in the Changelog.
func refusePush(w http.ResponseWriter, body io.Reader, repo string, head githost.PushHead, x *refusal) string {
	_, _ = io.Copy(io.Discard, body) // the client reads the answer only after sending it all
	if x.unread != "" {
		gitError(w, githost.Errf(x.code, "%s", x.unread))
		return x.unreadLog + " (" + string(x.code) + ")"
	}
	var report bytes.Buffer
	var refused []string
	report.WriteString(pktLine("unpack ok\n"))
	for _, c := range head.Commands {
		why := x.rest
		if x.refs[c.Ref] {
			why = x.why + " (" + string(x.code) + ")"
			refused = append(refused, c.Ref)
		}
		report.WriteString(pktLine("ng " + c.Ref + " " + why + "\n"))
	}
	report.WriteString("0000")
	out := report.Bytes()
	if head.Can("side-band-64k") || head.Can("side-band") {
		var banded bytes.Buffer
		for len(out) > 0 {
			n := min(len(out), 900)
			banded.WriteString(pktLine("\x01" + string(out[:n])))
			out = out[n:]
		}
		banded.WriteString("0000")
		out = banded.Bytes()
	}
	w.Header().Set("Content-Type", "application/x-git-receive-pack-result")
	w.Header().Set("Cache-Control", "no-cache")
	if head.Can("report-status") || head.Can("report-status-v2") {
		_, _ = w.Write(out)
	}
	return strings.TrimSpace("Pushed to " + repo + ": " + shortRefs(refused) + " (refused, " + string(x.code) + ")")
}
