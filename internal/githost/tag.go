package githost

import (
	"context"
	"strings"
)

// DefaultBranch is the branch HEAD names.
func (h *Host) DefaultBranch(ctx context.Context, name string) (string, error) {
	if err := h.need(name); err != nil {
		return "", err
	}
	out, err := h.run(ctx, h.path(name), 4096, "symbolic-ref", "--short", "HEAD")
	return strings.TrimSpace(string(out)), err
}

// Tag makes the tag at sha, a commit of the repository. A name already
// taken is refused: a tag is never moved.
func (h *Host) Tag(ctx context.Context, name, tag, sha string) error {
	return h.RestoreRef(ctx, name, "refs/tags/"+tag, sha)
}
