package gateway

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"cirrusux/internal/people"
)

// The command line tool's way in (docs/CLI.md). It uses the panel's own
// API, at /cli/api/… instead of /api/…, and there only its key counts: no
// cookie and no identity header is believed, so a reverse proxy can let
// this address through without its login page. What a key may do is looked
// up on every request, and never more than its owner may.

const cliPrefix = "/cli"

// problemHeader tells the tool why it was refused, in a word: signin,
// level (the key may only look), panel (only the panel does this), asleep.
const problemHeader = "X-Cirrus-Problem"

type cliCtxKey struct{}

// cliKeyOf is the command line key a request came with, if any.
func cliKeyOf(r *http.Request) (CLIKey, bool) {
	if c, ok := r.Context().Value(cliCtxKey{}).(*cliRequest); ok {
		return c.key, true
	}
	return CLIKey{}, false
}

// cliRequest is a request the tool made.
type cliRequest struct {
	key CLIKey
	// said: what the log says about it names the key already.
	said atomic.Bool
}

// via goes after what the log says about something, to name the command
// line key it was done with, if one was. A change that is logged without
// it gets a line of its own (logCLI).
func via(ctx context.Context) string {
	c, ok := ctx.Value(cliCtxKey{}).(*cliRequest)
	if !ok {
		return ""
	}
	c.said.Store(true)
	return " (from the command line, " + c.key.Name + ")"
}

func (s *Server) cliRoutes(mux *http.ServeMux, apiMux *http.ServeMux, api routes) {
	mux.Handle(cliPrefix+"/api/", s.hostGate(http.StripPrefix(cliPrefix, s.cliAuth(apiMux))))
	mux.Handle(cliPrefix+"/", s.hostGate(http.NotFoundHandler())) // never the panel's own page
	mux.Handle("GET "+cliPrefix+"/signin", s.hostGate(http.HandlerFunc(s.cliSignin)))
	mux.Handle("POST "+cliPrefix+"/key", s.hostGate(http.HandlerFunc(s.cliKey)))
	mux.Handle("DELETE "+cliPrefix+"/key", s.hostGate(http.HandlerFunc(s.cliLeave)))
	api.HandleFunc("GET /api/cli", s.getCLI)
	api.HandleFunc("POST /api/cli/git", s.cliGitPass)
	api.HandleFunc("POST /api/cli/keys", s.postCLIKey)
	api.HandleFunc("PUT /api/cli/keys/{id}", s.putCLIKey)
	api.HandleFunc("DELETE /api/cli/keys/{id}", s.deleteCLIKey)
}

func problem(w http.ResponseWriter, code int, kind, msg string) {
	w.Header().Set(problemHeader, kind)
	http.Error(w, msg, code)
}

func (s *Server) cliAuth(api *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			http.Error(w, "cross-site request refused", http.StatusForbidden)
			return
		}
		secret, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		k, ok := s.cli.check(strings.TrimSpace(secret))
		a, still := s.accessNow(k.Owner)
		if !ok || !still || !a.Owner() {
			if secret != "" {
				s.refused("Refused a command line key that has ended or isn't known" + sender(r))
			}
			w.Header().Set("WWW-Authenticate", "Bearer")
			problem(w, http.StatusUnauthorized, "signin", "This key isn't accepted: it ended, or was removed in the panel. Sign in again")
			return
		}
		ask := &cliRequest{key: k}
		// A pattern is empty when nothing matches; the mux then says so.
		if _, pattern := api.Handler(r); pattern != "" {
			switch need := cliNeeds[pattern]; {
			case need == cliNever:
				problem(w, http.StatusForbidden, "panel", "Only the panel does this: open it in a browser")
				return
			case need == cliFull && k.May != mcpFull:
				problem(w, http.StatusForbidden, "level", onlyLooks)
				return
			}
			defer s.logCLI(r, ask, pattern, &w)()
		}
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		done, ok := s.cli.begin(k, cancel)
		if !ok {
			problem(w, http.StatusUnauthorized, "signin", "This key was just changed in the panel. Try again")
			return
		}
		defer done()
		s.people.Seen(a.ID)
		ctx = context.WithValue(context.WithValue(ctx, ctxKey{}, a), cliCtxKey{}, ask)
		api.ServeHTTP(w, r.WithContext(ctx))
	})
}

// cliLeave takes back the key that asks for it: cirrusux logout.
func (s *Server) cliLeave(w http.ResponseWriter, r *http.Request) {
	secret, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	k, ok := s.cli.check(strings.TrimSpace(secret))
	if !ok || !sameOrigin(r) {
		problem(w, http.StatusUnauthorized, "signin", "This key isn't accepted")
		return
	}
	if _, err := s.cli.remove(func(x CLIKey) bool { return x.ID == k.ID }); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.recordPeople(k.Owner, "The command line on "+k.Name+" signed out")
	w.WriteHeader(http.StatusNoContent)
}

