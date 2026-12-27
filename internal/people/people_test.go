package people

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func load(t *testing.T, logins ...string) *Store {
	t.Helper()
	return Load(filepath.Join(t.TempDir(), "people.json"), box, logins, false)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestLoginsBecomeOwners(t *testing.T) {
	file := filepath.Join(t.TempDir(), "people.json")
	st := Load(file, box, []string{"ana@example.com"}, false)
	if a, ok := st.ByLogin("ana@example.com"); !ok || !a.Owner() || a.ID != "ana@example.com" {
		t.Fatalf("%+v %v", a, ok)
	}
	if fi, err := os.Stat(file); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the file: %v %v", fi, err)
	}
	must(t, st.Add(Person{ID: "bo", Role: Owner, Tailscale: "bo@example.com"}))
	must(t, st.Remove("ana@example.com"))

	// Removed in the panel: a restart doesn't bring them back.
	st = Load(file, box, []string{"ana@example.com"}, false)
	if _, ok := st.ByLogin("ana@example.com"); ok {
		t.Error("a removed login came back")
	}
	// Taken out of the settings and put back, by root: an owner again.
	Load(file, box, nil, false)
	st = Load(file, box, []string{"ana@example.com"}, false)
	if a, _ := st.ByLogin("ana@example.com"); !a.Owner() {
		t.Error("putting a login back doesn't rescue")
	}
	// Taken out: they can't come in, as before there were accounts.
	st = Load(file, box, nil, false)
	if _, ok := st.ByLogin("ana@example.com"); ok {
		t.Error("a login taken out of the settings still works")
	}
	if p, _ := st.Get("bo"); p.Tailscale == "" {
		t.Error("someone added in the panel lost their login")
	}
	// The same rescue for someone who was switched off and demoted.
	must(t, st.Update("bo", func(p *Person) error { p.Name = "Bo"; return nil }))
	must(t, st.Add(Person{ID: "cy", Role: Owner, Tailscale: "cy@example.com"}))
	must(t, st.Update("bo", func(p *Person) error { p.Off, p.Role = true, Viewer; return nil }))
	st = Load(file, box, []string{"bo@example.com"}, false)
	if a, ok := st.ByLogin("bo@example.com"); !ok || !a.Owner() || a.ID != "bo" {
		t.Errorf("rescue: %+v %v", a, ok)
	}
}

func TestDamagedFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "people.json")
	must(t, os.WriteFile(file, []byte("{not json"), 0o600))
	st := Load(file, box, []string{"ana@example.com"}, false)
	if st.Broken() == nil {
		t.Fatal("no complaint")
	}
	if a, ok := st.ByLogin("ana@example.com"); !ok || !a.Owner() {
		t.Error("the settings' own login is shut out")
	}
	if st.Add(Person{ID: "bo", Role: Viewer}) == nil {
		t.Error("changed a file it couldn't read")
	}
	if b, _ := os.ReadFile(file); string(b) != "{not json" {
		t.Error("the damaged file was written over")
	}
}

func TestLastOwner(t *testing.T) {
	st := load(t, "ana@example.com")
	id := "ana@example.com"
	for name, f := range map[string]func() error{
		"remove":    func() error { return st.Remove(id) },
		"demote":    func() error { return st.Update(id, func(p *Person) error { p.Role = Admin; return nil }) },
		"off":       func() error { return st.Update(id, func(p *Person) error { p.Off = true; return nil }) },
		"no way in": func() error { return st.Update(id, func(p *Person) error { p.Tailscale = ""; return nil }) },
	} {
		if err := f(); !errors.Is(err, ErrLastOwner) {
			t.Errorf("%s: %v", name, err)
		}
	}
	st.WayIn = func(p Person, r Rules) bool { return p.Tailscale != "" && r.Tailscale }
	r := st.Rules()
	r.Tailscale = false
	if err := st.SetRules(r); !errors.Is(err, ErrLastOwner) {
		t.Errorf("rules: %v", err)
	}
	st.SharedOn = func(string) bool { return true }
	must(t, st.SetRules(r)) // the shared password still opens it
}

