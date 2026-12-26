package gateway

import (
	"context"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

type ctxKey struct{}

func userOf(r *http.Request) string {
	u, _ := r.Context().Value(ctxKey{}).(string)
	return u
}

// auth reads the signed-in user. On the local address (local.go) that is
// the panel's own password sign-in, kept in a cookie. Everywhere else it is
// a header that a trusted front end sets: `tailscale serve`
// (Tailscale-User-Login) or a reverse proxy that has already signed the
// user in (CIRRUS_AUTH_HEADER). The header is only believed on connections
// from CIRRUS_TRUSTED_PROXIES, and the gateway should listen on 127.0.0.1
// so nothing else can reach it. State-changing API calls also need a
// custom header and a same-origin Origin, which cross-site pages can't
// fake.
func (s *Server) auth(next http.Handler) http.Handler {
	header := "Tailscale-User-Login"
	if s.cfg.Auth == "header" {
		header = s.cfg.AuthHeader
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := ""
		switch {
		case viaLocal(r):
			if user = s.local.signedIn(r); user == "" {
				s.local.refuse(w, r, next)
				return
			}
		default:
			if s.fromTrustedProxy(r) {
				user = strings.ToLower(strings.TrimSpace(r.Header.Get(header)))
			}
			if s.cfg.Dev && user == "" {
				user = "dev"
			}
			if !s.cfg.Dev && !slices.Contains(s.cfg.AllowedUsers, user) {
				http.Error(w, "not allowed", http.StatusForbidden)
				return
			}
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.Header.Get("X-Cirrus-Request") != "1" || !sameOrigin(r) {
				http.Error(w, "cross-site request refused", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, user)))
	})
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

func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	return strings.TrimPrefix(strings.TrimPrefix(o, "https://"), "http://") == r.Host
}
