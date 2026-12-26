package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"cirrusux/internal/assistant"
)

func (s *Server) modelRoutes(api routes) {
	api.HandleFunc("GET /api/models", s.getModels)
	api.HandleFunc("POST /api/models", s.postModel)
	api.HandleFunc("PUT /api/models/default", s.putDefaultModel)
	api.HandleFunc("PUT /api/models/{id}", s.putModel)
	api.HandleFunc("DELETE /api/models/{id}", s.deleteModel)
	api.HandleFunc("POST /api/models/probe", s.probeModels)
	api.HandleFunc("POST /api/models/test", s.testModel)
	api.HandleFunc("POST /api/models/{id}/pull", s.pullModel)
}

// connView is a connection as the Models page sees it: never its key.
type connView struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Base     string   `json:"base"`
	Models   []string `json:"models"`
	HasKey   bool     `json:"hasKey"`
	KeyHint  string   `json:"keyHint,omitempty"` // its last four characters
	Local    bool     `json:"local"`
	Own      bool     `json:"ownNetwork"`
	FromFile bool     `json:"fromFile"`
}

func viewConn(c ModelConn) connView {
	v := connView{ID: c.ID, Name: c.Name, Kind: c.Kind, Base: c.Base, Models: c.Models, HasKey: c.Key != "", Local: c.Local(), Own: c.OwnNetwork, FromFile: c.FromFile}
	if v.Models == nil {
		v.Models = []string{}
	}
	if len(c.Key) >= 12 {
		v.KeyHint = c.Key[len(c.Key)-4:]
	}
	return v
}

func (s *Server) getModels(w http.ResponseWriter, _ *http.Request) {
	conns := []connView{}
	for _, c := range s.modelConns() {
		conns = append(conns, viewConn(c))
	}
	def, _ := s.defaultModel()
	writeJSON(w, map[string]any{"kinds": modelKinds, "connections": conns, "default": def,
		"budget": map[string]int{"used": s.store.AssistantUsage(0), "limit": s.cfg.AssistantDailyTokens}})
}

func readConn(w http.ResponseWriter, r *http.Request) (ModelConn, bool) {
	var c ModelConn
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&c); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return c, false
	}
	if err := c.clean(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return c, false
	}
	return c, true
}

func (s *Server) postModel(w http.ResponseWriter, r *http.Request) {
	c, ok := readConn(w, r)
	if !ok {
		return
	}
	if k, _ := kindOf(c.Kind); k.Key && c.Key == "" {
		http.Error(w, k.Label+" needs a key", http.StatusBadRequest)
		return
	}
	c.ID, c.Added = newModelID(), time.Now()
	s.startAssistantLow() // the first model: log lines stay a choice
	err := s.models.change(func(d *modelDoc) error {
		if len(d.Conns) >= maxConns {
			return errors.New("that is as many connections as the panel keeps: remove one first")
		}
		d.Conns = append(d.Conns, c)
		return nil
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.record(AuditEntry{Who: userOf(r), What: "Added the model connection " + c.Name + " (" + c.Base + ")" + via(r.Context())})
	writeJSONStatus(w, http.StatusCreated, viewConn(c))
}

func (s *Server) putModel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == envConn {
		http.Error(w, "this one is set in gateway.env: change it there and restart the gateway", http.StatusConflict)
		return
	}
	c, ok := readConn(w, r)
	if !ok {
		return
	}
	var saved ModelConn
	err := s.models.change(func(d *modelDoc) error {
		i := slices.IndexFunc(d.Conns, func(x ModelConn) bool { return x.ID == id })
		if i < 0 {
			return errNoModel
		}
		old := d.Conns[i]
		c.ID, c.Added = old.ID, old.Added
		if c.Key == "" && c.Base == old.Base {
			c.Key = old.Key // an empty box keeps the key, but never for a new address
		}
		if k, _ := kindOf(c.Kind); k.Key && c.Key == "" {
			return errors.New(k.Label + " needs a key: the address changed, so type it again")
		}
		d.Conns[i], saved = c, c
		return nil
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.record(AuditEntry{Who: userOf(r), What: "Changed the model connection " + saved.Name + via(r.Context())})
	writeJSON(w, viewConn(saved))
}

func (s *Server) deleteModel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == envConn {
		http.Error(w, "this one is set in gateway.env: remove it there and restart the gateway", http.StatusConflict)
		return
	}
	var name string
	err := s.models.change(func(d *modelDoc) error {
		i := slices.IndexFunc(d.Conns, func(x ModelConn) bool { return x.ID == id })
		if i < 0 {
			return errNoModel
		}
		name = d.Conns[i].Name
		d.Conns = slices.Delete(d.Conns, i, i+1)
		return nil
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	s.record(AuditEntry{Who: userOf(r), What: "Removed the model connection " + name + via(r.Context())})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) putDefaultModel(w http.ResponseWriter, r *http.Request) {
	var ref ModelRef
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&ref); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	if _, _, err := s.clientFor(ref); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.models.change(func(d *modelDoc) error { d.Default = ref; return nil }); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.record(AuditEntry{Who: userOf(r), What: "Made " + ref.Model + " the model the panel uses first" + via(r.Context())})
	w.WriteHeader(http.StatusNoContent)
}

// why puts a failed call to a model server in plain words. The answer's
// body is never shown: the address is whatever the owner typed.
func why(err error) string {
	var api *assistant.APIError
	switch {
	case errors.As(err, &api) && (api.Status == http.StatusUnauthorized || api.Status == http.StatusForbidden):
		return "it refused the key"
	case errors.As(err, &api) && api.Status == http.StatusNotFound:
		return "something answered, but not a model server at this address (404). Most addresses end in /v1"
	case errors.As(err, &api) && api.Status == http.StatusTooManyRequests:
		return "it says too many requests, or the account has no credit left (429)"
	case errors.As(err, &api):
		return "it answered with an error (" + http.StatusText(api.Status) + ")"
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, assistant.ErrSilent):
		return "it didn't answer in time"
	case errors.Is(err, context.Canceled):
		return "stopped"
	}
	msg := err.Error()
	if i := strings.LastIndex(msg, ": "); i >= 0 && strings.Contains(msg, "dial tcp") {
		return "nothing answered there (" + msg[i+2:] + ")"
	}
	return msg
}
