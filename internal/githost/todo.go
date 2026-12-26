package githost

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"cirrusux/internal/fsutil"
)

// A repository's to-do list: short lines of what is left to do, ticked
// off when done. It sits in the repository's folder, so it follows a
// rename, a delete, a restore and a backup.

const (
	todoFile    = "cirrus-todo.json"
	maxTodoText = 500
	maxTodos    = 500
)

// Todo is one line of the list.
type Todo struct {
	ID      int        `json:"id"`
	Text    string     `json:"text"`
	Done    bool       `json:"done"`
	Created time.Time  `json:"created"`
	Closed  *time.Time `json:"closed,omitempty"`
}

type todoList struct {
	Seq  int    `json:"seq"`
	List []Todo `json:"list"`
}

func errTodoRecords(name string, err error) error {
	slog.Error("git: to-do list", "code", CodeTodoRecords, "repo", name, "err", err)
	return Errf(CodeTodoRecords, "The to-do list of %s couldn't be read or saved", name)
}

func (h *Host) readTodos(name string) (todoList, error) {
	var l todoList
	raw, err := os.ReadFile(filepath.Join(h.path(name), todoFile))
	if errors.Is(err, fs.ErrNotExist) {
		return l, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &l)
	}
	if err != nil {
		return l, errTodoRecords(name, err)
	}
	return l, nil
}

// changeTodos reads the list, lets change alter it, and saves it.
func (h *Host) changeTodos(name string, change func(*todoList) error) ([]Todo, error) {
	if err := h.need(name); err != nil {
		return nil, err
	}
	shared, err := h.LockPush(name) // not while it is renamed or deleted
	if err != nil {
		return nil, Errf(CodeRepoBusy, "Another change to %s is still running", name)
	}
	defer shared()
	own := h.rw("todo:" + name)
	own.Lock()
	defer own.Unlock()
	l, err := h.readTodos(name)
	if err != nil {
		return nil, err
	}
	if err := change(&l); err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(l, "", " ")
	if err == nil {
		err = fsutil.WriteFile(filepath.Join(h.path(name), todoFile), raw, 0o600)
	}
	if err != nil {
		return nil, errTodoRecords(name, err)
	}
	return orderTodos(l.List), nil
}

// orderTodos puts what is left first, newest on top, then what is done,
// the latest done on top.
func orderTodos(list []Todo) []Todo {
	out := make([]Todo, 0, len(list))
	for i := len(list) - 1; i >= 0; i-- {
		if !list[i].Done {
			out = append(out, list[i])
		}
	}
	n := len(out)
	for _, t := range list {
		if t.Done {
			out = append(out, t)
		}
	}
	done := out[n:]
	for i := 1; i < len(done); i++ { // few, and nearly in order
		for j := i; j > 0 && done[j].Closed != nil && (done[j-1].Closed == nil || done[j].Closed.After(*done[j-1].Closed)); j-- {
			done[j], done[j-1] = done[j-1], done[j]
		}
	}
	return out
}

func todoText(text string) (string, error) {
	text = strings.Join(strings.Fields(text), " ")
	switch {
	case text == "":
		return "", Errf(CodeTodoText, "Write what there is to do")
	case utf8.RuneCountInString(text) > maxTodoText || !utf8.ValidString(text):
		return "", Errf(CodeTodoText, "A to-do can be up to %d characters", maxTodoText)
	}
	return text, nil
}

// Todos lists a repository's to-dos.
func (h *Host) Todos(name string) ([]Todo, error) {
	if err := h.need(name); err != nil {
		return nil, err
	}
	l, err := h.readTodos(name)
	return orderTodos(l.List), err
}

// AddTodo adds a line.
func (h *Host) AddTodo(name, text string) ([]Todo, error) {
	text, err := todoText(text)
	if err != nil {
		return nil, err
	}
	return h.changeTodos(name, func(l *todoList) error {
		if len(l.List) >= maxTodos {
			return Errf(CodeTodoText, "A list can have up to %d to-dos. Delete some that are done first", maxTodos)
		}
		l.Seq++
		l.List = append(l.List, Todo{ID: l.Seq, Text: text, Created: h.now().UTC()})
		return nil
	})
}

// SetTodo changes a line's words, ticks it, or both. A nil is left alone.
func (h *Host) SetTodo(name string, id int, text *string, done *bool) ([]Todo, error) {
	if text != nil {
		t, err := todoText(*text)
		if err != nil {
			return nil, err
		}
		text = &t
	}
	return h.changeTodos(name, func(l *todoList) error {
		for i := range l.List {
			t := &l.List[i]
			if t.ID != id {
				continue
			}
			if text != nil {
				t.Text = *text
			}
			if done != nil && *done != t.Done {
				t.Done, t.Closed = *done, nil
				if *done {
					now := h.now().UTC()
					t.Closed = &now
				}
			}
			return nil
		}
		return Errf(CodeNoTodo, "There's no to-do %d in %s", id, name)
	})
}

// DeleteTodo removes a line, or with id 0 every line that is done.
func (h *Host) DeleteTodo(name string, id int) ([]Todo, error) {
	return h.changeTodos(name, func(l *todoList) error {
		kept := l.List[:0]
		for _, t := range l.List {
			if t.ID != id && !(id == 0 && t.Done) {
				kept = append(kept, t)
			}
		}
		if id != 0 && len(kept) == len(l.List) {
			return Errf(CodeNoTodo, "There's no to-do %d in %s", id, name)
		}
		l.List = kept
		return nil
	})
}
