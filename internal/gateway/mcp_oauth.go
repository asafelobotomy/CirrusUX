package gateway

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Signing an app in (OAuth 2.1, as the Model Context Protocol asks for):
// the app finds out where from /.well-known/, registers a name and the
// address to come back to, and opens /oauth/authorize in the person's
// browser. The owner, signed in to the panel as always, approves it there
// (mcp_approve.go), and the app swaps the code it gets for tokens.
//
// Registering needs no sign-in, so it stores nothing: the client id is what
// was registered, signed by the gateway.

const (
	mcpPath       = "/mcp"
	mcpScopeLook  = "server:read"
	mcpScopeFull  = "server:full"
	mcpPendingFor = 10 * time.Minute // to sign in and decide
	mcpCodeFor    = time.Minute      // to swap a code for tokens
	maxMCPPending = 100
)

// mcpBase is the address the panel was asked for on.
func (s *Server) mcpBase(r *http.Request) string {
	if s.cfg.Dev && !viaLocal(r) {
		return "http://" + r.Host
	}
	return "https://" + r.Host
}

// mcpRoutes are the addresses apps themselves use. None believes a sign-in
// header: an app shows its own token.
func (s *Server) mcpRoutes(mux *http.ServeMux, api routes) {
	open := func(h http.HandlerFunc) http.Handler {
		return s.hostGate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !s.mcp.read().On {
				http.Error(w, "Connecting apps is switched off. The owner can switch it on in the panel, under Settings, Connected apps.", http.StatusNotFound)
				return
			}
			h(w, r)
		}))
	}
	mux.Handle(mcpPath, open(s.serveMCP))
	mux.Handle("/.well-known/", s.hostGate(http.NotFoundHandler())) // never the panel's own page
	mux.Handle("GET /.well-known/oauth-protected-resource", open(s.mcpResource))
	mux.Handle("GET /.well-known/oauth-protected-resource"+mcpPath, open(s.mcpResource))
	mux.Handle("GET /.well-known/oauth-authorization-server", open(s.mcpAuthServer))
	mux.Handle("POST /oauth/register", open(s.mcpRegister))
	mux.Handle("POST /oauth/token", open(s.mcpToken))
	mux.Handle("GET /oauth/authorize", open(s.mcpAuthorize))
	// The command line tool is let in here too, switched on or not.
	mux.Handle("GET /oauth/approve", s.hostGate(http.HandlerFunc(s.mcpApprovePage)))
	mux.Handle("POST /oauth/approve", s.hostGate(http.HandlerFunc(s.mcpApprove)))
	s.mcpPanelRoutes(api)
}

func (s *Server) mcpResource(w http.ResponseWriter, r *http.Request) {
	base := s.mcpBase(r)
	writeJSON(w, map[string]any{
		"resource": base + mcpPath, "resource_name": s.serverName() + " (CirrusUX)", "authorization_servers": []string{base},
		"scopes_supported": []string{mcpScopeLook, mcpScopeFull}, "bearer_methods_supported": []string{"header"},
	})
}

func (s *Server) mcpAuthServer(w http.ResponseWriter, r *http.Request) {
	base := s.mcpBase(r)
	writeJSON(w, map[string]any{
		"issuer": base, "authorization_endpoint": base + "/oauth/authorize", "token_endpoint": base + "/oauth/token", "registration_endpoint": base + "/oauth/register",
		"scopes_supported": []string{mcpScopeLook, mcpScopeFull}, "response_types_supported": []string{"code"}, "response_modes_supported": []string{"query"},
		"grant_types_supported": []string{"authorization_code", "refresh_token"}, "token_endpoint_auth_methods_supported": []string{"none"},
		"code_challenge_methods_supported": []string{"S256"}, "authorization_response_iss_parameter_supported": true,
	})
}

func oauthError(w http.ResponseWriter, code int, kind, msg string) {
	writeJSONStatus(w, code, map[string]string{"error": kind, "error_description": msg})
}

// ---- registering ----

type mcpClient struct {
	Name      string   `json:"n"`
	Redirects []string `json:"r"`
	Nonce     string   `json:"x"` // two installs of one app are two clients
}

const maxClientID = 2000

