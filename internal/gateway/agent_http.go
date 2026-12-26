package gateway

import (
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"cirrusux/internal/snapshot"
)

// ---- agent ----

// agentOnly requires the agent's token on /agent/ endpoints.
func (s *Server) agentOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.cfg.AgentToken)) != 1 {
			s.refused("Refused a wrong agent token from " + remoteAddr(r).String())
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *Server) agentSnapshot(w http.ResponseWriter, r *http.Request) {
	var snap snapshot.Snapshot
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&snap); err != nil || snap.TakenAt.IsZero() {
		http.Error(w, "bad snapshot", http.StatusBadRequest)
		return
	}
	// Trust the gateway's clock over the agent's for freshness.
	if d := time.Since(snap.TakenAt); d < -time.Minute || d > time.Minute {
		slog.Warn("agent clock differs", "by", d.Round(time.Second))
		snap.TakenAt = time.Now()
	}
	s.noteNetReverted(&snap)
	if err := s.store.SaveSnapshot(snap); err != nil {
		slog.Error("save snapshot", "err", err)
		http.Error(w, "store failed", http.StatusInternalServerError)
		return
	}
	s.alertsFrom(&snap)
	s.usage.add(&snap)
	s.noteEnds(&snap)
	s.dispatchBuilds()
	w.WriteHeader(http.StatusNoContent)
}
