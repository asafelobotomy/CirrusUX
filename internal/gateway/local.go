package gateway

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"
)

// The local address (CIRRUS_LOCAL_LISTEN) opens the panel straight from
// the local network, with no Tailscale or reverse proxy in front: HTTPS
// (local_tls.go) and a password of its own (local_password.go). Nothing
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
		s.local = newLocalAuth(s.cfg.Local, s.cfg.DataDir)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /signin", s.signinPage)
	mux.HandleFunc("POST /signin", s.signinPost)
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

// signedIn returns who the request's session cookie signs in, or "".
func (a *localAuth) signedIn(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return a.session(c.Value)
}

// refuse answers a request with no session: the app loads, so it can send
// the person to /signin, and anything else is told to sign in.
func (a *localAuth) refuse(w http.ResponseWriter, r *http.Request, next http.Handler) {
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && !strings.HasPrefix(r.URL.Path, "/api/") {
		next.ServeHTTP(w, r)
		return
	}
	w.Header().Set("X-Cirrus-Signin", "/signin")
	http.Error(w, "sign in first, at /signin", http.StatusUnauthorized)
}

func (s *Server) signinPage(w http.ResponseWriter, r *http.Request) {
	if s.local.signedIn(r) != "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.renderSignin(w, http.StatusOK, "")
}

// formSameOrigin is sameOrigin for a plain form post. Under the panel's
// Referrer-Policy (no-referrer) a browser sends a form's Origin as "null",
// so there the browser's own Sec-Fetch-Site, which no page can set, says
// where it came from.
func formSameOrigin(r *http.Request) bool {
	if r.Header.Get("Origin") == "null" {
		return r.Header.Get("Sec-Fetch-Site") == "same-origin"
	}
	return sameOrigin(r)
}

func (s *Server) signinPost(w http.ResponseWriter, r *http.Request) {
	if !formSameOrigin(r) {
		http.Error(w, "cross-site request refused", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		s.renderSignin(w, http.StatusBadRequest, "That didn't come through. Try again.")
		return
	}
	from := remoteAddr(r)
	cookie, wait, err := s.local.signIn(from, r.PostForm.Get("password"))
	switch {
	case errors.Is(err, errNoPassword):
		s.renderSignin(w, http.StatusServiceUnavailable, "")
		return
	case err != nil:
		slog.Error("local sign-in", "err", err)
		s.renderSignin(w, http.StatusInternalServerError, "Something went wrong on the gateway. Its log says what.")
		return
	case wait > 0:
		w.Header().Set("Retry-After", fmt.Sprint(int(wait.Seconds())+1))
		s.renderSignin(w, http.StatusTooManyRequests, "Too many wrong passwords from this device. Try again in "+waitWords(wait)+".")
		return
	case cookie == "":
		slog.Warn("wrong password on the local address", "from", from.String())
		s.renderSignin(w, http.StatusUnauthorized, "That password isn't right.")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: cookie, Path: "/", MaxAge: int(sessionMax.Seconds()),
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
	s.record(AuditEntry{Who: s.cfg.Local.User, What: "Signed in on the local address from " + from.String()})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) signout(w http.ResponseWriter, r *http.Request) {
	if !formSameOrigin(r) {
		http.Error(w, "cross-site request refused", http.StatusForbidden)
		return
	}
	if c, err := r.Cookie(sessionCookie); err == nil {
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

func (s *Server) renderSignin(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	// So the form's post carries its real Origin.
	w.Header().Set("Referrer-Policy", "same-origin")
	w.WriteHeader(code)
	_ = signinTmpl.Execute(w, map[string]any{
		"Server": s.cfg.ServerName, "User": s.cfg.Local.User, "Msg": msg, "NoPassword": !s.local.HasPassword(),
	})
}

// The sign-in page needs no script: a plain form, which the panel's
// Content-Security-Policy allows (form-action 'self', inline styles).
var signinTmpl = template.Must(template.New("signin").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>Sign in · {{.Server}} · CirrusUX</title>
<link rel="icon" href="/favicon.svg">
<style>
body{margin:0;min-height:100vh;display:grid;place-items:center;font:16px/1.5 system-ui,sans-serif;background:Canvas;color:CanvasText}
main{width:min(22rem,calc(100vw - 2rem));padding:2rem;border:1px solid color-mix(in srgb,CanvasText 15%,transparent);border-radius:1rem}
h1{font-size:1.25rem;margin:0 0 .25rem}p{margin:.5rem 0}.muted{opacity:.7;font-size:.9rem}
label{display:block;margin:1rem 0 .25rem;font-weight:600}
input[type=password]{box-sizing:border-box;width:100%;padding:.6rem .7rem;font:inherit;border-radius:.5rem;border:1px solid color-mix(in srgb,CanvasText 30%,transparent);background:Field;color:FieldText}
button{margin-top:1rem;width:100%;padding:.65rem;font:inherit;font-weight:600;border:0;border-radius:.5rem;background:#2f6fde;color:#fff;cursor:pointer}
.msg{padding:.5rem .7rem;border-radius:.5rem;background:color-mix(in srgb,#d33 15%,transparent)}
code{font-size:.9em;padding:.1rem .3rem;border-radius:.3rem;background:color-mix(in srgb,CanvasText 10%,transparent)}
</style></head>
<body><main>
<h1>CirrusUX</h1>
<p class="muted">{{.Server}}, on your local network</p>
{{if .NoPassword}}
<p>No password has been set for this address yet. On the server, run:</p>
<p><code>sudo cirrusux-setup panel-passwd</code></p>
<p class="muted">Then reload this page.</p>
{{else}}
{{if .Msg}}<p class="msg" role="alert">{{.Msg}}</p>{{end}}
<form method="post" action="/signin">
<input type="text" name="username" value="{{.User}}" autocomplete="username" hidden>
<label for="password">Password</label>
<input type="password" id="password" name="password" autocomplete="current-password" required autofocus>
<button type="submit">Sign in</button>
</form>
{{end}}
</main></body></html>
`))
