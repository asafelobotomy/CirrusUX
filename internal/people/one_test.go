package people

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestOnePerson(t *testing.T) {
	file := filepath.Join(t.TempDir(), "people.json")
	st := Load(file, nil)
	st.One = true
	if err := st.Add(Person{ID: "sam", Role: Member, Password: "x"}); !errors.Is(err, ErrOne) {
		t.Errorf("a member as the first: %v", err)
	}
	must(t, st.AddFirst(Person{ID: "ana", Role: Owner, Password: "x"}))
	if a, ok := st.Access("ana"); !ok || !a.Owner() {
		t.Fatal("the owner isn't let in")
	}
	if err := st.AddFirst(Person{ID: "bo", Role: Owner, Password: "x"}); err == nil {
		t.Error("a second first account")
	}
	for _, role := range Roles {
		if err := st.Add(Person{ID: "bo", Role: role, Password: "x"}); !errors.Is(err, ErrOne) {
			t.Errorf("a second person, %s: %v", role, err)
		}
	}
	if err := st.Update("ana", func(p *Person) error { p.Role = Admin; return nil }); !errors.Is(err, ErrOne) {
		t.Errorf("another role: %v", err)
	}
	must(t, st.Update("ana", func(p *Person) error { p.Tailscale = "ana@example.com"; return nil }))
	if a, ok := st.ByLogin("ana@example.com"); !ok || a.ID != "ana" {
		t.Error("the owner's own login doesn't open the panel")
	}
	if added, err := st.Ask("kim@example.com", "Kim"); added || err != nil || len(st.Requests()) != 0 {
		t.Errorf("a request was kept: %v %v", added, err)
	}

	// An account someone had before is kept in the file and not let in.
	st.One = false
	must(t, st.Add(Person{ID: "sam", Role: Admin, Tailscale: "sam@example.com"}))
	st.One = true
	if _, ok := st.ByLogin("sam@example.com"); ok {
		t.Error("an admin got in")
	}
	if _, ok := st.Access("sam"); ok {
		t.Error("an admin has access")
	}
}

// Several logins in the settings: none is shut out by upgrading, and the
// owner can remove the others for good.
func TestOnePersonWithSeveralLogins(t *testing.T) {
	file := filepath.Join(t.TempDir(), "people.json")
	logins := []string{"ana@example.com", "bo@example.com"}
	st := Load(file, logins)
	st.One = true
	for _, l := range logins {
		if a, ok := st.ByLogin(l); !ok || !a.Owner() {
			t.Errorf("%s was shut out", l)
		}
	}
	must(t, st.Remove("ana@example.com"))
	st = Load(file, logins)
	st.One = true
	if _, ok := st.ByLogin("ana@example.com"); ok {
		t.Error("a removed login came back")
	}
	if err := st.Remove("bo@example.com"); !errors.Is(err, ErrLastOwner) {
		t.Errorf("the last one was removed: %v", err)
	}
}
