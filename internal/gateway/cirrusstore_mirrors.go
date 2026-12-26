package gateway

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"cirrusux/internal/store"
)

// officialMirror is a second place the official catalogue's files are: the
// branch its site is published from. A copy is as good as the site itself,
// because every file is checked against the signing key and the newest
// serial seen, wherever it came from.
const officialMirror = "https://raw.githubusercontent.com/asafelobotomy/cirrusstore/gh-pages/"

// storeExpiryWarning is how long before a catalogue's signature ends the
// panel and the digest start to say so.
const storeExpiryWarning = 30 * 24 * time.Hour

// mirrorList reads CIRRUS_STORE_MIRRORS: https addresses, split on spaces
// or commas. Each gets a closing "/".
func mirrorList(v string) ([]string, error) {
	var out []string
	for _, m := range strings.FieldsFunc(v, func(c rune) bool { return c == ' ' || c == ',' }) {
		u, err := url.Parse(m)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("CIRRUS_STORE_MIRRORS: %q isn't an https address", m)
		}
		if !strings.HasSuffix(m, "/") {
			m += "/"
		}
		out = append(out, m)
	}
	return out, nil
}

// addresses are where a source's files are looked for, in order: its own
// address, then, for the official catalogue, the ones gateway.env adds and
// the built-in second address.
func (s *Server) addresses(src store.Source) []string {
	out := []string{src.URL}
	if !src.Official {
		return out
	}
	more := s.cfg.StoreMirrors
	if src.URL == store.OfficialURL {
		more = append(append([]string{}, more...), officialMirror)
	}
	for _, m := range more {
		if m != src.URL {
			out = append(out, m)
		}
	}
	return out
}

// fetchSource fetches a source from the first of its addresses that gives
// a catalogue that verifies. When none does, the first one's reason stands.
func (s *Server) fetchSource(ctx context.Context, src store.Source, prev sourceState) sourceState {
	var first sourceState
	for i, addr := range s.addresses(src) {
		at := src
		at.URL = addr
		res := s.fetchFrom(ctx, at, prev)
		if res.Status == "ok" {
			if i > 0 {
				res.Via = addr
			}
			return res
		}
		if i == 0 {
			first = res
		}
	}
	return first
}

// cacheExpires is when the first of the source's cached files stops being
// valid: its index or one of the apps the index lists. Zero: nothing valid
// is cached.
func (s *Server) cacheExpires(src store.Source, now time.Time) time.Time {
	dir := filepath.Join(s.storeDir(), src.Name)
	f, err := readSigned(filepath.Join(dir, "index.json"))
	if err != nil {
		return time.Time{}
	}
	ix, err := src.OpenIndex(f, now, 0)
	if err != nil {
		return time.Time{}
	}
	first := ix.Expires
	for _, e := range ix.Apps {
		af, err := readSigned(filepath.Join(dir, "apps", e.ID+".json"))
		if err != nil {
			continue
		}
		if a, err := src.OpenApp(e.ID, af, now, 0); (err == nil || isNeedsNewer(err)) && !a.Expires.IsZero() && a.Expires.Before(first) {
			first = a.Expires
		}
	}
	return first
}

// storeDigestLines are the digest's lines about catalogues: one for each
// whose signature ends soon or has ended.
func (s *Server) storeDigestLines(now time.Time) []string {
	var out []string
	for _, src := range s.storeView().Sources {
		name := src.Name
		if src.Official {
			name = "CirrusStore"
		}
		switch {
		case src.Status == "expired":
			out = append(out, fmt.Sprintf("Apps: %s's catalogue has expired. Check for new apps on the CirrusStore page.", name))
		case src.Expires != nil && src.Expires.Sub(now) < storeExpiryWarning:
			out = append(out, fmt.Sprintf("Apps: %s's catalogue is signed until %s. Check for new apps before then.", name, src.Expires.In(s.zone).Format("2 Jan 2006")))
		}
	}
	return out
}
