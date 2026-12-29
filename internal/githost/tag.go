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

// maxTagMessage is the longest message a tag made in the panel can have.
const maxTagMessage = 2000

// Tagger is who an annotated tag says made it.
type Tagger struct{ Name, Email string }

// ident makes s fit for a name or address in git's objects, which end
// one at a newline or an angle bracket.
func ident(s, otherwise string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '<' || r == '>' {
			return -1
		}
		return r
	}, s))
	if s == "" {
		return otherwise
	}
	return s
}

// ValidTag checks a tag's name and message.
func ValidTag(tag, message string) error {
	if err := validNewRef(tag); err != nil {
		return err
	}
	if len(message) > maxTagMessage || strings.Contains(message, "\x00") {
		return Errf(CodeSetting, "A tag's message is up to %d characters", maxTagMessage)
	}
	return nil
}

// Commit is the id of the commit a branch, tag or commit id names; ""
// stands for the default branch. An empty repository has none.
func (h *Host) Commit(ctx context.Context, name, ref string) (string, error) {
	sha, empty, err := h.resolve(ctx, name, ref)
	if err == nil && empty {
		return "", Errf(CodeEmpty, "%s has no commits yet. Push some first", name)
	}
	return sha, err
}

// CreateTag makes a tag at target (a branch, tag or commit id, or "" for
// the default branch) and returns the commit it names. With a message it
// is an annotated tag by who; without one, a plain name for the commit. A
// name already taken is refused.
func (h *Host) CreateTag(ctx context.Context, name, tag, target, message string, who Tagger) (string, error) {
	if err := ValidTag(tag, message); err != nil {
		return "", err
	}
	sha, err := h.Commit(ctx, name, target)
	if err != nil {
		return "", err
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return sha, h.Tag(ctx, name, tag, sha)
	}
	unlock, err := h.lock(name)
	if err != nil {
		return "", err
	}
	defer unlock()
	p := h.path(name)
	if _, err := h.run(ctx, p, 4096, "rev-parse", "--verify", "--quiet", "--end-of-options", "refs/tags/"+tag); err == nil {
		return "", Errf(CodeRefExists, "%s already exists", tag)
	}
	if err := h.roomFor(ctx, p, "tag", tag); err != nil {
		return "", err
	}
	env := []string{"GIT_COMMITTER_NAME=" + ident(who.Name, "CirrusUX"), "GIT_COMMITTER_EMAIL=" + ident(who.Email, "cirrusux@localhost")}
	// verbatim: a line that starts with # is part of the message.
	w := &limitWriter{n: 4096}
	err = h.execIn(ctx, p, strings.NewReader(message+"\n"), w, env, "tag", "--annotate", "--cleanup=verbatim", "--file=-", "--", tag, sha)
	return sha, err
}
