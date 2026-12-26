package githost

import (
	"context"
	"errors"
	"regexp"
	"strings"
)

// Copying a repository out to GitHub or another Git server (remote.go).
// Only over HTTPS, the token only to that host, and never with force: a branch that has
// commits there this copy lacks is refused, not overwritten.

var gitHubURLRe = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)

// CheckGitHubURL reports whether url names a repository on github.com.
func CheckGitHubURL(url string) error {
	if !gitHubURLRe.MatchString(url) || strings.HasSuffix(url, "/.") || strings.HasSuffix(url, "/..") {
		return Errf(CodeCopyAddress, "Write the GitHub address as https://github.com/owner/repository")
	}
	return nil
}

// PushOut pushes refs (full names, such as refs/heads/main) of a
// repository to its copy at url, signing in with user and token. They go
// to git through its environment, which other users can't read.
func (h *Host) PushOut(ctx context.Context, name, url, user, token string, refs []string) error {
	if err := h.need(name); err != nil {
		return err
	}
	to, conf, env, err := h.remote(ctx, url, user, token)
	if err != nil {
		return err
	}
	if len(refs) == 0 {
		return nil
	}
	env = append(env, "GIT_CONFIG_PARAMETERS="+configParams(conf...))
	args := []string{"push", "--porcelain", "--no-verify", to}
	for _, r := range refs {
		args = append(args, r+":"+r)
	}
	place := Place(url)
	p := h.path(name)
	err = h.execBox(ctx, box{write: []string{p}}.reaching(to), p, nil, &limitWriter{n: 64 << 10}, env, args...)
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeGit {
		return err
	}
	switch low := strings.ToLower(e.stderr); {
	case strings.Contains(low, "non-fast-forward") || strings.Contains(low, "updates were rejected") || strings.Contains(low, "fetch first") || strings.Contains(low, "[rejected]"):
		return Errf(CodeCopyBehind, "%s has commits this server doesn't, so nothing was overwritten. Bring them in first", place)
	case strings.Contains(low, "authentication failed") || strings.Contains(low, "invalid username") || strings.Contains(low, "could not read username") || strings.Contains(low, "403") || strings.Contains(low, "permission"):
		return Errf(CodeCopyDenied, "%s refused the token: it needs write access to this repository's contents", place)
	case strings.Contains(low, "not found") || strings.Contains(low, "404"):
		return Errf(CodeCopyNoRepo, "%s has no such repository, or the token can't see it", place)
	case strings.Contains(low, "could not resolve") || strings.Contains(low, "failed to connect") || strings.Contains(low, "timed out"):
		return Errf(CodeCopyReach, "%s couldn't be reached", place)
	}
	return Errf(CodeCopy, "git couldn't push to %s (the gateway's log has git's words)", place)
}
