package gateway

import (
	"encoding/json"
	"net/http"
	"strconv"

	"cirrusux/internal/githost"
	"cirrusux/internal/people"
)

// A repository's to-do list (docs/GIT.md "To-do list"). Routes of their
// own, not actions: ticking a line isn't worth a line in the queue, and
// only adding and deleting are written to Activity.

func (s *Server) todoRoutes(api routes, on func(http.HandlerFunc) http.HandlerFunc) {
	api.HandleFunc("GET /api/git/repos/{name}/todo", on(func(w http.ResponseWriter, r *http.Request) {
		list, err := s.git.Todos(r.PathValue("name"))
		todoReply(w, list, err)
	}))
	api.HandleFunc("POST /api/git/repos/{name}/todo", on(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Text string }
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil {
			gitError(w, errBadBody())
			return
		}
		name := r.PathValue("name")
		list, err := s.git.AddTodo(name, body.Text)
		if err == nil {
			s.record(AuditEntry{Who: userOf(r), Area: people.Code, What: "Added a to-do to " + name})
		}
		todoReply(w, list, err)
	}))
	api.HandleFunc("PUT /api/git/repos/{name}/todo/{id}", on(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text *string
			Done *bool
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil {
			gitError(w, errBadBody())
			return
		}
		id, _ := strconv.Atoi(r.PathValue("id"))
		list, err := s.git.SetTodo(r.PathValue("name"), id, body.Text, body.Done)
		todoReply(w, list, err)
	}))
	// DELETE …/todo/done clears every line that is ticked.
	api.HandleFunc("DELETE /api/git/repos/{name}/todo/{id}", on(func(w http.ResponseWriter, r *http.Request) {
		name, what := r.PathValue("name"), "Deleted a to-do of "
		id, err := strconv.Atoi(r.PathValue("id"))
		if r.PathValue("id") == "done" {
			id, err, what = 0, nil, "Cleared the done to-dos of "
		}
		if err != nil || id < 0 || id == 0 && r.PathValue("id") != "done" {
			gitError(w, githost.Errf(githost.CodeNoTodo, "There's no to-do %q in %s", r.PathValue("id"), name))
			return
		}
		list, err := s.git.DeleteTodo(name, id)
		if err == nil {
			s.record(AuditEntry{Who: userOf(r), Area: people.Code, What: what + name})
		}
		todoReply(w, list, err)
	}))
}

func todoReply(w http.ResponseWriter, list []githost.Todo, err error) {
	if err != nil {
		gitError(w, err)
		return
	}
	if list == nil {
		list = []githost.Todo{}
	}
	writeJSON(w, map[string]any{"list": list})
}