func (s *Server) signClient(payload string) string {
	m := hmac.New(sha256.New, []byte(s.mcp.read().Secret))
	m.Write([]byte("client\n" + payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (s *Server) mcpClientOf(id string) (mcpClient, bool) {
	var c mcpClient
	payload, sig, ok := strings.Cut(id, ".")
	if !ok || s.mcp.read().Secret == "" || len(id) > maxClientID || !hmac.Equal([]byte(sig), []byte(s.signClient(payload))) {
		return c, false
	}
	b, err := base64.RawURLEncoding.DecodeString(payload)
	return c, err == nil && json.Unmarshal(b, &c) == nil
}

func (s *Server) mcpRegister(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Name      string   `json:"client_name"`
		Redirects []string `json:"redirect_uris"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&q); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "that isn't JSON")
		return
	}
	if len(q.Redirects) == 0 || len(q.Redirects) > 5 {
		oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", "one to five redirect_uris, please")
		return
	}
	for _, u := range q.Redirects {
		if err := checkRedirect(u); err != nil {
			oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", err.Error())
			return
		}
	}
	c := mcpClient{Name: cleanAppName(q.Name), Redirects: q.Redirects, Nonce: newMCPID()}
	b, _ := json.Marshal(c)
	payload := base64.RawURLEncoding.EncodeToString(b)
	id := payload + "." + s.signClient(payload)
	if len(id) > maxClientID {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "the redirect_uris are too long")
		return
	}
	writeJSONStatus(w, http.StatusCreated, map[string]any{
		"client_id": id, "client_id_issued_at": time.Now().Unix(), "client_name": c.Name, "redirect_uris": c.Redirects,
		"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"}, "token_endpoint_auth_method": "none",
	})
}

var (
	schemeRe = regexp.MustCompile(`^[a-z][a-z0-9+.-]*$`)
	// notApps are schemes a browser handles itself.
	notApps = []string{"javascript", "data", "vbscript", "file", "blob", "about", "view-source", "filesystem", "ftp", "ws", "wss"}
)

// checkRedirect accepts where an app may be sent back to: a website over
// https, a program on the person's own computer, or an app's own scheme
// (cursor://...).
func checkRedirect(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 400 || u.Fragment != "" || strings.Contains(raw, "#") || u.User != nil || strings.ContainsFunc(raw, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
		return errors.New("that redirect address doesn't parse, or has a part it can't have")
	}
	switch {
	case u.Scheme == "https" && u.Hostname() != "":
		return nil
	case u.Scheme == "http":
		if loopback(u.Hostname()) {
			return nil
		}
		return errors.New("an http redirect has to be to this computer (127.0.0.1 or localhost)")
	case schemeRe.MatchString(u.Scheme) && u.Scheme != "https" && !slices.Contains(notApps, u.Scheme):
		return nil
	}
	return errors.New("a redirect goes to https, to this computer, or to an app's own scheme")
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

// redirectOK compares a redirect with the registered ones, exactly but for
// the port on the person's own computer, which a program picks as it starts.
func redirectOK(want string, registered []string) bool {
	if checkRedirect(want) != nil {
		return false
	}
	return slices.ContainsFunc(registered, func(have string) bool {
		if want == have {
			return true
		}
		a, err1 := url.Parse(want)
		b, err2 := url.Parse(have)
		if err1 != nil || err2 != nil || a.Scheme != "http" || b.Scheme != "http" || a.Hostname() != b.Hostname() || !loopback(a.Hostname()) {
			return false
		}
		a.Host, b.Host = net.JoinHostPort(a.Hostname(), "0"), net.JoinHostPort(b.Hostname(), "0")
		return a.String() == b.String()
	})
}

// ---- asking ----

// mcpAsk is an app waiting for the owner's answer, and then the code it is
// given.
type mcpAsk struct {
	client, name, redirect, state, challenge, scope, issuer string
	made                                                    time.Time
	// from is the address that asked.
	from string
	// cli: it is the command line tool (cli_signin.go), not a connected app.
	cli bool
	// Once approved:
	owner, may string
}

type mcpAsks struct {
	mu      sync.Mutex
	pending map[string]mcpAsk // by request id
	codes   map[string]mcpAsk // by hash of the code
}

func putAsk(m *map[string]mcpAsk, id string, a mcpAsk, keep time.Duration) {
	if *m == nil {
		*m = map[string]mcpAsk{}
	}
	// When it is full, the one to go is the oldest from whoever has the
	// most waiting: a flood of requests from one address pushes out its
	// own, not the one a person is about to answer.
	count, oldest := map[string]int{}, map[string]string{}
	for k, x := range *m {
		if time.Since(x.made) > keep {
			delete(*m, k)
			continue
		}
		count[x.from]++
		if o, ok := oldest[x.from]; !ok || x.made.Before((*m)[o].made) {
			oldest[x.from] = k
		}
	}
	if len(*m) >= maxMCPPending {
		most := a.from
		for from, n := range count {
			if n > count[most] {
				most = from
			}
		}
		delete(*m, oldest[most])
	}
	a.made = time.Now()
	(*m)[id] = a
}

func (x *mcpAsks) get(id string) (mcpAsk, bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	a, ok := x.pending[id]
	return a, ok && time.Since(a.made) <= mcpPendingFor
}

// take ends a pending request: it is answered once.
func (x *mcpAsks) take(id string) (mcpAsk, bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	a, ok := x.pending[id]
	delete(x.pending, id)
	return a, ok && time.Since(a.made) <= mcpPendingFor
}

func (x *mcpAsks) redeem(code string) (mcpAsk, bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	h := hashToken(code)
	a, ok := x.codes[h]
	delete(x.codes, h)
	return a, ok && time.Since(a.made) <= mcpCodeFor
}

var challengeRe = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// mcpAuthorize takes an app's request to be let in. Until the client and
// the address to go back to are known to be good, a mistake is shown here
// and nobody is sent anywhere.
func (s *Server) mcpAuthorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c, ok := s.mcpClientOf(q.Get("client_id"))
	if !ok {
		s.appPage(w, http.StatusBadRequest, appView{Page: "problem", Msg: "The app gave a registration this server doesn't know. Remove the server from the app and add it again."})
		return
	}
	back := q.Get("redirect_uri")
	if back == "" && len(c.Redirects) == 1 {
		back = c.Redirects[0]
	}
	if !redirectOK(back, c.Redirects) {
		s.appPage(w, http.StatusBadRequest, appView{Page: "problem", Msg: "The app asked to be sent back to an address it didn't register."})
		return
	}
	a := mcpAsk{client: hashToken(q.Get("client_id")), name: c.Name, redirect: back, state: q.Get("state"), challenge: q.Get("code_challenge"), scope: q.Get("scope"), issuer: s.mcpBase(r), from: askedFrom(r)}
	refuse := func(kind, msg string) {
		http.Redirect(w, r, a.back(url.Values{"error": {kind}, "error_description": {msg}}), http.StatusFound)
	}
	switch {
	case q.Get("response_type") != "code":
		refuse("unsupported_response_type", "only response_type=code")
		return
	case q.Get("code_challenge_method") != "S256" || !challengeRe.MatchString(a.challenge):
		refuse("invalid_request", "PKCE with S256 is needed")
		return
	case len(a.state) > 2000:
		refuse("invalid_request", "state is too long")
		return
	case !s.ownResource(q["resource"]):
		refuse("invalid_target", "this server only gives access to its own "+mcpPath)
		return
	}
	id := newSecret()
	s.mcpAsks.mu.Lock()
	putAsk(&s.mcpAsks.pending, id, a, mcpPendingFor)
	s.mcpAsks.mu.Unlock()
	http.Redirect(w, r, "/oauth/approve?request="+id, http.StatusSeeOther)
}

// ownResource reports whether what a token is asked for is this server's
// MCP address, under any of its names. Older apps don't say.
func (s *Server) ownResource(list []string) bool {
	for _, raw := range list {
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || !s.hostAllowed(strings.ToLower(u.Host)) || u.Path != "" && u.Path != "/" && strings.TrimSuffix(u.Path, "/") != mcpPath {
			return false
		}
	}
	return true
}

// back is the app's address with an answer in it.
func (a mcpAsk) back(v url.Values) string {
	u, _ := url.Parse(a.redirect)
	q := u.Query()
	for k := range v {
		q.Set(k, v.Get(k))
	}
	if a.state != "" {
		q.Set("state", a.state)
	}
	q.Set("iss", a.issuer)
	u.RawQuery = q.Encode()
	return u.String()
}

// askedFrom is the address a request came from, without its port.
func askedFrom(r *http.Request) string {
	if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		return ap.Addr().Unmap().String()
	}
	return r.RemoteAddr
}
