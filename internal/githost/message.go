package githost

import (
	"context"
	"regexp"
)

// skipRe is the note in a commit's message that asks for no builds, in
// the spellings GitHub and GitLab take.
var skipRe = regexp.MustCompile(`(?i)\[(skip ci|ci skip|no ci|skip actions|actions skip)\]`)

// AsksNoBuilds reports whether the message of a commit asks that pushing
// it starts no builds: [skip ci] and the like.
func (h *Host) AsksNoBuilds(ctx context.Context, name, sha string) bool {
	if h.need(name) != nil || !isObjectID(sha) {
		return false
	}
	out, err := h.run(ctx, h.path(name), 64<<10, "log", "-1", "--format=%B", sha)
	return err == nil && skipRe.Match(out)
}