func TestAccessLevels(t *testing.T) {
	st := load(t, "ana@example.com")
	must(t, st.Add(Person{ID: "sam", Role: Member, Perms: Perms{Server: None, Apps: All}}))
	a, _ := st.Access("sam")
	if a.At(Server, Look) || !a.At(Apps, All) || !a.At(Code, Own) || a.At(Code, All) || a.At(Terminal, Allowed) || a.Owner() {
		t.Errorf("%+v", a)
	}
	if a.At("people", All) || a.At(Apps, "everything") || a.At(Apps, None) || (Access{}).At(Apps, Open) {
		t.Error("something unknown is reached")
	}
	must(t, st.SetStarts(map[string]Perms{Member: {Code: Look, Files: Own}, Owner: {Code: None}}))
	if a, _ := st.Access("sam"); a.At(Code, Own) || !a.At(Apps, All) {
		t.Errorf("after the role changed: %+v", a)
	}
	if a, _ := st.ByLogin("ana@example.com"); !a.At(Code, All) {
		t.Error("an owner lost something")
	}
	end := time.Now().Add(-time.Minute)
	must(t, st.Update("sam", func(p *Person) error { p.Ends = &end; return nil }))
	if _, ok := st.Access("sam"); ok {
		t.Error("an account that ended still works")
	}
}

func TestFolders(t *testing.T) {
	a := Access{Role: Member, Perms: Perms{Files: Own}, Folders: []Folder{{"/mnt/media", false}, {"/srv/sam", true}, {"/srv/sam/keep", false}}}
	for p, want := range map[string][2]bool{
		"/mnt/media": {true, false}, "/mnt/media/a/b": {true, false}, "/mnt/mediaX": {false, false}, "/mnt": {false, false},
		"/srv/sam": {true, false}, "/srv/sam/x": {true, true}, "/srv/sam/keep": {true, false}, "/srv/sam/keep/x": {true, false},
		"/srv": {false, false}, "/srv/sam/../x": {false, false}, "/srv/sam/": {false, false}, "/": {false, false}, "": {false, false},
	} {
		if got := [2]bool{a.MayRead(p), a.MayChange(p)}; got != want {
			t.Errorf("%s: %v, want %v", p, got, want)
		}
	}
	look := Access{Role: Member, Perms: Perms{Files: Look}}
	if !look.MayList("/mnt") || look.MayRead("/mnt/x") || look.MayChange("/mnt/x") {
		t.Error("look opens or changes")
	}
}

