package githost

import (
	"context"
	"strconv"
	"strings"
	"time"
)

// Merging once builds pass (docs/GIT.md). The commit the merge would land
// as is made straight away and kept beside the pull request, on no
// branch. The gateway builds that commit; when its builds pass, the
// target branch moves to exactly it, so what was tested is what lands.

// PullWait is a merge that waits for builds.
type PullWait struct {
	Method string `json:"method"`
	Who    string `json:"who,omitempty"`
	// SHA is the commit that lands; BaseSHA and HeadSHA are the branch
	// tips it was made from. Once either moves it no longer stands.
	SHA     string    `json:"sha"`
	BaseSHA string    `json:"baseSha"`
	HeadSHA string    `json:"headSha"`
	Since   time.Time `json:"since"`
}

func (h *Host) hasRef(ctx context.Context, name, ref string) bool {
	out, err := h.run(ctx, h.path(name), 4096, "for-each-ref", "--format=%(refname)", ref)
	return err == nil && strings.TrimSpace(string(out)) == ref
}

// landed marks p merged at commit merged and saves it.
func (h *Host) landed(ctx context.Context, name string, p Pull, base, head, merged, method, who, text string) (Pull, error) {
	now := h.now().UTC()
	p.BaseSHA, p.HeadSHA, p.MergedSHA, p.Method = base, head, merged, method
	p.end(now, PullMerged)
	p.add(now, who, "merged", text)
	if err := h.keepPull(ctx, name, p); err != nil {
		return p, err
	}
	return p, h.writePull(name, p)
}

// WaitMerge makes the commit an open pull request would land as and
// leaves the pull request waiting for that commit's builds. Called again
// after a branch moved, it makes the commit anew.
func (h *Host) WaitMerge(ctx context.Context, name string, n int, in MergeInput) (Pull, error) {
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
	now := h.now().UTC()
	text := "Set to merge into " + p.Base + " " + mergeWords[in.Method] + " once the builds of the result pass"
	if p.Wait != nil {
		text = "A branch moved, so the merged result is being built again"
	}
	p.Wait = &PullWait{Method: in.Method, Who: in.Who, SHA: merged, BaseSHA: base, HeadSHA: head, Since: now}
	p.BaseSHA, p.HeadSHA = base, head
	p.add(now, in.Who, "waiting", text)
	if err := h.keepPull(ctx, name, p); err != nil {
		return p, err
	}
	return p, h.writePull(name, p)
}

// StopWait ends the wait without merging. why is said in the history.
func (h *Host) StopWait(ctx context.Context, name string, n int, who, why string) (Pull, error) {
	unlock, err := h.lockPulls(name)
	if err != nil {
		return Pull{}, err
	}
	defer unlock()
	p, err := h.readPull(name, n)
	if err != nil {
		return p, err
	}
	if p.Wait == nil {
		return p, Errf(CodePullState, "Pull request %d isn't waiting to be merged", p.Number)
	}
	p.Wait = nil
	p.add(h.now().UTC(), who, "stopped", why)
	if err := h.keepPull(ctx, name, p); err != nil {
		return p, err
	}
	return p, h.writePull(name, p)
}

// LandMerge moves the target branch to the commit a waiting merge made,
// which only works while both branches are where that commit was made
// from (CodeMergeMoved otherwise: make it anew with WaitMerge).
func (h *Host) LandMerge(ctx context.Context, name string, n int) (Pull, error) {
	unlock, err := h.lockMerge(name)
	if err != nil {
		return Pull{}, err
	}
	defer unlock()
	p, err := h.readPull(name, n)
	if err != nil {
		return p, err
	}
	w := p.Wait
	if p.State != PullOpen || w == nil {
		return p, Errf(CodePullState, "Pull request %d isn't waiting to be merged", p.Number)
	}
	tips, err := h.branchTips(ctx, name)
	if err != nil {
		return p, err
	}
	if tips[p.Base] != w.BaseSHA || tips[p.Head] != w.HeadSHA {
		return p, Errf(CodeMergeMoved, "%s or %s moved while pull request %d was waiting", p.Base, p.Head, p.Number)
	}
	if _, err := h.run(ctx, h.path(name), 4096, "update-ref", "-m", "pull request "+strconv.Itoa(p.Number), "refs/heads/"+p.Base, w.SHA, w.BaseSHA); err != nil {
		return p, Errf(CodeMergeMoved, "%s moved while pull request %d was being merged", p.Base, p.Number)
	}
	return h.landed(ctx, name, p, w.BaseSHA, w.HeadSHA, w.SHA, w.Method, w.Who, "Its builds passed: merged into "+p.Base+" "+mergeWords[w.Method])
}

// WaitStands reports whether a waiting merge's commit is still made from
// where its two branches are.
func (h *Host) WaitStands(ctx context.Context, name string, p Pull) bool {
	tips, err := h.branchTips(ctx, name)
	return err == nil && p.Wait != nil && tips[p.Base] == p.Wait.BaseSHA && tips[p.Head] == p.Wait.HeadSHA
}
