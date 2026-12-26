package gateway

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"cirrusux/internal/assistant"
	"cirrusux/internal/fsutil"
)

// Each time the panel asks a model something, for the Logs page: which
// model, how much, how long and whether it failed. Not what was asked: the
// chat keeps its own conversations, and the Ask panel's aren't kept.

type ModelUse struct {
	At time.Time `json:"at"`
	// Via is what asked: chat, ask, digest or test.
	Via   string `json:"via"`
	Model string `json:"model"`
	Conn  string `json:"conn"`
	Local bool   `json:"local"`
	// Tokens are 0 when the provider doesn't say.
	TokensIn  int      `json:"tokensIn"`
	TokensOut int      `json:"tokensOut"`
	Ms        int64    `json:"ms"`
	Tools     []string `json:"tools,omitempty"`
	Error     string   `json:"error,omitempty"`
}

const modelUseKeep = 500

type modelUseStore struct {
	mu   sync.Mutex
	path string
	list []ModelUse // oldest first
}

func openModelUse(dir string) *modelUseStore {
	st := &modelUseStore{path: filepath.Join(dir, "model-use.json")}
	_ = readFileJSON(st.path, &st.list)
	return st
}

func (st *modelUseStore) add(u ModelUse) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.list = append(st.list, u)
	if n := len(st.list) - modelUseKeep; n > 0 {
		st.list = append([]ModelUse{}, st.list[n:]...)
	}
	if err := fsutil.WriteJSON(st.path, st.list, 0o600); err != nil {
		slog.Error("model use: save", "err", err)
	}
}

// noteModelUse writes down one question to a model, asked at began.
func (s *Server) noteModelUse(via, model string, conn ModelConn, began time.Time, reply assistant.Reply, err error) {
	u := ModelUse{At: began, Via: via, Model: reportLine(model, 160), Conn: reportLine(conn.Name, 160), Local: conn.Local(),
		TokensIn: reply.TokensIn, TokensOut: reply.TokensOut, Ms: time.Since(began).Milliseconds(), Tools: reply.Tools}
	switch {
	case errors.Is(err, context.Canceled):
		u.Error = "stopped"
	case err != nil:
		u.Error = reportLine(why(err), 300)
	}
	s.modelUse.add(u)
}

func (s *Server) getModelUse(w http.ResponseWriter, _ *http.Request) {
	s.modelUse.mu.Lock()
	list := append([]ModelUse{}, s.modelUse.list...)
	s.modelUse.mu.Unlock()
	writeJSON(w, list)
}
