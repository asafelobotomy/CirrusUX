package githost

import (
	"context"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Opening, editing, closing and reopening pull requests.

// PullInput is what a person gives to open a pull request.
type PullInput struct {
	Title, Body string
	// Base is the branch to go into: the default branch when empty.
	Base, Head string
	Who        string
}

func cleanPullText(title, body string) (string, string, error) {
	title = strings.Join(strings.Fields(title), " ")
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	switch {
	case title == "":
		return "", "", Errf(CodePullText, "Give the pull request a title")
	case utf8.RuneCountInString(title) > maxPullTitle:
		return "", "", Errf(CodePullText, "A title can be up to %d characters", maxPullTitle)
	case len(body) > maxPullBody || !utf8.ValidString(body) || strings.ContainsRune(body, 0):
		return "", "", Errf(CodePullText, "A description can be up to %d KB of text", maxPullBody>>10)
	}
	return title, body, nil
}

// pullSides checks that head can go into base: two branches that exist,
// head with commits base lacks, and no other open pull request for the
// same two. It returns their commits.
func (h *Host) pullSides(ctx context.Context, name, base, head string, except int) (baseSHA, headSHA string, err error) {
	for _, b := range []string{base, head} {
		if err := validBranch(b); err != nil {
			return "", "", err
		}
	}
	if base == head {
		return "", "", Errf(CodePullBranches, "A pull request needs two different branches, and both are %s", base)
	}
	tips, err := h.branchTips(ctx, name)
	if err != nil {
		return "", "", err
	}
	for _, b := range []string{base, head} {
		if tips[b] == "" {
			return "", "", Errf(CodePullNoBranch, "There's no branch called %s in %s", b, name)
		}
	}
	out, err := h.run(ctx, h.path(name), 4096, "rev-list", "--count", tips[head], "^"+tips[base])
	if err != nil {
		return "", "", err
	}
	if strings.TrimSpace(string(out)) == "0" {
		return "", "", Errf(CodePullNothing, "%s has no commits that %s lacks, so there is nothing to merge", head, base)
	}
	all, err := h.allPulls(name)
	if err != nil {
		return "", "", err
	}
	for _, p := range all {
		if p.State == PullOpen && p.Number != except && p.Head == head && p.Base == base {
			return "", "", Errf(CodePullExists, "Pull request %d already brings %s into %s", p.Number, head, base)
		}
	}
	return tips[base], tips[head], nil
}

// OpenPull opens a pull request and gives it the next number.
func (h *Host) OpenPull(ctx context.Context, name string, in PullInput) (Pull, error) {
	title, body, err := cleanPullText(in.Title, in.Body)
	if err != nil {
		return Pull{}, err
	}
	unlock, err := h.lockPulls(name)
	if err != nil {
		return Pull{}, err
	}
	defer unlock()
	base := in.Base
	if base == "" {
		if base, err = h.DefaultBranch(ctx, name); err != nil {
			return Pull{}, err
		}
	}
	p := Pull{Title: title, Body: body, Base: base, Head: in.Head, State: PullOpen, Author: in.Who, Opened: h.now().UTC()}
	if p.BaseSHA, p.HeadSHA, err = h.pullSides(ctx, name, base, in.Head, 0); err != nil {
		return Pull{}, err
	}
	ns, err := h.pullNumbers(name)
	if err != nil {
		return Pull{}, err
	}
	p.Number = 1
	if len(ns) > 0 {
		p.Number = ns[len(ns)-1] + 1
	}
	p.add(p.Opened, in.Who, "opened", "Opened, to bring "+p.Head+" into "+p.Base)
	if err := h.keepPull(ctx, name, p); err != nil {
		return Pull{}, err
	}
	return p, h.writePull(name, p)
}

// PullEdit is a change to a pull request; nil leaves a part as it is.
type PullEdit struct {
	Title, Body, Base *string
	Who               string
}

// EditPull changes a pull request's title, description or target branch.
// The target can change only while it is open.
func (h *Host) EditPull(ctx context.Context, name string, n int, e PullEdit) (Pull, error) {
	unlock, err := h.lockPulls(name)
	if err != nil {
		return Pull{}, err
	}
	defer unlock()
	p, err := h.readPull(name, n)
	if err != nil {
		return p, err
	}
	title, body := p.Title, p.Body
	if e.Title != nil {
		title = *e.Title
	}
	if e.Body != nil {
		body = *e.Body
	}
	if title, body, err = cleanPullText(title, body); err != nil {
		return p, err
	}
	now := h.now().UTC()
	if title != p.Title {
		p.add(now, e.Who, "edited", "Changed the title from "+strconv.Quote(p.Title))
	}
	if body != p.Body {
		p.add(now, e.Who, "edited", "Changed the description")
	}
	p.Title, p.Body = title, body
	if e.Base != nil && *e.Base != p.Base {
		if p.State != PullOpen {
			return p, errPullState(p, "change where it goes")
		}
		if p.BaseSHA, p.HeadSHA, err = h.pullSides(ctx, name, *e.Base, p.Head, p.Number); err != nil {
			return p, err
		}
		p.add(now, e.Who, "retargeted", "Changed to go into "+*e.Base+" instead of "+p.Base)
		p.Base = *e.Base
		if err := h.keepPull(ctx, name, p); err != nil {
			return p, err
		}
	}
	return p, h.writePull(name, p)
}

func errPullState(p Pull, what string) error {
	return Errf(CodePullState, "Pull request %d is %s, so you can't %s", p.Number, p.State, what)
}

// ClosePull closes an open pull request without merging it. Its branch
// stays as it is.
func (h *Host) ClosePull(ctx context.Context, name string, n int, who string) (Pull, error) {
	unlock, err := h.lockPulls(name)
	if err != nil {
		return Pull{}, err
	}
	defer unlock()
	p, err := h.readPull(name, n)
	if err != nil {
		return p, err
	}
	if p.State != PullOpen {
		return p, errPullState(p, "close it")
	}
	now := h.now().UTC()
	p.end(now, PullClosed)
	p.add(now, who, "closed", "Closed without merging")
	return p, h.writePull(name, p)
}

// ReopenPull opens a closed pull request again, if its two branches are
// still there and still differ.
func (h *Host) ReopenPull(ctx context.Context, name string, n int, who string) (Pull, error) {
	unlock, err := h.lockPulls(name)
	if err != nil {
		return Pull{}, err
	}
	defer unlock()
	p, err := h.readPull(name, n)
	if err != nil {
		return p, err
	}
	if p.State != PullClosed {
		return p, errPullState(p, "reopen it")
	}
	if p.BaseSHA, p.HeadSHA, err = h.pullSides(ctx, name, p.Base, p.Head, p.Number); err != nil {
		return p, err
	}
	p.State, p.Closed = PullOpen, nil
	p.add(h.now().UTC(), who, "reopened", "Reopened")
	if err := h.keepPull(ctx, name, p); err != nil {
		return p, err
	}
	return p, h.writePull(name, p)
}
