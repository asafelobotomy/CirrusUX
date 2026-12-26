package githost

import (
	"context"
	"strconv"
	"strings"
)

// Comparing two branches: what one has added since it parted from the
// other. A pull request's page is this (docs/GIT.md).

// compareCommits is how many of a comparison's commits are listed.
const compareCommits = 250

// Comparison is what head has that base lacks.
type Comparison struct {
	// Base and Head are the commits compared.
	Base string `json:"base"`
	Head string `json:"head"`
	// MergeBase is where the two parted: the changes are counted from
	// there, so what base did since isn't shown as undone. It is empty
	// when they share no history, and the changes are then against Base.
	MergeBase string `json:"mergeBase"`
	// Ahead is how many commits head has that base lacks; Behind, how
	// many base has that head lacks.
	Ahead  int `json:"ahead"`
	Behind int `json:"behind"`
	// Commits are head's own, newest first, up to 250 of them.
	Commits   []Commit   `json:"commits"`
	Files     []FileDiff `json:"files"`
	Truncated bool       `json:"truncated"`
}

// Compare says what head (a branch, tag or commit) has that base lacks,
// with the limits a commit's page has.
func (h *Host) Compare(ctx context.Context, name, base, head string) (Comparison, error) {
	ctx, cancel := context.WithTimeout(ctx, browseTimeout)
	defer cancel()
	c := Comparison{Commits: []Commit{}, Files: []FileDiff{}}
	for _, side := range []struct {
		ref string
		sha *string
	}{{base, &c.Base}, {head, &c.Head}} {
		sha, empty, err := h.resolve(ctx, name, side.ref)
		if err != nil {
			return c, err
		}
		if empty || side.ref == "" {
			return c, Errf(CodeNoRef, "Name the two branches to compare in %s", name)
		}
		*side.sha = sha
	}
	return h.compare(ctx, name, c)
}

// compare fills in a comparison whose Base and Head are full commit ids.
func (h *Host) compare(ctx context.Context, name string, c Comparison) (Comparison, error) {
	p := h.path(name)
	// No common history is an answer, not a failure: merge-base exits 1.
	if out, err := h.run(ctx, p, 4096, "merge-base", c.Base, c.Head); err == nil {
		c.MergeBase = strings.TrimSpace(string(out))
	}
	out, err := h.run(ctx, p, 4096, "rev-list", "--left-right", "--count", c.Base+"..."+c.Head)
	if err != nil {
		return c, err
	}
	if f := strings.Fields(string(out)); len(f) == 2 {
		c.Behind, _ = strconv.Atoi(f[0])
		c.Ahead, _ = strconv.Atoi(f[1])
	}
	if c.Ahead == 0 {
		return c, nil
	}
	out, err = h.run(ctx, p, 4<<20, "log", "--format="+commitFormat, "--max-count="+strconv.Itoa(compareCommits), c.Head, "^"+c.Base)
	if err != nil {
		return c, err
	}
	for _, f := range records(out, 6) {
		c.Commits = append(c.Commits, commitFrom(f))
	}
	from := c.MergeBase
	if from == "" {
		from = c.Base
	}
	w := &capWriter{n: diffBytes + 1<<20}
	err = h.exec(ctx, p, w, nil, "-c", "core.quotePath=false", "diff", "--patch", "--find-renames", "--no-color", "--no-ext-diff",
		"--end-of-options", from, c.Head)
	if err != nil {
		return c, err
	}
	c.Files, c.Truncated = parsePatch(w.buf.Bytes(), diffFiles, diffBytes)
	c.Truncated = c.Truncated || w.over
	return c, nil
}
