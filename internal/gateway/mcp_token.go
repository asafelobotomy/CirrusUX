package gateway

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
)

// mcpToken swaps an approved app's code for its tokens, and later a
// renewal for new ones (mcp_oauth.go has the steps before).
func (s *Server) mcpToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request", "send a form")
		return
	}
	f := r.PostForm
	if _, ok := s.mcpClientOf(f.Get("client_id")); !ok {
		oauthError(w, http.StatusUnauthorized, "invalid_client", "this server doesn't know the client: register again")
		return
	}
	if !s.ownResource(f["resource"]) {
		oauthError(w, http.StatusBadRequest, "invalid_target", "this server only gives access to its own "+mcpPath)
		return
	}
	client := hashToken(f.Get("client_id"))
	switch f.Get("grant_type") {
	case "authorization_code":
		a, ok := s.mcpAsks.redeem(f.Get("code"))
		sum := sha256.Sum256([]byte(f.Get("code_verifier")))
		if !ok || a.cli || a.client != client || f.Has("redirect_uri") && f.Get("redirect_uri") != a.redirect ||
			!hmac.Equal([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(a.challenge)) {
			oauthError(w, http.StatusBadRequest, "invalid_grant", "the code isn't accepted: it works once, for a minute, for the app that asked")
			return
		}
		t, app, err := s.mcp.signIn(a.owner, a.name, client, a.may)
		if err != nil {
			oauthError(w, http.StatusBadRequest, "invalid_grant", err.Error())
			return
		}
		s.record(AuditEntry{Who: a.owner, Area: areaPeople, What: "Connected the app " + app.Name + ", which may " + mayWords(app.May)})
		sendTokens(w, t, app)
	case "refresh_token":
		t, app, err := s.mcp.renew(f.Get("refresh_token"), client)
		if err != nil {
			if errors.Is(err, errMCPStolen) {
				s.stopCommands(app.ID)
				s.record(AuditEntry{Who: app.Owner, Area: areaPeople, What: "Disconnected the app " + app.Name + ": an old sign-in of its was used again"})
			}
			oauthError(w, http.StatusBadRequest, "invalid_grant", err.Error())
			return
		}
		sendTokens(w, t, app)
	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type", "authorization_code or refresh_token")
	}
}

func sendTokens(w http.ResponseWriter, t mcpTokens, a MCPApp) {
	scope := mcpScopeLook
	if a.May == mcpFull {
		scope += " " + mcpScopeFull
	}
	writeJSON(w, map[string]any{"access_token": t.Access, "token_type": "Bearer", "expires_in": int(mcpAccessFor.Seconds()), "refresh_token": t.Refresh, "scope": scope})
}

func mayWords(may string) string {
	if may == mcpFull {
		return "look, act and run commands"
	}
	return "only look"
}
