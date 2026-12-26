package githost

import (
	"context"
	"strconv"
	"strings"
)

// Keeping pull requests in step with their branches. Nothing tells a pull
// request that its branch moved: after a push, and before it is read, each
// open one is compared with the branches as they stand.

// PullChange is something SyncPulls found out about a pull request.
type PullChange struct {
	Pull Pull
	// Kind is the event's: pushed, rewritten, merged or closed.
	Kind string
	Text string
}

// SyncPulls brings the open pull requests of a repository up to date and
// reports what changed. who is the person whose push set it off, if one
// did.
//
// A pull request is merged once its target branch holds its head, however
// that came about: a merge on someone's computer pushed here counts. A
// squash or a rebase made elsewhere leaves different commits, and isn't
// seen as a merge, as on GitHub.
func (h *Host) SyncPulls(ctx context.Context, name, who string) ([]PullChange, error) {
	if ns, err := h.pullNumbers(name); err != nil || len(ns) == 0 {
		return nil, err // nothing to lock for
	}
	unlock, err := h.lockPulls(name)
	if err != nil {
		return nil, err
	}
	defer unlock()
	all, err := h.allPulls(name)
	if err != nil {
		return nil, err
	}
	var tips map[string]string
	var changes []PullChange
	for _, p := range all {
		if p.State != PullOpen {
			continue
		}
		if tips == nil {
			if tips, err = h.branchTips(ctx, name); err != nil {
				return changes, err
			}
		}
		kind, text := h.syncPull(ctx, name, &p, tips)
		if kind == "" {
			continue
		}
		if text != "" {
			p.add(h.now().UTC(), who, kind, text)
			changes = append(changes, PullChange{Pull: p, Kind: kind, Text: text})
		}
		if p.State != PullClosed {
			if err := h.keepPull(ctx, name, p); err != nil {
				return changes, err
			}
		} else if ref := pullKeep + strconv.Itoa(p.Number) + "/merge"; h.hasRef(ctx, name, ref) {
			_, _ = h.run(ctx, h.path(name), 4096, "update-ref", "-d", ref) // a merge that was waiting
		}
		if err := h.writePull(name, p); err != nil {
			return changes, err
		}
	}
	return changes, nil
}

// syncPull compares one open pull request with the branches and changes
// it to match. It returns the kind of event that happened ("" for none)
// and its words; a target that only moved on is "moved" with no words.
func (h *Host) syncPull(ctx context.Context, name string, p *Pull, tips map[string]string) (kind, text string) {
	head, base := tips[p.Head], tips[p.Base]
	now := h.now().UTC()
	switch {
	case head == "":
		p.end(now, PullClosed)
		return "closed", "Closed: the branch " + p.Head + " was deleted"
	case base == "":
		p.end(now, PullClosed)
		return "closed", "Closed: the branch " + p.Base + " it was to go into was deleted"
	case head == p.HeadSHA && base == p.BaseSHA:
		return "", ""
	}
	dir := h.path(name)
	if h.isAncestor(ctx, dir, head, base) {
		// The target holds the head. If the target from before held it
		// too, the branch was moved back onto what was already there.
		if h.isAncestor(ctx, dir, head, p.BaseSHA) {
			p.end(now, PullClosed)
			return "closed", "Closed: " + p.Head + " no longer has commits that " + p.Base + " lacks"
		}
		p.HeadSHA, p.MergedSHA = head, base
		p.end(now, PullMerged)
		return "merged", "Merged: " + p.Base + " now holds these commits"
	}
	old := p.HeadSHA
	p.HeadSHA, p.BaseSHA = head, base
	switch {
	case head == old:
		return "moved", ""
	case !h.isAncestor(ctx, dir, old, head):
		return "rewritten", "The history of " + p.Head + " was rewritten"
	}
	out, _ := h.run(ctx, dir, 4096, "rev-list", "--count", head, "^"+old)
	n, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	if n == 1 {
		return "pushed", "1 commit added"
	}
	return "pushed", strconv.Itoa(n) + " commits added"
}
