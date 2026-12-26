package githost

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

// Notes on a pull request: what was tried, what is left, why it waits.
// They are kept in its record, in the order they were written.

const (
	maxPullNote  = 8 << 10
	maxPullNotes = 100
)

// PullNote is one note.
type PullNote struct {
	ID   int       `json:"id"`
	At   time.Time `json:"at"`
	Who  string    `json:"who,omitempty"`
	Body string    `json:"body"`
}

// AddNote adds a note to a pull request, open or not.
func (h *Host) AddNote(ctx context.Context, name string, n int, who, body string) (Pull, error) {
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	switch {
	case body == "":
		return Pull{}, Errf(CodePullText, "A note needs some text")
	case len(body) > maxPullNote || !utf8.ValidString(body) || strings.ContainsRune(body, 0):
		return Pull{}, Errf(CodePullText, "A note can be up to %d KB of text", maxPullNote>>10)
	}
	unlock, err := h.lockPulls(name)
	if err != nil {
		return Pull{}, err
	}
	defer unlock()
	p, err := h.readPull(name, n)
	if err != nil {
		return p, err
	}
	if len(p.Notes) >= maxPullNotes {
		return p, Errf(CodePullText, "A pull request can have up to %d notes. Delete one first", maxPullNotes)
	}
	p.NoteSeq++
	now := h.now().UTC()
	p.Notes = append(p.Notes, PullNote{ID: p.NoteSeq, At: now, Who: who, Body: body})
	p.Updated = now
	return p, h.writePull(name, p)
}

// DeleteNote removes one note.
func (h *Host) DeleteNote(ctx context.Context, name string, n, id int) (Pull, error) {
	unlock, err := h.lockPulls(name)
	if err != nil {
		return Pull{}, err
	}
	defer unlock()
	p, err := h.readPull(name, n)
	if err != nil {
		return p, err
	}
	for i, note := range p.Notes {
		if note.ID == id {
			p.Notes = append(p.Notes[:i:i], p.Notes[i+1:]...)
			p.Updated = h.now().UTC()
			return p, h.writePull(name, p)
		}
	}
	return p, Errf(CodeNoNote, "Pull request %d has no note %d", n, id)
}
