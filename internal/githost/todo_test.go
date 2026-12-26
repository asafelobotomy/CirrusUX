package githost

import (
	"strings"
	"testing"
)

func TestTodos(t *testing.T) {
	h := newHost(t)
	if err := h.Create(t.Context(), "notes", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.AddTodo("notes", "  "); codeOf(err) != CodeTodoText {
		t.Fatalf("empty text: %v", err)
	}
	if _, err := h.AddTodo("notes", strings.Repeat("x", 501)); codeOf(err) != CodeTodoText {
		t.Fatalf("long text: %v", err)
	}
	if _, err := h.AddTodo("nowhere", "x"); err == nil {
		t.Fatal("a list for no repository")
	}
	h.AddTodo("notes", "Write the  readme")
	list, err := h.AddTodo("notes", "Tag 1.0")
	if err != nil || len(list) != 2 || list[0].Text != "Tag 1.0" || list[1].Text != "Write the readme" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	yes, words := true, "Tag 1.0.0"
	list, err = h.SetTodo("notes", 2, &words, &yes)
	if err != nil || list[0].ID != 1 || !list[1].Done || list[1].Closed == nil || list[1].Text != "Tag 1.0.0" {
		t.Fatalf("ticked = %+v, %v", list, err)
	}
	if _, err := h.SetTodo("notes", 9, nil, &yes); codeOf(err) != CodeNoTodo {
		t.Fatalf("no such: %v", err)
	}
	if list, err = h.DeleteTodo("notes", 0); err != nil || len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("cleared = %+v, %v", list, err)
	}
	if _, err := h.DeleteTodo("notes", 2); codeOf(err) != CodeNoTodo {
		t.Fatalf("deleted twice: %v", err)
	}
	// The list goes where the repository goes.
	if err := h.Rename(t.Context(), "notes", "journal"); err != nil {
		t.Fatal(err)
	}
	if list, err = h.Todos("journal"); err != nil || len(list) != 1 {
		t.Fatalf("after rename = %+v, %v", list, err)
	}
	if list, _ = h.AddTodo("journal", "Next"); list[0].ID != 3 {
		t.Fatalf("numbers are used once: %+v", list)
	}
}
