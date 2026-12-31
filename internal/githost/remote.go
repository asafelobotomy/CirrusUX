package githost

import (
	"context"
	"encoding/base64"
	"net/url"
	"strings"
)

// The other place a repository is copied to and brought in from: GitHub,
// or any Git server reached over HTTPS. A token is only ever sent to the
// host of the address it was set for.

const gitHubPrefix = "https://github.com/"

// IsGitHub reports an address on github.com.
func IsGitHub(addr string) bool { return strings.HasPrefix(addr, gitHubPrefix) }

// Place names where an address is, for messages: GitHub, or the host.
func Place(addr string) string {
	if IsGitHub(addr) {
		return "GitHub"
	}
	if u, err := url.Parse(addr); err == nil && u.Host != "" {
		return u.Host
	}
	return "the other server"
}

// SameHost reports whether two addresses are on one host, so a token set
// for one may go to the other.
func SameHost(a, b string) bool {
	ua, ea := url.Parse(a)
	ub, eb := url.Parse(b)
	return ea == nil && eb == nil && ua.Host != "" && strings.EqualFold(ua.Host, ub.Host)
}

// CheckRemoteURL reports whether addr can be copied to: a repository on
// github.com, or an https address on another host with nothing in it but
// the host and a path.
func CheckRemoteURL(addr string) error {
	if IsGitHub(addr) {
		return CheckGitHubURL(addr)
	}
	bad := Errf(CodeCopyAddress, "Write the address as https://host/owner/repository, with no name or password in it")
	if len(addr) > 300 || strings.ContainsFunc(addr, func(c rune) bool { return c <= ' ' || c > '~' || c == '\\' || c == '\'' || c == '"' }) {
		return bad
	}
	u, err := url.Parse(addr)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		strings.HasSuffix(addr, "?") || strings.HasSuffix(addr, "#") || len(u.Path) < 2 || strings.EqualFold(u.Hostname(), "github.com") {
		return bad
	}
	for _, seg := range strings.Split(strings.Trim(u.Path, "/"), "/") {
		if seg == "" || seg == "." || seg == ".." || strings.HasPrefix(seg, "-") {
			return bad
		}
	}
	return nil
}

// remote prepares git to talk to addr: the address to give it (a test's
// stand-in when one is set), and the configuration and environment that
// sign in with user and token on that host alone. A redirect isn't
// followed anywhere but on GitHub, where a renamed repository answers
// with one: the token would go along.
func (h *Host) remote(ctx context.Context, addr, user, token string) (to string, conf, env []string, err error) {
	if err := CheckRemoteURL(addr); err != nil {
		return "", nil, nil, err
	}
	conf = []string{"credential.helper", ""}
	if !IsGitHub(addr) {
		conf = append(conf, "http.followRedirects", "false")
	}
	u, _ := url.Parse(addr)
	if token != "" {
		if user == "" {
			user = "x-access-token"
		}
		auth := base64.StdEncoding.EncodeToString([]byte(user + ":" + token))
		conf = append(conf, "http.https://"+u.Host+"/.extraHeader", "Authorization: Basic "+auth)
	}
	if IsGitHub(addr) && h.GitHubBase != "" {
		return h.GitHubBase + strings.TrimPrefix(addr, gitHubPrefix), conf, nil, nil
	}
	for prefix, dir := range h.Stand {
		if rest, ok := strings.CutPrefix(addr, prefix); ok {
			return dir + rest, conf, nil, nil
		}
	}
	if !IsGitHub(addr) {
		pin, err := h.vetted(ctx, u)
		if err != nil {
			return "", nil, nil, err
		}
		conf = append(conf, pin...)
	}
	return addr, conf, []string{"GIT_ALLOW_PROTOCOL=https"}, nil
}
