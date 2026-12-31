package gateway

import (
	"context"
	"log/slog"
	"mime"
	"net/http"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"

	"cirrusux/internal/people"
)

type ctxKey struct{}

// accessOf is who made a request and what they may do. Without a sign-in
// it is the zero Access, which may do nothing.
func accessOf(r *http.Request) people.Access {
	a, _ := r.Context().Value(ctxKey{}).(people.Access)
	return a
}

func userOf(r *http.Request) string { return accessOf(r).ID }

// devUser is who everyone is in development mode.
const devUser = "dev"

// openPeople loads the accounts (internal/people). The logins the
// gateway's settings name are owners from the start; while the panel is for
// one person, only the first is.
func (s *Server) openPeople() {
	cfg := s.cfg
	s.people = people.Load(filepath.Join(cfg.DataDir, "people.json"), s.box, cfg.AllowedUsers, !cfg.ManyPeople)
	if n := len(cfg.AllowedUsers); s.people.One && n > 1 {
		slog.Warn("the panel is for one person: of the logins in CIRRUS_ALLOWED_USERS only the owner's opens it. If that isn't yours, put yours first and restart", "owner", s.people.OwnerID(), "logins", n)
	}
	if err := s.people.Broken(); err != nil {
		slog.Error("only the login in CIRRUS_ALLOWED_USERS and the local address's own password can sign in", "err", err)
	}
	s.people.WayIn = func(p people.Person, r people.Rules) bool {
		return p.Tailscale != "" && r.Tailscale || p.Password != "" && !p.Locked && r.Password && cfg.Local.On()
	}
	if cfg.Local.On() {
		s.local = newLocalAuth(cfg.Local, cfg.DataDir, s.people)
		s.people.SharedOn = s.local.sharedOn
	}
}

// accessNow is what the holder of a sign-in name may do at this moment.
func (s *Server) accessNow(id string) (people.Access, bool) {
	switch {
	case s.cfg.Dev && id == devUser:
		return people.Everything(devUser, devUser), true
	case s.local != nil && id == s.cfg.Local.User && s.local.sharedOn(s.people.SharedOff()):
		return people.Everything(id, "Home network password"), true
	}
	return s.people.Access(id)
}

// auth finds out who is asking. On the local address (local.go) that is
// the panel's own password sign-in, kept in a cookie. Everywhere else it is
// a header that a trusted front end sets: `tailscale serve`
// (Tailscale-User-Login) or a reverse proxy that has already signed the
// user in (CIRRUS_AUTH_HEADER). The header is only believed on connections
// from CIRRUS_TRUSTED_PROXIES, and the gateway should listen on 127.0.0.1
// so nothing else can reach it. What the person may do is looked up afresh
// each time, so a change takes hold at once. State-changing API calls also
// need a custom header and a same-origin Origin, which cross-site pages
// can't fake. Reading the API from another site's page is refused too: a
// link there could start a download, say.
func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, login, ok := s.whoAsks(r)
		if !ok && viaLocal(r) {
			refuseLocal(w, r, next)
			return
		}
		if !ok {
			s.turnAway(w, r, login)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && crossSite(r) {
			http.Error(w, "cross-site request refused", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.Header.Get("X-Cirrus-Request") != "1" || !sameOrigin(r) {
				http.Error(w, "cross-site request refused", http.StatusForbidden)
				return
			}
		}
		s.people.Seen(a.ID)
		s.noteArrival(r, a)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, a)))
	})
}

// whoAsks is the signed-in person a request is from, by the cookie of the
// local address or the front end's header. login is what that header says,
// even of someone the panel doesn't know.
func (s *Server) whoAsks(r *http.Request) (a people.Access, login string, ok bool) {
	if viaLocal(r) {
		a, ok = s.signedIn(r)
		return a, "", ok
	}
	header := "Tailscale-User-Login"
	if s.cfg.Auth == "header" {
		header = s.cfg.AuthHeader
	}
	if s.fromTrustedProxy(r) {
		login = strings.ToLower(strings.TrimSpace(r.Header.Get(header)))
	}
	a, ok = s.people.ByLogin(login)
	if !ok && s.cfg.Dev {
		a, ok = people.Everything(devUser, devUser), true
	}
	return a, login, ok
}

// turnAway answers someone the front end knows and the panel doesn't. When
// the owners want to hear about it, opening the panel's page is asking.
func (s *Server) turnAway(w http.ResponseWriter, r *http.Request, login string) {
	page := r.Method == http.MethodGet && r.URL.Path == "/"
	if login != "" {
		s.refused("Refused " + reportLine(login, 100) + ": that login may not open the panel")
	}
	known := slices.ContainsFunc(s.people.People(), func(p people.Person) bool { return p.Tailscale == login })
	if login == "" || known || !page || s.people.One || !s.people.Rules().AskNew {
		http.Error(w, "not allowed", http.StatusForbidden)
		return
	}
	name, err := new(mime.WordDecoder).DecodeHeader(r.Header.Get("Tailscale-User-Name"))
	if err != nil {
		name = ""
	}
	added, err := s.people.Ask(login, name)
	if err != nil {
		slog.Warn("a request to be let in wasn't saved", "err", err)
		http.Error(w, "not allowed", http.StatusForbidden)
		return
	}
	if added {
		s.record(AuditEntry{Who: login, Area: areaPeople, What: "Asked to be let into the panel"})
	}
	s.signPage(w, http.StatusForbidden, signView{Page: "asked", Name: login})
}

// fromTrustedProxy reports a request from the front end: through the
// socket when there is one (socket.go), else from CIRRUS_TRUSTED_PROXIES.
// Nothing on the local address is, whatever its source.
func (s *Server) fromTrustedProxy(r *http.Request) bool {
	if viaLocal(r) {
		return false
	}
	if s.cfg.Socket != "" {
		return viaSocket(r)
	}
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := ap.Addr().Unmap()
	return slices.ContainsFunc(s.cfg.TrustedProxies, func(p netip.Prefix) bool { return p.Contains(ip) })
}

// crossSite reports a request the browser itself says another site's page
// made. No page can set or remove that header; other clients send none.
func crossSite(r *http.Request) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	return site == "cross-site" || site == "same-site"
}

func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	return strings.TrimPrefix(strings.TrimPrefix(o, "https://"), "http://") == r.Host
}
