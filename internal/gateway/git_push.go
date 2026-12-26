package gateway

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"cirrusux/internal/githost"
)

// What the gateway decides about a push before git runs it: whether it
// may rewrite history (protected branches, docs/GIT.md), and what its
// push options ask for. Afterwards, what it changed, for the Changelog.

// pushHeadLimit is how much of a push is read to find what it changes. A
// longer list of changes isn't read, and the push is treated as touching
// every branch.
const pushHeadLimit = 1 << 20

// skipBuildsOption is the push option that keeps a push from starting
// builds: git push -o ci.skip
const skipBuildsOption = "ci.skip"

type peekedBody struct {
	io.Reader
	io.Closer
}

// peekPush reads the head of a push and returns it with a body that
// still holds the whole request.
func peekPush(r *http.Request, body io.ReadCloser) (githost.PushHead, io.ReadCloser) {
	if r.Header.Get("Content-Encoding") != "" {
		return githost.PushHead{}, body // git doesn't compress pushes; this one isn't guessed at
	}
	head, took := githost.ReadPushHead(body, pushHeadLimit)
	return head, peekedBody{io.MultiReader(bytes.NewReader(took), body), body}
}

// gitServeConfig is the git config a clone, fetch or push is served
// with. It is given with each request, not written into repositories, so
// every repository has it, whenever it was made.
func (s *Server) gitServeConfig(denyRewrite bool) []string {
	conf := [][2]string{
		// Partial clones: git clone --filter=blob:none
		{"uploadpack.allowFilter", "true"},
		// Check what a push brings before keeping it: damaged objects and
		// the file names and .gitmodules tricks that attack a clone are
		// refused. Old faults that harm nothing and are common in long
		// histories are let through.
		{"receive.fsckObjects", "true"},
		{"receive.fsck.zeroPaddedFilemode", "warn"},
		{"receive.fsck.badTimezone", "warn"},
		{"receive.fsck.missingSpaceBeforeDate", "warn"},
		{"receive.fsck.missingSpaceBeforeEmail", "warn"},
		{"receive.advertisePushOptions", "true"},
	}
	// receive-pack counts what it reads after gzip is undone, so this
	// also caps a small compressed body that inflates hugely.
	if s.cfg.GitMaxPush > 0 {
		conf = append(conf, [2]string{"receive.maxInputSize", strconv.FormatInt(s.cfg.GitMaxPush, 10)})
	}
	if denyRewrite {
		conf = append(conf, [2]string{"receive.denyNonFastForwards", "true"})
	}
	env := []string{"GIT_CONFIG_COUNT=" + strconv.Itoa(len(conf))}
	for i, kv := range conf {
		n := strconv.Itoa(i)
		env = append(env, "GIT_CONFIG_KEY_"+n+"="+kv[0], "GIT_CONFIG_VALUE_"+n+"="+kv[1])
	}
	return env
}

// maxPushNamed is how many changed branches and tags a push's Changelog
// line names.
const maxPushNamed = 6

// pushSummary says what a push did, from what it asked for and where the
// branches and tags are now: "main, new tag v1.2". refused is the code of
// each one git refused. Empty when it can't be told.
func (s *Server) pushSummary(ctx context.Context, repo string, head githost.PushHead, refused map[string]githost.Code) string {
	if !head.OK || len(head.Commands) == 0 {
		return ""
	}
	after, err := s.git.Refs(ctx, repo)
	if err != nil {
		return ""
	}
	var parts []string
	for i, c := range head.Commands {
		if i == maxPushNamed {
			parts = append(parts, fmt.Sprintf("and %d more", len(head.Commands)-i))
			break
		}
		kind, name := "branch", strings.TrimPrefix(c.Ref, headsPrefix)
		if n, ok := strings.CutPrefix(c.Ref, tagsPrefix); ok {
			kind, name = "tag", n
		} else if name == c.Ref {
			parts = append(parts, c.Ref) // notes and the like: not followed here
			continue
		}
		now, there := after[c.Ref]
		switch {
		case c.Deletes() && !there:
			parts = append(parts, "deleted "+kind+" "+name)
		case c.Deletes() || now != c.New:
			why := " (refused)"
			if code := refused[c.Ref]; code != "" {
				why = " (refused, " + string(code) + ")"
			}
			parts = append(parts, name+why)
		case c.Creates():
			parts = append(parts, "new "+kind+" "+name)
		case kind == "tag":
			parts = append(parts, "tag "+name+" (moved)")
		case !s.git.IsAncestor(ctx, repo, c.Old, c.New):
			parts = append(parts, name+" (history rewritten)")
		default:
			parts = append(parts, name)
		}
	}
	return strings.Join(parts, ", ")
}

// refusePush answers a push that would move or delete protected tags,
// in git's own words for a refused change, so the client shows which
// tag and why. Nothing of the push is kept: git never sees it. It
// returns what to write in the Changelog.
func refusePush(w http.ResponseWriter, body io.Reader, repo string, head githost.PushHead, tags []string, unreadable bool) string {
	_, _ = io.Copy(io.Discard, body) // the client reads the answer only after sending it all
	if unreadable {
		gitError(w, githost.Errf(githost.CodeTagsUnread, "Tags are protected in %s, and this push couldn't be checked against them", repo))
		return "Refused a push to " + repo + " that couldn't be checked against its protected tags (" + string(githost.CodeTagsUnread) + ")"
	}
	var report bytes.Buffer
	report.WriteString(pktLine("unpack ok\n"))
	for _, c := range head.Commands {
		why := "not done: the same push changes a protected tag"
		if slices.Contains(tags, c.Ref) {
			why = "this tag is protected: a push can't move or delete it (" + string(githost.CodeTagProtected) + ")"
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
	return "Pushed to " + repo + ": " + shortRefs(tags) + " (refused, " + string(githost.CodeTagProtected) + ")"
}

// protectionWords says a repository's protection in the Changelog's
// words. tags is empty when only the branches' choice is being set.
func protectionWords(mode, tags string) string {
	words := map[string]string{
		githost.ProtectDefault: "the default branch can't be rewritten",
		githost.ProtectAll:     "no branch can be rewritten",
		githost.ProtectOff:     "any branch can be rewritten",
	}[mode]
	if t := map[string]string{
		githost.TagsVersions: "version tags can't be moved or deleted",
		githost.TagsAll:      "no tag can be moved or deleted",
		githost.TagsOff:      "any tag can be moved or deleted",
	}[tags]; t != "" {
		words += "; " + t
	}
	return words
}