func TestChecks(t *testing.T) {
	st := load(t, "ana@example.com")
	for name, p := range map[string]Person{
		"upper case": {ID: "Sam", Role: Viewer}, "an address": {ID: "sam@example.com", Role: Viewer}, "path": {ID: "../x", Role: Viewer},
		"no role": {ID: "sam"}, "made-up level": {ID: "sam", Role: Viewer, Perms: Perms{Apps: "root"}}, "made-up area": {ID: "sam", Role: Viewer, Perms: Perms{"x": All}},
		"relative folder": {ID: "sam", Role: Viewer, Folders: []Folder{{"mnt", true}}}, "climbing folder": {ID: "sam", Role: Viewer, Folders: []Folder{{"/mnt/../etc", true}}},
		"everything folder": {ID: "sam", Role: Viewer, Folders: []Folder{{"/", true}}}, "taken login": {ID: "sam", Role: Viewer, Tailscale: "ana@example.com"},
		"two lines": {ID: "sam", Name: "a\nb", Role: Viewer}, "owner with less": {ID: "sam", Role: Owner, Perms: Perms{Apps: None}},
	} {
		if st.Add(p) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	must(t, st.Add(Person{ID: "sam", Role: Viewer}))
	if st.Add(Person{ID: "sam", Role: Viewer}) == nil || st.Update("sam", func(p *Person) error { p.ID = "x"; return nil }) == nil {
		t.Error("a name was taken twice or changed")
	}
	if len(st.People()) != 2 {
		t.Error("a refused change was kept")
	}
}

func TestRequests(t *testing.T) {
	st := load(t, "ana@example.com")
	if added, err := st.Ask("zoe@example.com", "Zoe"); !added || err != nil {
		t.Fatal(added, err)
	}
	if added, _ := st.Ask("zoe@example.com", "Zoe"); added || len(st.Requests()) != 1 {
		t.Error("asked twice")
	}
	must(t, st.Add(Person{ID: "zoe", Role: Viewer, Tailscale: "zoe@example.com"}))
	if len(st.Requests()) != 0 {
		t.Error("the request outlived the account")
	}
	r := st.Rules()
	r.AskNew = false
	must(t, st.SetRules(r))
	if added, _ := st.Ask("yan@example.com", ""); added {
		t.Error("asking is off")
	}
}

func TestRepoOwners(t *testing.T) {
	st := load(t, "ana@example.com")
	must(t, st.Add(Person{ID: "sam", Role: Member}))
	must(t, st.MadeRepo("sam", "notes"))
	must(t, st.RenamedRepo("notes", "diary"))
	if st.RepoOf("diary") != "sam" || st.RepoOf("notes") != "" {
		t.Error("rename lost the maker")
	}
	must(t, st.Remove("sam"))
	must(t, st.Add(Person{ID: "sam", Role: Member}))
	if st.RepoOf("diary") != "" {
		t.Error("a new sam has the old one's repository")
	}
}

// The RFC 6238 test vectors, cut to 6 digits.
func TestCodes(t *testing.T) {
	secret := b32.EncodeToString([]byte("12345678901234567890"))
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 20000000000: "353130"} {
		if got := codeAt(secret, at/step); got != want {
			t.Errorf("at %d: %s, want %s", at, got, want)
		}
		if n := CheckCode(secret, want[:3]+" "+want[3:], 0, time.Unix(at+step, 0)); n != at/step {
			t.Errorf("a step late: %d", n)
		}
		if CheckCode(secret, want, at/step, time.Unix(at, 0)) != 0 || CheckCode(secret, want, 0, time.Unix(at+3*step, 0)) != 0 {
			t.Error("a code worked twice, or late")
		}
	}
	if CheckCode("not base32!", "", 0, time.Now()) != 0 || codeAt("", 0) != "" || codeAt(b32.EncodeToString(make([]byte, leastSecret-1)), 0) != "" {
		t.Error("a bad secret passes")
	}
}

func TestRecoveryCodes(t *testing.T) {
	st := load(t, "ana@example.com")
	codes, hashes := NewRecoveryCodes()
	if len(codes) != RecoveryCodes || len(codes[0]) != 14 || slices.Contains(hashes, codes[0]) {
		t.Fatal(codes)
	}
	must(t, st.Update("ana@example.com", func(p *Person) error {
		p.TOTP = &TOTP{Secret: NewSecret(), Recovery: hashes}
		return nil
	}))
	for _, x := range []struct {
		code string
		want bool
	}{{codes[2], true}, {codes[2], false}, {" " + codes[3] + " ", true}, {"", false}, {"aaaa-aaaa-aaaa", false}} {
		if ok, err := st.UseCode("ana@example.com", x.code); ok != x.want || err != nil {
			t.Errorf("%q: %v %v", x.code, ok, err)
		}
	}
	if p, _ := st.Get("ana@example.com"); len(p.TOTP.Recovery) != RecoveryCodes-2 {
		t.Error("codes weren't spent")
	}
}

func TestIDFor(t *testing.T) {
	for in, want := range map[string]string{"Sam.Lee@example.com": "samlee", "9lives@x.org": "lives", "ana": "ana", "@": ""} {
		if got := IDFor(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}
