package githost

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var credRe = regexp.MustCompile(`(https?://)[^/@\s]+@`)

// redactURL removes user:password@ from URLs in a message.
func redactURL(s string) string { return credRe.ReplaceAllString(s, "$1") }

// Import clones a repository from an https:// address. It is the only
// thing here that fetches from outside, and only when a person asks.
// A password in the address goes to git in its environment, not in its
// arguments, where `ps` would show it. Addresses that point at this
// machine or its network are refused unless AllowPrivateImport is set.
func (h *Host) Import(ctx context.Context, name, rawURL string) error {
	if err := ValidName(name); err != nil {
		return err
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Opaque != "" || u.Path == "" || u.Path == "/" {
		return Errf(CodeImportAddress, "Only https:// addresses can be imported")
	}
	if _, err := h.vetted(ctx, u); err != nil {
		return err
	}
	unlock, err := h.lock(name)
	if err != nil {
		return err
	}
	defer unlock()
	if h.Exists(name) {
		return Errf(CodeRepoExists, "A repository called %s already exists", name)
	}
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	tmp := filepath.Join(h.Dir, ".tmp-"+name+"-"+hex.EncodeToString(b))
	defer os.RemoveAll(tmp)
	extra := []string{"GIT_ALLOW_PROTOCOL=https"}
	// What comes in is checked like a push: damaged objects, and the file
	// names and .gitmodules tricks that attack whoever clones, are refused.
	params := append([]string{}, checkIncoming...)
	switch {
	case u.User != nil:
		pw, _ := u.User.Password()
		auth := "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(u.User.Username()+":"+pw))
		// Not followed to another address: the header would go along.
		params = append(params, "http.extraHeader", auth, "http.followRedirects", "false")
		u.User = nil
	case !h.AllowPrivateImport:
		// git would follow a redirect into this network without asking, so
		// the redirects are followed here, each checked, and git gets the
		// final address and follows nothing (import_redirect.go).
		if u, err = h.followImport(ctx, u); err != nil {
			return err
		}
		params = append(params, "http.followRedirects", "false")
	}
	// After any redirect: git connects to the addresses checked here.
	pin, err := h.vetted(ctx, u)
	if err != nil {
		return err
	}
	extra = append(extra, "GIT_CONFIG_PARAMETERS="+configParams(append(params, pin...)...))
	if err := os.Mkdir(tmp, 0o700); err != nil {
		return err
	}
	err = h.execBox(ctx, box{write: []string{tmp}}.reaching(u.String()), tmp, nil, nil, extra, "clone", "--bare", "-q", "--", u.String(), tmp)
	if err != nil {
		var e *Error
		if errors.As(err, &e) && e.Code == CodeGit {
			return importFailed(redactURL(e.stderr))
		}
		return err
	}
	if _, err := h.run(ctx, tmp, 4096, "remote", "remove", "origin"); err != nil {
		return err
	}
	if err := h.configure(ctx, tmp, ""); err != nil {
		return err
	}
	return os.Rename(tmp, h.path(name))
}

// checkIncoming is the config a fetch from outside is checked with, as a
// push is (gateway/git_push.go).
var checkIncoming = []string{"fetch.fsckObjects", "true",
	"fetch.fsck.zeroPaddedFilemode", "warn", "fetch.fsck.badTimezone", "warn",
	"fetch.fsck.missingSpaceBeforeDate", "warn", "fetch.fsck.missingSpaceBeforeEmail", "warn"}

// configParams is GIT_CONFIG_PARAMETERS for key, value pairs: each entry
// single-quoted as git writes it.
func configParams(kv ...string) string {
	var parts []string
	for i := 0; i+1 < len(kv); i += 2 {
		parts = append(parts, "'"+strings.ReplaceAll(kv[i]+"="+kv[i+1], "'", `'\''`)+"'")
	}
	return strings.Join(parts, " ")
}

// checkImportHost refuses a host that is, or resolves to, an address
// inside this machine or its network. A name that changes its answer
// between this check and git's own lookup can still get through.
func (h *Host) checkImportHost(ctx context.Context, host string) error {
	if h.AllowPrivateImport {
		return nil
	}
	var ips []netip.Addr
	if ip, err := netip.ParseAddr(host); err == nil {
		ips = []netip.Addr{ip}
	} else if found, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host); err == nil {
		ips = found
	}
	for _, ip := range ips {
		if h.inside(ip) {
			return errInside
		}
	}
	return nil
}

// vetted looks an address's host up once and refuses one that points
// inside this network. It returns the git setting that makes git connect to
// the addresses it saw and to no others: a name that answers differently a
// moment later (to pass the check, then lead git inside) gets nowhere. An
// older git (before 2.37) doesn't know the setting and looks the name up
// again.
func (h *Host) vetted(ctx context.Context, u *url.URL) (conf []string, err error) {
	if h.AllowPrivateImport {
		return nil, nil
	}
	host := u.Hostname()
	if ip, err := netip.ParseAddr(host); err == nil {
		if h.inside(ip) {
			return nil, errInside
		}
		return nil, nil
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, Errf(CodeImportReach, "%s couldn't be found. Check the address", host)
	}
	list := make([]string, len(ips))
	for i, ip := range ips {
		if h.inside(ip) {
			return nil, errInside
		}
		list[i] = ip.Unmap().String()
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	return []string{"http.curloptResolve", host + ":" + port + ":" + strings.Join(list, ",")}, nil
}

var errInside = Errf(CodeImportInside, "That address points inside your own network. Set CIRRUS_GIT_IMPORT_PRIVATE=1 to allow it")

// inside reports an address on this machine or its network.
func (h *Host) inside(ip netip.Addr) bool {
	if h.insideFn != nil {
		return h.insideFn(ip)
	}
	return InsideNetwork(ip)
}

// InsideNetwork reports an address on this machine or its network:
// loopback, private, link-local, multicast or Tailscale's range.
func InsideNetwork(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() || cgnat.Contains(ip)
}

// cgnat is 100.64.0.0/10, which Tailscale uses.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// importFailed says why git couldn't clone, from its own words (always in
// English: LC_ALL=C), which the message ends with.
func importFailed(stderr string) *Error {
	low := strings.ToLower(stderr)
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(low, w) })
	}
	code := CodeImport
	switch {
	case has("authentication failed", "could not read username", "could not read password", "returned error: 401", "returned error: 403"):
		code = CodeImportSignIn
	case has("fsck error", "fsckobjects", "did not receive expected object", "bad object"):
		return Errf(CodeImportDamaged, "The import was refused: what that address sent didn't pass git's checks")
	case has("certificate", "ssl peer"):
		code = CodeImportCert
	case has("could not resolve", "failed to connect", "couldn't connect", "timed out", "connection refused", "no route to host", "network is unreachable"):
		code = CodeImportReach
	case has("not found", "not valid: is this a git repository"):
		code = CodeImportNoRepo
	}
	if code == CodeImportSignIn && has("could not read username", "could not read password") {
		// No sign-in was given, and git only says it couldn't ask for one.
		return Errf(code, "The import failed: there's no repository at that address, or it is private. For a private one, put a token in the address: https://user:token@…")
	}
	return Errf(code, "The import failed: %s", lastLine(stderr))
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if l := strings.TrimSpace(lines[len(lines)-1]); l != "" {
		return l
	}
	return "git gave no reason"
}
