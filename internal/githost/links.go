package githost

import (
	"context"
	"net/url"
	"regexp"
	"strings"
)

// Links: words in a commit message or a to-do that become links. Each
// rule is a prefix and an address: with TICKET- and
// https://tracker.example/<num>, TICKET-12 links to .../12. They live in
// the repository's config, like its push rules. (#12 always links to the
// repository's own pull request 12; that needs no rule.)

// LinkRule is one rule.
type LinkRule struct {
	Prefix string `json:"prefix"`
	// URL has <num> where the number goes.
	URL string `json:"url"`
}

const (
	linksKey = "cirrus.links"
	maxLinks = 10
	linkNum  = "<num>"
)

var linkPrefixRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,19}[-#]?$`)

// ParseLinks reads rules written as PREFIX=address, separated by spaces.
func ParseLinks(s string) []LinkRule {
	out := []LinkRule{}
	for _, f := range strings.Fields(s) {
		prefix, addr, _ := strings.Cut(f, "=")
		out = append(out, LinkRule{Prefix: prefix, URL: addr})
	}
	return out
}

// FormatLinks writes rules the way ParseLinks reads them.
func FormatLinks(rules []LinkRule) string {
	parts := make([]string, len(rules))
	for i, r := range rules {
		parts[i] = r.Prefix + "=" + r.URL
	}
	return strings.Join(parts, " ")
}

// ValidLinks checks rules before they are saved.
func ValidLinks(rules []LinkRule) error {
	if len(rules) > maxLinks {
		return Errf(CodeSetting, "At most %d link rules", maxLinks)
	}
	seen := map[string]bool{}
	for _, r := range rules {
		u, err := url.Parse(r.URL)
		switch {
		case !linkPrefixRe.MatchString(r.Prefix):
			return Errf(CodeSetting, "A prefix starts with a letter and is up to 20 letters and digits, such as TICKET-: %q isn't", r.Prefix)
		case seen[strings.ToLower(r.Prefix)]:
			return Errf(CodeSetting, "The prefix %s is there twice", r.Prefix)
		case err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || u.User != nil || len(r.URL) > 300 ||
			strings.Count(r.URL, linkNum) != 1 || strings.ContainsFunc(r.URL, func(c rune) bool { return c <= ' ' || c > '~' || c == '"' || c == '\'' }):
			return Errf(CodeSetting, "The address for %s starts with https:// and has %s once, where the number goes", r.Prefix, linkNum)
		}
		seen[strings.ToLower(r.Prefix)] = true
	}
	return nil
}

func (h *Host) links(ctx context.Context, p string) []LinkRule {
	out, _ := h.run(ctx, p, 8192, "config", "--default", "", "--get", linksKey)
	rules := ParseLinks(string(out))
	if ValidLinks(rules) != nil {
		return []LinkRule{}
	}
	return rules
}

// SetLinks changes a repository's link rules and returns the old ones.
func (h *Host) SetLinks(ctx context.Context, name string, rules []LinkRule) ([]LinkRule, error) {
	if err := ValidLinks(rules); err != nil {
		return nil, err
	}
	if err := h.need(name); err != nil {
		return nil, err
	}
	unlock, err := h.lock(name)
	if err != nil {
		return nil, err
	}
	defer unlock()
	p := h.path(name)
	old := h.links(ctx, p)
	_, err = h.run(ctx, p, 4096, "config", linksKey, FormatLinks(rules))
	return old, err
}
