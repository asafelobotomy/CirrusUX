package gateway

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"cirrusux/internal/people"
)

// The local address (CIRRUS_LOCAL_LISTEN) opens the panel straight from
// the local network, with no Tailscale or reverse proxy in front: HTTPS
// (local_tls.go) and passwords of the panel's own (local_password.go). Nothing
// there believes an identity header; a person signs in at /signin and gets
// a session cookie (local_sessions.go). Only addresses in
// CIRRUS_LOCAL_ALLOW (private networks by default) reach it at all, and
// the agent's routes aren't on it. The panel's app itself (HTML, scripts)
// loads without a session, since it holds nothing about the server; every
// /api/ call needs one, and without it the app goes to /signin.

type localKey struct{}

// viaLocal reports a request that came in on the local address.
func viaLocal(r *http.Request) bool {
	v, _ := r.Context().Value(localKey{}).(bool)
	return v
}

const sessionCookie = "__Host-cirrusux"

// LocalHandler serves the panel on the local address.
func (s *Server) LocalHandler() http.Handler {
	if s.local == nil {
		s.local = newLocalAuth(s.cfg.Local, s.cfg.DataDir, s.people)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /signin", s.signinPage)
	mux.HandleFunc("POST /signin", s.signinPost)
	mux.HandleFunc("GET /signin/next", s.stepPage)
	mux.HandleFunc("POST /signin/next", s.stepPost)
	mux.HandleFunc("GET /join/{token}", s.joinPage)
	mux.HandleFunc("POST /join/{token}", s.joinPost)
	mux.HandleFunc("POST /signout", s.signout)
	mux.Handle("/agent/", http.NotFoundHandler())
	mux.Handle("/", s.Handler())
	h := securityHeaders(s.hostGate(mux))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.localAllowed(r) {
			http.Error(w, "CirrusUX's local address only answers its own network (CIRRUS_LOCAL_ALLOW)", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), localKey{}, true)))
	})
}

func remoteAddr(r *http.Request) netip.Addr {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	return ap.Addr().Unmap()
}

func (s *Server) localAllowed(r *http.Request) bool {
	ip := remoteAddr(r)
	return ip.IsValid() && slices.ContainsFunc(s.cfg.Local.Allow, func(p netip.Prefix) bool { return p.Contains(ip) })
}

// signedIn returns who the request's session cookie signs in, and what
// they may do now.
func (s *Server) signedIn(r *http.Request) (people.Access, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || s.wrongNetwork(r) {
		return people.Access{}, false
	}
	if s.sharesName(r) {
		s.local.signOut(c.Value) // an app may have it by now
		return people.Access{}, false
	}
	id := s.local.session(c.Value)
	if id == "" {
		return people.Access{}, false
	}
	return s.accessNow(id)
}

// tailnet is the addresses Tailscale gives out.
var tailnet = []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("fd7a:115c:a1e0::/48")}

// wrongNetwork reports a request from the tailnet when passwords are for
// the home network only.
func (s *Server) wrongNetwork(r *http.Request) bool {
	ip := remoteAddr(r)
	return s.people.Rules().Where == "home" && slices.ContainsFunc(tailnet, func(p netip.Prefix) bool { return p.Contains(ip) })
}

// refuseLocal answers a request with no session: the app loads, so it can
// send the person to /signin, and anything else is told to sign in.
func refuseLocal(w http.ResponseWriter, r *http.Request, next http.Handler) {
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && !strings.HasPrefix(r.URL.Path, "/api/") {
		next.ServeHTTP(w, r)
		return
	}
	w.Header().Set("X-Cirrus-Signin", "/signin")
	http.Error(w, "sign in first, at /signin", http.StatusUnauthorized)
}

// formSameOrigin is sameOrigin for a plain form post. Under the panel's
// Referrer-Policy (no-referrer) a browser sends a form's Origin as "null",
// so there the browser's own Sec-Fetch-Site, which no page can set, says
// where it came from.
func formSameOrigin(r *http.Request) bool {
	if crossSite(r) {
		return false
	}
	if r.Header.Get("Origin") == "null" {
		return r.Header.Get("Sec-Fetch-Site") == "same-origin"
	}
	return sameOrigin(r)
}

func (s *Server) signout(w http.ResponseWriter, r *http.Request) {
	if !formSameOrigin(r) {
		http.Error(w, "cross-site request refused", http.StatusForbidden)
		return
	}
	if c, err := r.Cookie(sessionCookie); err == nil {
		if a, ok := s.signedIn(r); ok {
			s.record(AuditEntry{Who: a.ID, Area: areaPeople, What: "Signed out on the local address from " + remoteAddr(r).String()})
		}
		s.local.signOut(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	// The service worker's saved answers describe the server: drop them.
	w.Header().Set("Clear-Site-Data", `"cache", "storage"`)
	if r.Header.Get("X-Cirrus-Request") == "1" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, "/signin", http.StatusSeeOther)
}

func waitWords(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d seconds", int(d.Seconds())+1)
	}
	m := int(d.Minutes() + 0.999)
	if m == 1 {
		return "a minute"
	}
	return fmt.Sprintf("%d minutes", m)
}
