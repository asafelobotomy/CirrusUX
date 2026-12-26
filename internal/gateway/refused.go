package gateway

import (
	"cmp"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/people"
)

// Refused sign-ins in Activity. Each kind is written down at once, and its
// repeats are counted and added when the hour is over, so somebody guessing
// can't push everything else out of the list.

const (
	refusedFor   = time.Hour
	refusedKinds = 10 // in an hour; the rest are only counted
)

type refusedCounts struct {
	mu    sync.Mutex
	since time.Time
	times map[string]int // by what the entry says
	order []string
	other int
}

// refused writes down that somebody wasn't let in. What a stranger typed
// stays out of it: people type passwords in the wrong field.
func (s *Server) refused(what string) {
	s.countRefused(time.Now())
	f := &s.refusals
	f.mu.Lock()
	if f.times == nil {
		f.since, f.times = time.Now(), map[string]int{}
	}
	n := f.times[what]
	isNew := n == 0 && len(f.order) < refusedKinds
	switch {
	case isNew:
		f.order = append(f.order, what)
		f.times[what] = 1
	case n > 0:
		f.times[what]++
	default:
		f.other++
	}
	f.mu.Unlock()
	if isNew {
		s.record(AuditEntry{Who: "CirrusUX", Area: areaPeople, What: what})
	}
}

// countRefused adds the repeats once the hour is over.
func (s *Server) countRefused(now time.Time) {
	f := &s.refusals
	f.mu.Lock()
	if f.times == nil || now.Sub(f.since) < refusedFor {
		f.mu.Unlock()
		return
	}
	times, order, other := f.times, f.order, f.other
	f.times, f.order, f.other = nil, nil, 0
	f.mu.Unlock()
	for _, what := range order {
		if n := times[what] - 1; n > 0 {
			s.record(AuditEntry{Who: "CirrusUX", Area: areaPeople, What: what + ", " + count(n, "more time", "more times") + " within an hour"})
		}
	}
	if other > 0 {
		s.record(AuditEntry{Who: "CirrusUX", Area: areaPeople, What: fmt.Sprintf("Refused %s, by other names or from other addresses, within an hour", count(other, "more sign-in", "more sign-ins"))})
	}
}

// sender is where a request came from, for a refusal: the address the
// front end names, when there is one.
func sender(r *http.Request) string {
	if ip := forwardedFor(r); ip != "" {
		return " from " + ip
	}
	if ip := remoteAddr(r); ip.IsValid() && !ip.IsLoopback() {
		return " from " + ip.String()
	}
	return ""
}

// forwardedFor is the last address in X-Forwarded-For, the only one the
// front end itself put there. Empty without one.
func forwardedFor(r *http.Request) string {
	list := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	ip, err := netip.ParseAddr(strings.TrimSpace(list[len(list)-1]))
	if err != nil {
		return ""
	}
	return ip.Unmap().String()
}

// refusedLocal is a refused sign-in on the local address: of who, empty for
// a name the panel doesn't know, or with the shared password.
func (s *Server) refusedLocal(r *http.Request, shared bool, who, why string) {
	how := "for " + cmp.Or(who, "an unknown name")
	if shared {
		how = "with the home network password"
	}
	s.refused("Refused a sign-in " + how + " on the local address from " + remoteAddr(r).String() + ": " + why)
}

// arrivals are who opened the panel lately, and from where. Through
// Tailscale or a proxy nobody signs in to the panel itself, so the first
// visit from an address in a day is what Activity shows.
type arrivals struct {
	mu   sync.Mutex
	last map[string]time.Time
}

const (
	arrivalAgain = 24 * time.Hour
	arrivalsKept = 200
)

// NoteArrivals turns that on.
func (s *Server) NoteArrivals() { s.arrivals = &arrivals{last: map[string]time.Time{}} }

func (s *Server) noteArrival(r *http.Request, a people.Access) {
	v := s.arrivals
	if v == nil || viaLocal(r) || s.cfg.Dev {
		return
	}
	from := ""
	if ip := forwardedFor(r); ip != "" {
		from = " from " + ip
	}
	now, key := time.Now(), a.ID+from
	v.mu.Lock()
	last, known := v.last[key]
	isNew := !known || now.Sub(last) >= arrivalAgain
	if isNew {
		if len(v.last) >= arrivalsKept {
			clear(v.last)
		}
		v.last[key] = now
	}
	v.mu.Unlock()
	if !isNew {
		return
	}
	how := "through Tailscale"
	if s.cfg.Auth == "header" {
		how = "through the reverse proxy"
	}
	s.record(AuditEntry{Who: a.ID, Area: areaPeople, What: "Opened the panel " + how + from})
}
