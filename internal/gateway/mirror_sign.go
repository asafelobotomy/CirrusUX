package gateway

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"cirrusux/internal/githost"
	"cirrusux/internal/people"
)

// How the gateway signs in where a repository is copied. A repository can
// have a token of its own, which is the only kind another Git server ever
// gets; without one, a repository on GitHub uses the server's GitHub
// token. A token goes only to the host of the address it was set for:
// changing the address to another host deletes it.

// sign is the name and token to use for repo at addr. The caller holds
// st.mu.
func (st *mirrorStore) sign(repo, addr string) (user, token string) {
	if o, ok := st.f.Own[repo]; ok && o.Token != "" {
		return o.User, o.Token
	}
	if githost.IsGitHub(addr) {
		return "", st.f.Token
	}
	return "", ""
}

func errNoSign(addr string) error {
	if githost.IsGitHub(addr) {
		return githost.Errf(githost.CodeCopyNoToken, "No GitHub token is set")
	}
	return githost.Errf(githost.CodeCopyNoToken, "No token is set for %s. Set one in the repository's Settings", githost.Place(addr))
}

func goodToken(v string) bool {
	return len(v) >= 8 && len(v) <= 512 && !strings.ContainsFunc(v, func(c rune) bool { return c <= ' ' || c > '~' })
}

// mirrorOwnTokenPut sets a repository's own token. Like the GitHub token
// it comes in the request body and is never sent back.
func (s *Server) mirrorOwnTokenPut(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var body struct {
		User  string `json:"user"`
		Value string `json:"value"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
		gitError(w, errBadBody())
		return
	}
	user, v := strings.TrimSpace(body.User), strings.TrimSpace(body.Value)
	if !goodToken(v) || len(user) > 100 || strings.ContainsFunc(user, func(c rune) bool { return c <= ' ' || c > '~' || c == ':' }) {
		gitError(w, githost.Errf(githost.CodeCopyTokenFormat, "That doesn't look like a token, or the name has a space or a colon in it"))
		return
	}
	st := s.mirror
	st.mu.Lock()
	cfg, ok := st.f.Repos[name]
	if !ok || cfg.URL == "" {
		st.mu.Unlock()
		gitError(w, githost.Errf(githost.CodeCopyAddress, "Save the address first, so the token is tied to its host"))
		return
	}
	if st.f.Own == nil {
		st.f.Own = map[string]ownSign{}
	}
	_, replaced := st.f.Own[name]
	st.f.Own[name] = ownSign{User: user, Token: v, Set: time.Now()}
	err := st.save()
	st.mu.Unlock()
	if err != nil {
		gitError(w, errSave("the token", err))
		return
	}
	what := "Set a token for " + name + " at " + githost.Place(cfg.URL)
	if replaced {
		what = "Replaced the token for " + name + " at " + githost.Place(cfg.URL)
	}
	s.record(AuditEntry{Who: userOf(r), Area: people.Code, What: what})
	writeJSON(w, st.view(name))
}

func (s *Server) mirrorOwnTokenDelete(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	st := s.mirror
	st.mu.Lock()
	_, had := st.f.Own[name]
	delete(st.f.Own, name)
	err := st.save()
	st.mu.Unlock()
	if err != nil {
		gitError(w, errSave("the change", err))
		return
	}
	if had {
		s.record(AuditEntry{Who: userOf(r), Area: people.Code, What: "Deleted the token of " + name + " for copies"})
	}
	writeJSON(w, st.view(name))
}