const onlyLooks = "This key is view only. Give it full access in the panel: Settings, Command line"

// cliPrivate are actions that change nothing and still aren't for a key
// that only looks: logs can hold a password, and the others name folders
// and files (lookWords).
var cliPrivate = map[string]bool{"logs": true, "files_places": true, "files_list": true, "transfers": true}

// lookWords says what a view only command line key gets. The approval page
// and docs/CLI.md say the same; a test keeps them in step.
const lookWords = "See status, apps, backups, repositories, builds and Activity. No logs, files, code or conversations, and no changes."

// cliMayAct reports whether a key may take an action: one that only looks
// takes those that change nothing, but for the private ones.
func cliMayAct(r *http.Request, action string, spec actionSpec) bool {
	k, ok := cliKeyOf(r)
	return !ok || k.May == mcpFull || spec.readOnly && !cliPrivate[action]
}

// logCLI writes down a change that went well, with the key's name, unless
// its handler did. What changes nothing is left out (cliQuiet). It puts a writer
// that notes the answer's status in place of w.
func (s *Server) logCLI(r *http.Request, c *cliRequest, pattern string, w *http.ResponseWriter) func() {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || cliQuiet[pattern] {
		return func() {}
	}
	sw := &statusWriter{ResponseWriter: *w}
	*w = sw
	return func() {
		if sw.code < 400 && !c.said.Load() {
			s.record(AuditEntry{Who: c.key.Owner, What: "Used the command line, " + c.key.Name + ": " + r.Method + " " + cleanAppName(r.URL.Path)})
		}
	}
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.code == 0 {
		w.code = code
	}
	w.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach the connection, to stream.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// ---- the panel's page ----

type cliKeyView struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	May      string     `json:"may"`
	SignedIn bool       `json:"signedIn"`
	Created  time.Time  `json:"created"`
	LastUsed *time.Time `json:"lastUsed,omitempty"`
	Expires  *time.Time `json:"expires,omitempty"`
	Ended    bool       `json:"ended"`
}

func viewCLIKey(k CLIKey) cliKeyView {
	return cliKeyView{ID: k.ID, Name: k.Name, May: k.May, SignedIn: k.SignedIn, Created: k.Created, LastUsed: k.LastUsed, Expires: k.Expires, Ended: k.ended(time.Now())}
}

func (s *Server) getCLI(w http.ResponseWriter, r *http.Request) {
	keys := []cliKeyView{}
	for _, k := range s.cli.list() {
		keys = append(keys, viewCLIKey(k))
	}
	out := map[string]any{"url": s.mcpBase(r), "keys": keys}
	if viaLocal(r) && r.TLS != nil && s.cfg.Local.Cert == "" {
		// The tool shows this to compare, the first time it connects.
		if _, fp, err := LocalTLS(s.cfg); err == nil {
			out["fingerprint"] = fp
		}
	}
	writeJSON(w, out)
}

func cliMayWords(may string) string {
	if may == mcpFull {
		return "full access"
	}
	return "view only"
}

func (s *Server) postCLIKey(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Name string `json:"name"`
		May  string `json:"may"`
		Days int    `json:"days"`
	}
	if !readBody(w, r, &q) {
		return
	}
	secret, k, err := s.cli.add(userOf(r), q.Name, q.May, q.Days, false)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.recordPeople(userOf(r), "Made the command line key "+k.Name+" ("+cliMayWords(k.May)+")")
	writeJSONStatus(w, http.StatusCreated, map[string]any{"secret": secret, "key": viewCLIKey(k)})
}

func (s *Server) putCLIKey(w http.ResponseWriter, r *http.Request) {
	var q struct {
		May string `json:"may"`
	}
	if !readBody(w, r, &q) {
		return
	}
	k, err := s.cli.setMay(r.PathValue("id"), q.May)
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, errNoCLIKey) {
			code = http.StatusNotFound
		}
		http.Error(w, err.Error(), code)
		return
	}
	s.recordPeople(userOf(r), "Changed the command line key "+k.Name+" to "+cliMayWords(k.May))
	writeJSON(w, viewCLIKey(k))
}

func (s *Server) deleteCLIKey(w http.ResponseWriter, r *http.Request) {
	gone, err := s.cli.remove(func(k CLIKey) bool { return k.ID == r.PathValue("id") })
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if len(gone) == 0 {
		http.Error(w, errNoCLIKey.Error(), http.StatusNotFound)
		return
	}
	s.recordPeople(userOf(r), "Removed the command line key "+gone[0].Name)
	w.WriteHeader(http.StatusNoContent)
}

// cliActivity is Activity as a key gets it: one that only looks gets no
// files or their names (lookWords), so not what was done with them either.
func cliActivity(r *http.Request, list []AuditEntry) []AuditEntry {
	if k, ok := cliKeyOf(r); ok && k.May != mcpFull {
		return slices.DeleteFunc(list, func(e AuditEntry) bool { return e.Area == people.Files })
	}
	return list
}
