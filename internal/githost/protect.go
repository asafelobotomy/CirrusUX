package githost

import (
	"context"
	"regexp"
	"strings"
)

// Protected branches: whose history a push may rewrite (a forced push).
// The choice is kept in the repository's own config, so it moves with a
// rename and comes back with a restore. Deleting the default branch by a
// push is refused by git itself, whatever is chosen here.
const (
	ProtectDefault = "default" // the default branch can't be rewritten
	ProtectAll     = "all"     // no branch can be rewritten
	ProtectOff     = "off"     // any branch can be rewritten
)

const protectKey = "cirrus.protect"

// ValidProtect checks a protection choice.
func ValidProtect(mode string) error {
	switch mode {
	case ProtectDefault, ProtectAll, ProtectOff:
		return nil
	}
	return Errf(CodeSetting, "Protection is default, all or off")
}

// Protect is a repository's protection: ProtectDefault unless set.
func (h *Host) Protect(ctx context.Context, name string) (string, error) {
	if err := h.need(name); err != nil {
		return "", err
	}
	return h.protect(ctx, h.path(name)), nil
}

func (h *Host) protect(ctx context.Context, p string) string {
	out, _ := h.run(ctx, p, 4096, "config", "--default", ProtectDefault, "--get", protectKey)
	if mode := strings.TrimSpace(string(out)); ValidProtect(mode) == nil {
		return mode
	}
	return ProtectDefault
}

// SetProtect changes a repository's protection and returns the old one.
func (h *Host) SetProtect(ctx context.Context, name, mode string) (string, error) {
	if err := ValidProtect(mode); err != nil {
		return "", err
	}
	if err := h.need(name); err != nil {
		return "", err
	}
	unlock, err := h.lock(name)
	if err != nil {
		return "", err
	}
	defer unlock()
	p := h.path(name)
	old := h.protect(ctx, p)
	_, err = h.run(ctx, p, 4096, "config", protectKey, mode)
	return old, err
}

// DeniesRewrite reports whether a push with this head must not rewrite
// history. A head that couldn't be read counts as touching the default
// branch. git's switch covers every branch of the push, so a push that
// rewrites another branch together with a protected one is refused too.
func (h *Host) DeniesRewrite(ctx context.Context, name string, head PushHead) bool {
	mode, err := h.Protect(ctx, name)
	if err != nil || mode == ProtectAll {
		return true
	}
	if mode == ProtectOff {
		return false
	}
	if !head.OK {
		return true
	}
	def, err := h.DefaultBranch(ctx, name)
	if err != nil {
		return true
	}
	for _, c := range head.Commands {
		if c.Ref == "refs/heads/"+def {
			return true
		}
	}
	return false
}

// IsAncestor reports whether commit old is part of new's history, which
// is what makes a push of new over old an ordinary one.
func (h *Host) IsAncestor(ctx context.Context, name, old, new string) bool {
	if h.need(name) != nil || !isObjectID(old) || !isObjectID(new) {
		return false
	}
	return h.isAncestor(ctx, h.path(name), old, new)
}

// Protected tags: which tags a push may move or delete. New tags can
// always be pushed, and the panel can still delete one (with its undo).
const (
	TagsVersions = "versions" // tags that name a version: v1.2, 1.0.0
	TagsAll      = "all"
	TagsOff      = "off"
)

const protectTagsKey = "cirrus.protectTags"

var versionTagRe = regexp.MustCompile(`^v?[0-9]`)

// ValidProtectTags checks a tag protection choice.
func ValidProtectTags(mode string) error {
	switch mode {
	case TagsVersions, TagsAll, TagsOff:
		return nil
	}
	return Errf(CodeSetting, "Tag protection is versions, all or off")
}

func (h *Host) protectTags(ctx context.Context, p string) string {
	out, _ := h.run(ctx, p, 4096, "config", "--default", TagsVersions, "--get", protectTagsKey)
	if mode := strings.TrimSpace(string(out)); ValidProtectTags(mode) == nil {
		return mode
	}
	return TagsVersions
}

// SetProtectTags changes a repository's tag protection and returns the
// old one.
func (h *Host) SetProtectTags(ctx context.Context, name, mode string) (string, error) {
	if err := ValidProtectTags(mode); err != nil {
		return "", err
	}
	if err := h.need(name); err != nil {
		return "", err
	}
	unlock, err := h.lock(name)
	if err != nil {
		return "", err
	}
	defer unlock()
	p := h.path(name)
	old := h.protectTags(ctx, p)
	_, err = h.run(ctx, p, 4096, "config", protectTagsKey, mode)
	return old, err
}

// RefusedTags names the protected tags a push would move or delete.
// unreadable is set when tags are protected and the push's list of
// changes couldn't be read, so it can't be shown to leave them alone.
func (h *Host) RefusedTags(ctx context.Context, name string, head PushHead) (tags []string, unreadable bool) {
	if h.need(name) != nil {
		return nil, true
	}
	mode := h.protectTags(ctx, h.path(name))
	if mode == TagsOff {
		return nil, false
	}
	if !head.OK {
		return nil, true
	}
	for _, c := range head.Commands {
		tag, ok := strings.CutPrefix(c.Ref, "refs/tags/")
		if ok && !c.Creates() && (mode == TagsAll || versionTagRe.MatchString(tag)) {
			tags = append(tags, c.Ref)
		}
	}
	return tags, false
}
