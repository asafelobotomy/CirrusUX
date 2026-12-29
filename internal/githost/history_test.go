package githost

import "testing"

func TestHistoryAndLastChanges(t *testing.T) {
	h := newHost(t)
	mustCreate(t, h, "notes")
	commitFiles(t, h, "notes", map[string]string{"README.md": "hello"}, "First")
	commitFiles(t, h, "notes", map[string]string{"é docs/a.md": "a", "é docs/b/c.md": "c"}, "Second")
	commitFiles(t, h, "notes", map[string]string{"new.txt": "n"}, "Third")
	got, err := h.History(t.Context(), "notes")
	if err != nil || len(got.Commits) != 3 || len(got.Recent) != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	if got.Commits[0].Email != "test@example.com" || got.Recent[0].Subject != "Third" || got.Recent[0].Ref != "main" {
		t.Errorf("newest: %+v %+v", got.Commits[0], got.Recent[0])
	}
	last, err := h.LastChanges(t.Context(), "notes", "main", "")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"README.md": "First", "é docs": "Second", "new.txt": "Third"} {
		if last[name].Subject != want {
			t.Errorf("%s was last changed by %q, want %q", name, last[name].Subject, want)
		}
	}
	if last, err = h.LastChanges(t.Context(), "notes", "main", "é docs"); err != nil || last["a.md"].Subject != "Second" {
		t.Errorf("in a folder: %+v %v", last, err)
	}
	// A push shows at once, though the answer is kept.
	commitFiles(t, h, "notes", map[string]string{"more.txt": "m"}, "Fourth")
	if got, _ = h.History(t.Context(), "notes"); len(got.Commits) != 4 {
		t.Errorf("after a push: %d commits", len(got.Commits))
	}
	// A commit the default branch holds is listed under it, not under a
	// branch cut from it later.
	if _, err := h.CreateBranch(t.Context(), "notes", "side/x", "main"); err != nil {
		t.Fatal(err)
	}
	commitOn(t, h, "notes", "side/x", map[string]string{"side.txt": "s"}, "On the side")
	got, _ = h.History(t.Context(), "notes")
	for _, c := range got.Recent {
		if want := map[bool]string{true: "side/x", false: "main"}[c.Subject == "On the side"]; c.Ref != want {
			t.Errorf("%q is listed under %s, want %s", c.Subject, c.Ref, want)
		}
	}
	mustCreate(t, h, "empty")
	if got, err = h.History(t.Context(), "empty"); err != nil || len(got.Commits) != 0 {
		t.Errorf("empty: %+v %v", got, err)
	}
	if last, err = h.LastChanges(t.Context(), "empty", "", ""); err != nil || len(last) != 0 {
		t.Errorf("empty: %+v %v", last, err)
	}
}
