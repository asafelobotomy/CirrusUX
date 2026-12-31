package gateway

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
)

// `cirrusux login`: the tool listens on a port of its own computer and
// opens /cli/signin in the browser. The owner, signed in to the panel as
// always, answers on the page connected apps use (mcp_approve.go). The
// browser takes a code back to that port, and the tool swaps it for a key.
// Only whoever holds the verifier behind the challenge can do that.

var cliStateRe = regexp.MustCompile(`^[A-Za-z0-9_-]{16,100}$`)

func (s *Server) cliSignin(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	port, err := strconv.Atoi(q.Get("port"))
	name := cleanAppName(q.Get("name"))
	if err != nil || port < 1024 || port > 65535 || name == "" || !cliStateRe.MatchString(q.Get("state")) || !challengeRe.MatchString(q.Get("challenge")) {
		s.appPage(w, http.StatusBadRequest, appView{Page: "problem", CLI: true, Msg: "This link is incomplete. Run cirrusux login again and use the link it opens."})
		return
	}
	id := newSecret()
	s.mcpAsks.mu.Lock()
	putAsk(&s.mcpAsks.pending, id, mcpAsk{cli: true, from: askedFrom(r), name: name, redirect: "http://127.0.0.1:" + strconv.Itoa(port) + "/callback",
		state: q.Get("state"), challenge: q.Get("challenge"), issuer: s.mcpBase(r)}, mcpPendingFor)
	s.mcpAsks.mu.Unlock()
	http.Redirect(w, r, "/oauth/approve?request="+url.QueryEscape(id), http.StatusSeeOther)
}

// cliKey swaps the code for a key.
func (s *Server) cliKey(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "send a form", http.StatusBadRequest)
		return
	}
	a, ok := s.mcpAsks.redeem(r.PostForm.Get("code"))
	sum := sha256.Sum256([]byte(r.PostForm.Get("verifier")))
	if !ok || !a.cli || !hmac.Equal([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(a.challenge)) {
		problem(w, http.StatusBadRequest, "signin", "The code isn't accepted: it works once, for a minute. Run cirrusux login again")
		return
	}
	secret, k, err := s.cli.add(a.owner, a.name, a.may, 0, true)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.recordPeople(a.owner, "Let the command line on "+k.Name+" in ("+cliMayWords(k.May)+")")
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, map[string]any{"key": secret, "name": k.Name, "may": k.May, "server": s.serverName()})
}
