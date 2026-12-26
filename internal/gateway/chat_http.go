package gateway

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"
)

func (s *Server) chatRoutes(api routes) {
	api.HandleFunc("GET /api/chat", s.listChats)
	api.HandleFunc("POST /api/chat", s.newChat)
	api.HandleFunc("DELETE /api/chat", s.deleteChats)
	api.HandleFunc("GET /api/chat/{id}", s.getChat)
	api.HandleFunc("PATCH /api/chat/{id}", s.patchChat)
	api.HandleFunc("DELETE /api/chat/{id}", s.deleteChat)
	api.HandleFunc("POST /api/chat/{id}/messages", s.postChatMessage)
}

// chatModel is a model someone can pick in the chat.
type chatModel struct {
	ModelRef
	// From is the connection's name; Local, that it stays on the network.
	From  string `json:"from"`
	Local bool   `json:"local"`
}

// listChats is everything the Chat page opens with: the person's
// conversations, the models they can pick and today's budget.
func (s *Server) listChats(w http.ResponseWriter, r *http.Request) {
	models := []chatModel{}
	if s.assistantLevel() != "off" {
		for _, c := range s.modelConns() {
			for _, m := range c.Models {
				models = append(models, chatModel{ModelRef: ModelRef{Conn: c.ID, Model: m}, From: c.Name, Local: c.Local()})
			}
		}
	}
	def, _ := s.defaultModel()
	writeJSON(w, map[string]any{
		"chats": s.chats.list(userOf(r)), "models": models, "default": def,
		// Off in Settings is not the same as nothing set up.
		"off":    s.hasModel() && s.assistantLevel() == "off",
		"budget": map[string]int{"used": s.store.AssistantUsage(0), "limit": s.cfg.AssistantDailyTokens},
	})
}

func (s *Server) newChat(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Model ModelRef `json:"model"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body)
	if _, _, err := s.clientFor(body.Model); err != nil {
		body.Model, _ = s.defaultModel()
	}
	c := Chat{Model: body.Model, Messages: []ChatMsg{}}
	if err := s.chats.save(userOf(r), &c); err != nil {
		chatError(w, err)
		return
	}
	writeJSONStatus(w, http.StatusCreated, c)
}

func chatError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNoChat):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, errChatFull):
		http.Error(w, err.Error(), http.StatusConflict)
	default:
		http.Error(w, "the conversation could not be saved: "+err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) getChat(w http.ResponseWriter, r *http.Request) {
	c, err := s.chats.get(userOf(r), r.PathValue("id"))
	if err != nil {
		chatError(w, err)
		return
	}
	writeJSON(w, c)
}

// patchChat renames a conversation or changes its model.
func (s *Server) patchChat(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title *string   `json:"title"`
		Model *ModelRef `json:"model"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	user, id := userOf(r), r.PathValue("id")
	if !s.chats.begin(user, id) {
		http.Error(w, "wait for the answer to finish first", http.StatusConflict)
		return
	}
	defer s.chats.end(user, id)
	c, err := s.chats.get(user, id)
	if err != nil {
		chatError(w, err)
		return
	}
	if body.Title != nil {
		t := strings.Join(strings.Fields(*body.Title), " ")
		if t == "" || utf8.RuneCountInString(t) > maxChatTitle {
			http.Error(w, "a title has 1 to 80 characters", http.StatusBadRequest)
			return
		}
		c.Title = t
	}
	if body.Model != nil {
		if _, _, err := s.clientFor(*body.Model); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		c.Model = *body.Model
	}
	if err := s.chats.save(user, &c); err != nil {
		chatError(w, err)
		return
	}
	writeJSON(w, c)
}

func (s *Server) deleteChat(w http.ResponseWriter, r *http.Request) {
	if err := s.chats.remove(userOf(r), r.PathValue("id")); err != nil {
		chatError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteChats removes every conversation the person has.
func (s *Server) deleteChats(w http.ResponseWriter, r *http.Request) {
	n, err := s.chats.removeAll(userOf(r))
	if err != nil {
		chatError(w, err)
		return
	}
	if n > 0 {
		s.record(AuditEntry{Who: userOf(r), What: "Deleted all of their saved conversations" + via(r.Context())})
	}
	w.WriteHeader(http.StatusNoContent)
}
