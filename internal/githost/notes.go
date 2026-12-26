package githost

import (
	"context"
	"fmt"
	"strings"
)

// maxNoteCommits is how many commits a release's written notes list.
const maxNoteCommits = 200

// Notes writes a release's notes from its commits: one line for each
// since the release before it, newest first. ref is the tag, or what it
// is about to be made at. The release before is the nearest earlier tag;
// for a full release, the nearest that isn't a pre-release, so 1.2.0
// lists what its release candidates did too.
func (h *Host) Notes(ctx context.Context, name, ref, tag string) (string, error) {
	sha, err := h.Commit(ctx, name, ref)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, browseTimeout)
	defer cancel()
	p := h.path(name)
	args := []string{"describe", "--tags", "--abbrev=0"}
	if !IsPrerelease(tag) {
		args = append(args, "--exclude=*-*")
	}
	since, span := "", sha
	// From the parent, so that a tag on this commit isn't the one before
	// it. The first commit has no parent, and a first release no tag.
	if _, err := h.run(ctx, p, 4096, "rev-parse", "--verify", "--quiet", sha+"^"); err == nil {
		if out, err := h.run(ctx, p, 4096, append(args, sha+"^")...); err == nil {
			since = strings.TrimSpace(string(out))
			span = "refs/tags/" + since + ".." + sha
		}
	}
	out, err := h.run(ctx, p, 1<<20, "log", "--no-merges", fmt.Sprintf("--max-count=%d", maxNoteCommits+1), "--format=%h%x00%s", span, "--")
	if err != nil {
		return "", err
	}
	list := records(out, 2)
	var b strings.Builder
	if since == "" {
		b.WriteString("The first release.\n\n")
	} else {
		b.WriteString("Changes since " + since + ":\n\n")
	}
	for i, c := range list {
		if i == maxNoteCommits {
			b.WriteString("- and earlier ones\n")
			break
		}
		b.WriteString("- " + c[1] + " (" + c[0] + ")\n")
	}
	return b.String(), nil
}
