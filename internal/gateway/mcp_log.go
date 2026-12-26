package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"

	"cirrusux/internal/redact"
)

// What Activity keeps of a connected app's command: its start on one line,
// all of it in a file of its own when that isn't everything, and how it
// ended. So a long command can't push what it does out of sight.

// commandLogged is how many characters of a command Activity's line shows.
const commandLogged = 300

// noEnd is what the log says until the command ends, and goes on saying if
// the gateway stops first.
const noEnd = "no end recorded yet"

// fullCommand is a command and its input as they were sent, secrets masked.
type fullCommand struct {
	Command string `json:"command"`
	Input   string `json:"input,omitempty"`
}

// logCommand writes a command down before it runs, whatever comes of it.
// It returns the entry's id, for how it ended.
func (s *Server) logCommand(app MCPApp, account, command, stdin string) string {
	masked := redact.Secrets(command)
	line, notes := logLine(command), ""
	if n := len([]rune(strings.Join(strings.Fields(masked), " "))); n > commandLogged {
		notes += fmt.Sprintf(", the first %d of %d characters", commandLogged, n)
	}
	if stdin != "" {
		notes += fmt.Sprintf(", with %d bytes of input", len(stdin))
	}
	e := AuditEntry{ID: newID(), Who: app.Owner, Result: noEnd}
	if line != masked || stdin != "" {
		if err := writeFileJSON(s.commandFile(e.ID), fullCommand{masked, redact.Secrets(stdin)}); err != nil {
			slog.Error("an app's command wasn't saved in full", "err", err)
			notes += ", the rest couldn't be saved"
		} else {
			e.Full = true
		}
	}
	e.What = "Ran a command as " + account + strings.TrimSuffix(by(app), ")") + notes + "): " + line
	s.record(e)
	return e.ID
}

// logLine is a command as the log's line has it: no line breaks, no
// secrets, not endless.
func logLine(cmd string) string {
	r := []rune(strings.Join(strings.Fields(redact.Secrets(cmd)), " "))
	if len(r) > commandLogged {
		return string(r[:commandLogged]) + "…"
	}
	return string(r)
}

// notStarted is why a command never ran.
type notStarted struct{ error }

func (e notStarted) Unwrap() error { return e.error }

// logCommandEnd adds how a command ended to its entry.
func (s *Server) logCommandEnd(id string, app MCPApp, err error) {
	how := "exit code 0"
	var never notStarted
	switch {
	case errors.As(err, &never):
		how = "didn't start: " + never.Error()
	case errors.Is(err, context.Canceled):
		how = "the app stopped waiting; it may still be running on the server"
	case err != nil:
		how = err.Error()
	}
	how = redact.Secrets(how)
	if err := s.store.EndAudit(id, how); err != nil {
		slog.Error("audit", "err", err)
	}
	// That file only ever grows, so the end gets a line of its own there.
	s.appendChangelog(AuditEntry{Who: app.Owner, What: "The command" + by(app) + " ended: " + how})
}

var entryID = regexp.MustCompile(`^[0-9a-f]{16}$`)

func (s *Server) commandFile(id string) string {
	return filepath.Join(s.store.dir, "commands", id+".json")
}

// getFullCommand is all of a command that Activity shows the start of.
func (s *Server) getFullCommand(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var c fullCommand
	if !entryID.MatchString(id) || readFileJSON(s.commandFile(id), &c) != nil {
		http.Error(w, "that command isn't saved in full", http.StatusNotFound)
		return
	}
	writeJSON(w, c)
}

// auditEnd is a line in the audit file that adds how an earlier entry
// ended. Its empty time makes versions before this one skip the line.
type auditEnd struct {
	At     string `json:"at"`
	Ends   string `json:"ends"`
	Result string `json:"result"`
}

// EndAudit sets an entry's result once it is known.
func (s *Store) EndAudit(id, result string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	setResult(s.audit, id, result)
	return s.appendAudit(auditEnd{Ends: id, Result: result})
}

func setResult(list []AuditEntry, id, result string) {
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].ID == id {
			list[i].Result = result
			return
		}
	}
}

// auditEndOf reads a line as an auditEnd, if it is one.
func auditEndOf(line []byte) (auditEnd, bool) {
	var e auditEnd
	err := json.Unmarshal(line, &e)
	return e, err == nil && e.Ends != ""
}
