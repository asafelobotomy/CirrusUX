package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/assistant"
)

// Finding and trying a model server, and Ollama's downloads. Only an owner
// can have the gateway call an address, and all they learn of what is
// there is whether it answered as a model server and which models it has.

// found is a model server that answered a probe.
type found struct {
	Kind   string `json:"kind"`
	Base   string `json:"base"`
	Where  string `json:"where"` // this machine's name
	Models int    `json:"models"`
}

// probeModels looks at the usual ports on the gateway's own machine and,
// in a split setup, on the server.
func (s *Server) probeModels(w http.ResponseWriter, r *http.Request) {
	hosts := map[string]string{"127.0.0.1": s.cfg.GatewayName}
	if s.cfg.Split() && s.cfg.ServerHost != "" && s.power.View(time.Now(), s.store.Snapshot()).State == "awake" {
		hosts[s.cfg.ServerHost] = s.serverName()
	}
	if !s.cfg.Split() {
		hosts["127.0.0.1"] = s.serverName()
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		out = []found{}
	)
	for host, name := range hosts {
		for _, k := range modelKinds {
			if !k.Local {
				continue
			}
			base := strings.Replace(k.Base, "127.0.0.1", host, 1)
			wg.Add(1)
			go func() {
				defer wg.Done()
				c := &assistant.Client{Base: base, HTTP: s.modelHTTP}
				n := 0
				if k.ID == "ollama" {
					// Ollama's own list: LM Studio and others don't have it.
					list, err := c.OllamaModels(ctx)
					if err != nil {
						return
					}
					n = len(list)
				} else {
					list, err := c.Models(ctx)
					if err != nil {
						return
					}
					n = len(list)
				}
				mu.Lock()
				out = append(out, found{Kind: k.ID, Base: base, Where: name, Models: n})
				mu.Unlock()
			}()
		}
	}
	wg.Wait()
	slices.SortFunc(out, func(a, b found) int { return strings.Compare(a.Where+a.Kind, b.Where+b.Kind) })
	writeJSON(w, out)
}

// testResult is what trying a connection found, in parts so the page can
// say which of them work.
type testResult struct {
	// Models it lists; Sizes in bytes where it says (Ollama).
	Models []string         `json:"models"`
	Sizes  map[string]int64 `json:"sizes,omitempty"`
	Listed bool             `json:"listed"`
	// Answered and Tools are set when a model was tried.
	Tried    bool   `json:"tried"`
	Answered bool   `json:"answered"`
	Tools    bool   `json:"tools"`
	Local    bool   `json:"local"`
	Error    string `json:"error,omitempty"`
}

// testModel tries a connection: one that is saved (id), or one still being
// typed. With a model it also asks that model a question.
func (s *Server) testModel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID    string `json:"id"`
		Model string `json:"model"`
		ModelConn
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	conn := body.ModelConn
	conn.ID = ""
	if err := conn.clean(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if body.ID != "" {
		i := slices.IndexFunc(s.modelConns(), func(c ModelConn) bool { return c.ID == body.ID })
		if i < 0 {
			http.Error(w, errNoModel.Error(), http.StatusNotFound)
			return
		}
		saved := s.modelConns()[i]
		if conn.Key == "" && conn.Base == saved.Base {
			conn.Key = saved.Key
		}
	}
	if body.Model != "" && !modelName.MatchString(body.Model) {
		http.Error(w, "that isn't a model's name", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
	defer cancel()
	c := s.clientOf(conn, body.Model)
	res := testResult{Models: []string{}, Local: conn.Local()}

	if conn.Kind == "ollama" {
		if list, err := c.OllamaModels(ctx); err == nil {
			res.Listed, res.Sizes = true, map[string]int64{}
			for _, m := range list {
				res.Models = append(res.Models, m.Name)
				res.Sizes[m.Name] = m.Bytes
			}
		}
	}
	if !res.Listed {
		list, err := c.Models(ctx)
		if err != nil {
			res.Error = why(err)
		} else {
			res.Listed, res.Models = true, append(res.Models, list...)
		}
	}
	if body.Model != "" {
		res.Tried, res.Error = true, ""
		quiet := func(assistant.Event) {}
		began := time.Now()
		reply, err := c.Stream(ctx, "Reply with the single word OK.", []assistant.Turn{{Role: "user", Text: "Say OK."}}, nil, quiet)
		s.noteModelUse("test", c.Model, conn, began, reply, err)
		if err != nil {
			res.Error = why(err)
		} else {
			res.Answered = true
			check := assistant.Tool{Name: "check", Description: "Checks that tools work. Call it once.", Run: func(json.RawMessage) (any, error) { return "ok", nil }}
			began := time.Now()
			reply, err := c.Stream(ctx, "Call the check tool once, then reply with the single word done.", []assistant.Turn{{Role: "user", Text: "Go."}}, []assistant.Tool{check}, quiet)
			s.noteModelUse("test", c.Model, conn, began, reply, err)
			res.Tools = err == nil && slices.Contains(reply.Tools, "check")
		}
	}
	writeJSON(w, res)
}

// pullModel has an Ollama server download a model, sending its progress as
// events. Leaving the page stops it; Ollama carries on from there next time.
func (s *Server) pullModel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Model string `json:"model"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil || !modelName.MatchString(body.Model) {
		http.Error(w, "that isn't a model's name", http.StatusBadRequest)
		return
	}
	id := r.PathValue("id")
	conns := s.modelConns()
	i := slices.IndexFunc(conns, func(c ModelConn) bool { return c.ID == id })
	if i < 0 || conns[i].Kind != "ollama" {
		http.Error(w, "only an Ollama server can download a model from here", http.StatusBadRequest)
		return
	}
	conn := conns[i]
	s.record(AuditEntry{Who: userOf(r), What: "Started downloading the model " + body.Model + " to " + conn.Name + via(r.Context())})
	out := startSSE(w)
	err := s.clientOf(conn, body.Model).OllamaPull(r.Context(), body.Model, func(p assistant.PullProgress) { out.send("progress", p) })
	if err != nil {
		out.send("error", map[string]string{"error": why(err)})
		return
	}
	if !conn.FromFile {
		// A model just downloaded is one the owner wants in the chat.
		_ = s.models.change(func(d *modelDoc) error {
			for j := range d.Conns {
				if d.Conns[j].ID == id && !slices.Contains(d.Conns[j].Models, body.Model) && len(d.Conns[j].Models) < maxModelsPerConn {
					d.Conns[j].Models = append(slices.Clone(d.Conns[j].Models), body.Model)
				}
			}
			return nil
		})
	}
	s.record(AuditEntry{Who: userOf(r), What: "Downloaded the model " + body.Model + " to " + conn.Name + via(r.Context())})
	out.send("done", map[string]string{"model": body.Model})
}
