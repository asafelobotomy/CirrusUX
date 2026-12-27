package people

import (
	"errors"
	"path/filepath"
	"testing"

	"cirrusux/internal/fsutil"
)

func TestOnePerson(t *testing.T) {
	file := filepath.Join(t.TempDir(), "people.json")
	st := Load(file, box, nil, true)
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

// Only the first login in the settings opens the panel. The rest are kept
// out, whatever an earlier version made of them.
func TestOnlyTheFirstLogin(t *testing.T) {
	const ana, bo = "ana@example.com", "bo@example.com"
	in := func(st *Store, login string) bool { _, ok := st.ByLogin(login); return ok }
	only := func(st *Store, who, not string) {
		t.Helper()
		if !in(st, who) || in(st, not) {
			t.Errorf("%s: %v, %s: %v", who, in(st, who), not, in(st, not))
		}
	}
	file := filepath.Join(t.TempDir(), "people.json")
	only(Load(file, box, []string{ana, bo}, true), ana, bo)
	only(Load(file, box, []string{ana, bo}, true), ana, bo)
	// Root puts another first: that one is the owner now.
	only(Load(file, box, []string{bo, ana}, true), bo, ana)

	// From 0.14.0, which let both in as owners.
	file = filepath.Join(t.TempDir(), "people.json")
	old := Load(file, box, []string{ana, bo}, false)
	must(t, old.Update(bo, func(p *Person) error { p.Password = "x"; return nil }))
	st := Load(file, box, []string{ana, bo}, true)
	only(st, ana, bo)
	if _, ok := st.Access(bo); ok {
		t.Error("the second account still has access, so its password and tokens work")
	}
	if err := st.Remove(ana); !errors.Is(err, errOwnerFirst) {
		t.Errorf("removing the owner would have let the other in: %v", err)
	}
	must(t, st.Remove(bo))
	if err := st.Remove(ana); !errors.Is(err, ErrLastOwner) {
		t.Errorf("the last one was removed: %v", err)
	}
	only(Load(file, box, []string{ana, bo}, true), ana, bo)

	// There the first one had been removed in the panel: it stays out.
	file = filepath.Join(t.TempDir(), "people.json")
	must(t, Load(file, box, []string{ana, bo}, false).Remove(ana))
	only(Load(file, box, []string{ana, bo}, true), bo, ana)
	only(Load(file, box, []string{ana, bo}, true), bo, ana)
}

// The owner made an account with the home network password, and joined
// Tailscale later: one person, so one account.
func TestLoginJoinsTheAccount(t *testing.T) {
	for _, written := range []bool{true, false} { // 0.14.0 didn't write the owner down
		file := filepath.Join(t.TempDir(), "people.json")
		st := Load(file, box, nil, true)
		must(t, st.AddFirst(Person{ID: "ana", Role: Owner, Password: "x"}))
		if !written {
			st.d.Owner = ""
			must(t, fsutil.WriteJSON(file, st.d, 0o600))
		}
		st = Load(file, box, []string{"ana@example.com"}, true)
		if a, ok := st.ByLogin("ana@example.com"); !ok || a.ID != "ana" || len(st.People()) != 1 {
			t.Errorf("%+v %v, %d accounts", a, ok, len(st.People()))
		}
		// Another login in its place is someone root names: only they get in.
		st = Load(file, box, []string{"kim@example.com"}, true)
		if a, ok := st.ByLogin("kim@example.com"); !ok || a.ID == "ana" {
			t.Errorf("%+v %v", a, ok)
		}
		if _, ok := st.Access("ana"); ok {
			t.Error("the one before still has access")
		}
	}
}

func TestLoginTakenOutAndPutBack(t *testing.T) {
	file := filepath.Join(t.TempDir(), "people.json")
	Load(file, box, []string{"ana@example.com"}, true)
	if _, ok := Load(file, box, nil, true).ByLogin("ana@example.com"); ok {
		t.Error("a login taken out of the settings still works")
	}
	st := Load(file, box, []string{"ana@example.com"}, true)
	if a, ok := st.ByLogin("ana@example.com"); !ok || a.ID != "ana@example.com" || len(st.People()) != 1 {
		t.Errorf("%+v %v", a, ok)
	}
}
