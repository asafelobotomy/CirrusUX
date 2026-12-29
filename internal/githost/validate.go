package githost

import (
	"path"
	"regexp"
	"strings"
)

var (
	nameRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	commitRe = regexp.MustCompile(`^[0-9a-f]{4,64}$`)
)

// ValidName checks a repository name: lower case letters, digits, dot,
// dash and underscore, starting with a letter or digit, up to 64
// characters, not ending in .git.
func ValidName(name string) error {
	if !nameRe.MatchString(name) || strings.HasSuffix(name, ".git") {
		return Errf(CodeRepoName, "A repository name uses lower-case letters, digits, dots, dashes and underscores, starts with a letter or digit, is up to 64 characters and doesn't end in .git")
	}
	return nil
}

// validBranch checks the shape of a branch or tag name, as git's
// check-ref-format would, and refuses anything that could pass for an
// option.
func validBranch(name string) error {
	bad := name == "" || len(name) > 255 || strings.HasPrefix(name, "-") ||
		strings.Contains(name, "..") || strings.Contains(name, "//") || strings.Contains(name, "@{") ||
		strings.HasSuffix(name, "/") || strings.HasSuffix(name, ".") || strings.HasSuffix(name, ".lock") ||
		strings.HasPrefix(name, "/") || strings.ContainsAny(name, " ~^:?*[\\")
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			bad = true
		}
	}
	// git also refuses a lone @, and any part between slashes that starts
	// with a dot or ends in .lock.
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			bad = true
		}
	}
	if bad || name == "@" {
		return Errf(CodeRefName, "%q isn't a usable branch or tag name", name)
	}
	return nil
}

// validNewRef checks a name for a branch or tag that is about to be
// made. Besides the shape, it refuses HEAD: git would store it, but
// `git branch HEAD` and `git tag HEAD` refuse it, and a clone can't check
// such a branch out, since it collides with the remote's own HEAD. An
// old one can still be read and deleted, so validBranch lets it be.
func validNewRef(name string) error {
	if err := validBranch(name); err != nil {
		return err
	}
	if name == "HEAD" {
		return Errf(CodeRefName, "git keeps the name HEAD for itself, so a branch or tag can't have it")
	}
	return nil
}

// RefusedNewRef reports whether a full ref (refs/heads/x, refs/tags/x)
// is one that must not be made here though git would take it.
func RefusedNewRef(ref string) bool {
	return ref == "refs/heads/HEAD" || ref == "refs/tags/HEAD"
}

// nameClash is the existing name that stops short from being made beside
// it: git keeps a/b as a file inside the folder a, so a and a/b can't
// both be branches (or both be tags). "" when nothing is in the way.
func nameClash(short string, existing []string) string {
	for _, e := range existing {
		if strings.HasPrefix(e, short+"/") || strings.HasPrefix(short, e+"/") {
			return e
		}
	}
	return ""
}

// validCommit checks a commit id: 4 to 64 lower-case hex digits.
func validCommit(sha string) error {
	if !commitRe.MatchString(sha) {
		return Errf(CodeRefName, "%q isn't a commit id", sha)
	}
	return nil
}

// cleanPath tidies a path inside a repository. "" is the top folder.
func cleanPath(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	if strings.HasPrefix(p, "/") {
		return "", Errf(CodePath, "A path inside a repository can't start with /")
	}
	c := path.Clean(p)
	for _, part := range strings.Split(c, "/") {
		// A leading "-" is fine: every use puts the path after "--" or
		// inside a <commit>:<path> spec.
		if part == ".." {
			return "", Errf(CodePath, "%q isn't a usable path", p)
		}
	}
	if c == "." {
		return "", nil
	}
	return c, nil
}
