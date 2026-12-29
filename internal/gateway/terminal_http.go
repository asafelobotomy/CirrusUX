package gateway

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"time"

	"cirrusux/internal/access"
)

// The terminal's HTTP side (terminal.go has the sessions).

func (s *Server) terminalRoutes(api routes) {
	on := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !s.cfg.Terminal.On {
				http.Error(w, "the terminal is off (CIRRUS_TERMINAL=on on the gateway)", http.StatusNotFound)
				return
			}
			// Reads too: a cross-site page can't send this header.
			if r.Header.Get("X-Cirrus-Request") != "1" {
				http.Error(w, "cross-site request refused", http.StatusForbidden)
				return
			}
			h(w, r)
		}
	}
	api.HandleFunc("GET /api/terminal", on(s.terminalInfo))
	api.HandleFunc("POST /api/terminal", on(s.terminalOpen))
	api.HandleFunc("GET /api/terminal/{id}/output", on(s.terminalOutput))
	api.HandleFunc("POST /api/terminal/{id}/input", on(s.terminalInput))
	api.HandleFunc("POST /api/terminal/{id}/resize", on(s.terminalResize))
	api.HandleFunc("DELETE /api/terminal/{id}", on(s.terminalClose))
}

func (s *Server) terminalInfo(w http.ResponseWriter, r *http.Request) {
	info := map[string]any{"host": s.cfg.Terminal.Host, "port": s.cfg.Terminal.Port}
	if k, err := s.terminalKey(); err != nil {
		info["keyError"] = err.Error()
	} else {
		info["publicKey"] = k
	}
	// Why Files (sftp) can't be opened here, "" when it can.
	info["sftpOff"] = s.sftpRefused()
	// Whether ssh connects to the server itself, whose host keys the
	// Accounts data lists, and not to some other address.
	// In a single setup the gateway is the server, also under its loopback name.
	info["sameHost"] = s.cfg.Terminal.Host == s.cfg.ServerHost || (s.cfg.Setup == "single" && ownName(s.cfg.Terminal.Host))
	info["max"] = terminalSessions
	info["sessions"] = s.ownTerminals(userOf(r))
	writeJSON(w, info)
}

// openTerminal is a running session, as the page lists it.
type openTerminal struct {
	ID      string    `json:"id"`
	User    string    `json:"user"`
	Kind    string    `json:"kind"`
	Started time.Time `json:"started"`
	Open    bool      `json:"open"` // a page is showing it
}

// ownTerminals lists one person's running sessions, oldest first.
func (s *Server) ownTerminals(who string) []openTerminal {
	s.terms.mu.Lock()
	defer s.terms.mu.Unlock()
	list := []openTerminal{}
	for _, x := range s.terms.sessions {
		if x.owner == who {
			list = append(list, openTerminal{x.id, x.user, x.kind, x.started, x.out.open()})
		}
	}
	slices.SortFunc(list, func(a, b openTerminal) int { return a.Started.Compare(b.Started) })
	return list
}

func (s *Server) terminalOpen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		User string `json:"user"`
		Kind string `json:"kind"`
		Cols int    `json:"cols"`
		Rows int    `json:"rows"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	req.Kind = cmp.Or(req.Kind, "ssh")
	if req.Kind != "ssh" && req.Kind != "sftp" {
		http.Error(w, "kind must be ssh or sftp", http.StatusBadRequest)
		return
	}
	if !access.UserRe.MatchString(req.User) {
		http.Error(w, "pick an account to log in as", http.StatusBadRequest)
		return
	}
	snap := s.store.Snapshot()
	if v := s.power.View(time.Now(), snap); v.State != "awake" {
		http.Error(w, s.serverName()+" isn't awake. Wake it first.", http.StatusConflict)
		return
	}
	if _, err := s.terminalKey(); err != nil {
		slog.Warn("terminal key", "err", err) // password logins still work
	}
	sess, err := s.startTerminal(userOf(r), req.User, req.Kind, req.Cols, req.Rows)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	s.record(AuditEntry{Who: sess.owner, What: fmt.Sprintf("Opened %s to %s as %s", kindName(sess.kind), s.serverName(), sess.user) + via(r.Context())})
	writeJSONStatus(w, http.StatusCreated, map[string]string{"id": sess.id})
}

func kindName(kind string) string {
	if kind == "sftp" {
		return "an SFTP session"
	}
	return "a terminal"
}

// session finds the caller's own session.
func (s *Server) session(w http.ResponseWriter, r *http.Request) *termSession {
	s.terms.mu.Lock()
	sess := s.terms.sessions[r.PathValue("id")]
	s.terms.mu.Unlock()
	if sess == nil || sess.owner != userOf(r) {
		http.Error(w, "no such terminal", http.StatusNotFound)
		return nil
	}
	return sess
}

// terminalOutput streams the session's output until it ends, from a place
// in it (?from=) and to one page at a time. A page names itself (?view=)
// and takes over from another only when asked to (?take=1). Where the
// stream starts, and how much there was then, go in two headers.
func (s *Server) terminalOutput(w http.ResponseWriter, r *http.Request) {
	sess := s.session(w, r)
	if sess == nil {
		return
	}
	q := r.URL.Query()
	from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
	rd, start, end := sess.out.attach(q.Get("view"), from, q.Get("take") == "1")
	if rd == nil {
		http.Error(w, "this terminal is open in another window", http.StatusConflict)
		return
	}
	defer sess.out.detach(rd)
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	h.Set("X-Cirrus-From", strconv.FormatInt(start, 10))
	h.Set("X-Cirrus-End", strconv.FormatInt(end, 10))
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	rc.Flush()
	for {
		b := sess.out.next(r.Context(), rd)
		if b == nil {
			return
		}
		if _, err := w.Write(b); err != nil {
			return
		}
		rc.Flush()
		// Output that reaches an open page keeps the session: a long
		// build or a log being followed isn't idle.
		sess.touch()
	}
}

func (s *Server) terminalInput(w http.ResponseWriter, r *http.Request) {
	sess := s.session(w, r)
	if sess == nil {
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		http.Error(w, "input too long", http.StatusRequestEntityTooLarge)
		return
	}
	sess.touch()
	if _, err := sess.pty.Write(b); err != nil {
		http.Error(w, "the terminal has closed", http.StatusGone)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) terminalResize(w http.ResponseWriter, r *http.Request) {
	sess := s.session(w, r)
	if sess == nil {
		return
	}
	var req struct{ Cols, Rows int }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256)).Decode(&req); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	if err := setPTYSize(sess.pty, clamp(req.Cols, 20, 500, 80), clamp(req.Rows, 5, 200, 24)); err != nil && !errors.Is(err, os.ErrClosed) {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) terminalClose(w http.ResponseWriter, r *http.Request) {
	sess := s.session(w, r)
	if sess == nil {
		return
	}
	s.stopTerminal(sess, "")
	w.WriteHeader(http.StatusNoContent)
}

// ownName: whether a host is this machine's loopback name or address.
func ownName(host string) bool {
	return host == "localhost" || host == "::1" || (len(host) > 4 && host[:4] == "127.")
}
