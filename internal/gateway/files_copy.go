package gateway

import (
	"bufio"
	"encoding/json"
	"net/http"
	"time"

	"cirrusux/internal/files"
	"cirrusux/internal/people"
)

// Copies and moves to any disk can take hours, so they aren't actions: the
// panel's request stays open, gets a line of JSON now and then with how far
// it is, and closing it stops the copy (docs/FILES.md, "Copy and move").

// copyLine is one line of the answer. The last one has Ended or Error.
type copyLine struct {
	files.Progress
	Error string `json:"error,omitempty"`
}

func (s *Server) fileCopy(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	to, move := q.Get("to"), q.Get("move") != ""
	if files.CleanPath(to) != nil {
		http.Error(w, "That isn't a full path", http.StatusBadRequest)
		return
	}
	m := &moving{stream: true, args: map[string]string{"to": to}}
	if move {
		m.args["move"] = "1"
	}
	id, p, ok := s.startTransfer(w, r, "files_copy", m)
	if !ok {
		return
	}
	defer s.files.drop(id)
	in, code, msg := s.arrival(r, m)
	if in.body == nil {
		if code != 0 {
			http.Error(w, msg, code)
			s.recordCopy(r, p, to, move, copyLine{Error: msg})
		}
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	flush := http.NewResponseController(w)
	say := func(l copyLine) error {
		if err := json.NewEncoder(w).Encode(l); err != nil {
			return err
		}
		return flush.Flush()
	}
	var last files.Progress
	lines := bufio.NewScanner(in.body)
	for lines.Scan() {
		if json.Unmarshal(lines.Bytes(), &last) != nil {
			break
		}
		// The end is told once the agent has said how it went.
		if last.Ended {
			continue
		}
		if r.Context().Err() != nil || say(copyLine{Progress: last}) != nil {
			break
		}
	}
	close(in.done)
	end := copyLine{Progress: last}
	if !last.Ended {
		// Stopped, or it failed: the server tidies up and says what it was.
		end.Error = "It was stopped"
		select {
		case msg := <-m.result:
			if msg != "" && r.Context().Err() == nil {
				end.Error = sentence(msg)
			}
		case <-time.After(agentWait):
		}
	}
	s.recordCopy(r, p, to, move, end)
	_ = say(end)
}

func (s *Server) recordCopy(r *http.Request, from, to string, move bool, end copyLine) {
	what, undo := "Copied ", &ActionReq{Action: "files_delete", Args: map[string]string{"file": to}}
	undoes := "Delete " + to
	if move {
		what, undo, undoes = "Moved ", nil, ""
		if end.Renamed {
			undo = &ActionReq{Action: "files_move", Args: map[string]string{"file": to, "to": from}}
			undoes = "Move " + to + " back to " + from
		}
	}
	e := AuditEntry{Who: userOf(r), What: what + from + " to " + to + via(r.Context()), Area: people.Files, Result: end.Error, Undo: undoes, UndoAction: undo}
	switch {
	case end.Error != "":
		e.What += " (failed)"
		e.Undo, e.UndoAction = "", nil
	case end.Left > 0:
		e.What += " (what changed meanwhile is still in the old place)"
	}
	s.record(e)
}
