package githost

import (
	"context"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
)

// Copying a repository out to GitHub. Only GitHub over HTTPS, so the token
// is never sent anywhere else, and never with force: a branch that has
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
// repository to its copy on GitHub, signing in with token. The token goes
// to git through its environment, which other users can't read.
func (h *Host) PushOut(ctx context.Context, name, url, token string, refs []string) error {
	if err := h.need(name); err != nil {
		return err
	}
	if err := CheckGitHubURL(url); err != nil {
		return err
	}
	if len(refs) == 0 {
		return nil
	}
	auth := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
	env := []string{"GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_0=http.https://github.com/.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic " + auth,
		"GIT_CONFIG_KEY_1=credential.helper", "GIT_CONFIG_VALUE_1="}
	if h.GitHubBase != "" { // a test's stand-in for github.com
		url = h.GitHubBase + strings.TrimPrefix(url, "https://github.com/")
	}
	args := []string{"push", "--porcelain", "--no-verify", url}
	for _, r := range refs {
		args = append(args, r+":"+r)
	}
	err := h.exec(ctx, h.path(name), &limitWriter{n: 64 << 10}, env, args...)
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeGit {
		return err
	}
	switch low := strings.ToLower(e.stderr); {
	case strings.Contains(low, "non-fast-forward") || strings.Contains(low, "updates were rejected") || strings.Contains(low, "fetch first") || strings.Contains(low, "[rejected]"):
		return Errf(CodeCopyBehind, "GitHub has commits this server doesn't, so nothing was overwritten. Bring them here first (pull from GitHub, push to CirrusUX)")
	case strings.Contains(low, "authentication failed") || strings.Contains(low, "invalid username") || strings.Contains(low, "403") || strings.Contains(low, "permission"):
		return Errf(CodeCopyDenied, "GitHub refused the token: it needs write access to this repository's contents")
	case strings.Contains(low, "not found"):
		return Errf(CodeCopyNoRepo, "GitHub has no such repository, or the token can't see it")
	case strings.Contains(low, "could not resolve") || strings.Contains(low, "failed to connect") || strings.Contains(low, "timed out"):
		return Errf(CodeCopyReach, "GitHub couldn't be reached")
	}
	return Errf(CodeCopy, "git couldn't push to GitHub (the gateway's log has git's words)")
}
