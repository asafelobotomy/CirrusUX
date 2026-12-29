package gateway

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cirrusux/internal/githost"
	"cirrusux/internal/people"
)

// called is a webhook's name for a line in Activity, if it has one.
func called(name string) string {
	if name == "" {
		return ""
	}
	return ` ("` + name + `")`
}

func (s *Server) webhookRoutes(api routes, on func(http.HandlerFunc) http.HandlerFunc) {
	repo := func(h func(w http.ResponseWriter, r *http.Request, name string)) http.HandlerFunc {
		return on(func(w http.ResponseWriter, r *http.Request) {
			name := r.PathValue("name")
			if s.webhooks == nil || !s.git.Exists(name) {
				gitError(w, errNoRepo(name))
				return
			}
			h(w, r, name)
		})
	}
	list := func(w http.ResponseWriter, name string) {
		writeJSON(w, map[string]any{"list": s.webhooks.view(name)})
	}
	api.HandleFunc("GET /api/git/repos/{name}/webhooks", repo(func(w http.ResponseWriter, _ *http.Request, name string) { list(w, name) }))
	api.HandleFunc("POST /api/git/repos/{name}/webhooks", repo(func(w http.ResponseWriter, r *http.Request, name string) {
		var body struct{ URL, Secret, Name string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
			gitError(w, errBadBody())
			return
		}
		addr := strings.TrimSpace(body.URL)
		label := strings.TrimSpace(body.Name)
		if err := s.webhooks.add(name, addr, body.Secret, label); err != nil {
			gitError(w, err)
			return
		}
		u, _ := url.Parse(addr)
		s.record(AuditEntry{Who: userOf(r), Area: people.Code, What: "Added a webhook to " + name + ", to " + u.Host + called(label)})
		list(w, name)
	}))
	api.HandleFunc("DELETE /api/git/repos/{name}/webhooks/{id}", repo(func(w http.ResponseWriter, r *http.Request, name string) {
		if s.webhooks.remove(name, r.PathValue("id")) {
			s.record(AuditEntry{Who: userOf(r), Area: people.Code, What: "Removed a webhook from " + name})
		}
		list(w, name)
	}))
	api.HandleFunc("POST /api/git/repos/{name}/webhooks/{id}/test", repo(func(w http.ResponseWriter, r *http.Request, name string) {
		st := s.webhooks
		st.mu.Lock()
		var hook *Webhook
		for _, h := range st.f.Repos[name] {
			if h.ID == r.PathValue("id") {
				hook = &h
				break
			}
		}
		st.mu.Unlock()
		if hook == nil {
			gitError(w, githost.Errf(githost.CodeHookAddress, "That webhook was removed. Reload the page"))
			return
		}
		body, _ := json.Marshal(map[string]any{"event": hookPing, "repo": name, "at": time.Now().UTC()})
		if err := st.send(r.Context(), name, *hook, hookPing, body); err != nil {
			gitError(w, err)
			return
		}
		list(w, name)
	}))
}
