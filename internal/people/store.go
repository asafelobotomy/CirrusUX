package people

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/fsutil"
)

type doc struct {
	People []Person `json:"people"`
	Rules  Rules    `json:"rules"`
	// Starts replaces what a role starts with, where an owner changed it.
	Starts map[string]Perms `json:"starts,omitempty"`
	// Imported are the CIRRUS_ALLOWED_USERS logins already made accounts,
	// so one that was removed in the panel doesn't come back.
	Imported []string `json:"imported,omitempty"`
	// SharedOff names the shared local password that was turned off. A new
	// one, set by root on the server, works again.
	SharedOff string            `json:"sharedOff,omitempty"`
	Requests  []Request         `json:"requests,omitempty"`
	Repos     map[string]string `json:"repos,omitempty"` // who made each repository
}

// Store is the accounts file. Every change is checked as a whole, written,
// and only then used.
type Store struct {
	path string
	mu   sync.Mutex
	d    doc
	// broken is why the file can't be used. Only the logins in the
	// gateway's settings get in then, and nothing is written over it.
	broken error
	// WayIn reports whether a person can sign in under these rules; the
	// gateway knows which addresses are switched on. SharedOn reports a
	// shared local password that works, which counts as an owner.
	WayIn    func(p Person, r Rules) bool
	SharedOn func(off string) bool
	Now      func() time.Time
}

const maxPeople, maxRequests = 200, 50

// ErrLastOwner is a change that would leave nobody in charge.
var ErrLastOwner = errors.New("somebody has to be able to sign in as an owner. Make another owner first, with a way to sign in that works")

var ErrNoPerson = errors.New("there's no such person")

// Load reads the accounts, and makes an owner of each login the gateway's
// settings name and the file hasn't seen: those people could do everything
// before there were accounts.
func Load(path string, logins []string) *Store {
	st := &Store{path: path, Now: time.Now, d: doc{Rules: DefaultRules},
		WayIn: func(p Person, _ Rules) bool { return p.Tailscale != "" || p.Password != "" }, SharedOn: func(string) bool { return false }}
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &st.d)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		st.broken, st.d = fmt.Errorf("the accounts file can't be read: %w", err), doc{Rules: DefaultRules}
	}
	if st.settle(logins) && st.broken == nil {
		_ = fsutil.WriteJSON(st.path, st.d, 0o600) // tried again at the next change
	}
	return st
}

// Broken is why the accounts file can't be used, or nil.
func (st *Store) Broken() error { return st.broken }

// settle brings the accounts in line with the gateway's settings.
func (st *Store) settle(logins []string) (changed bool) {
	for i := range st.d.People {
		// Taken out of the settings: that has always shut a login out.
		if p := &st.d.People[i]; p.FromConfig && !slices.Contains(logins, p.Tailscale) {
			p.Tailscale, p.FromConfig, changed = "", false, true
		}
	}
	st.d.Imported = slices.DeleteFunc(st.d.Imported, func(l string) bool {
		gone := !slices.Contains(logins, l)
		changed = changed || gone
		return gone
	})
	for _, l := range logins {
		if l == "" || slices.Contains(st.d.Imported, l) {
			continue
		}
		st.d.Imported, changed = append(st.d.Imported, l), true
		// Added to the settings, by root: whoever has the login is an owner.
		// This is also the way back in when no owner can sign in.
		i := slices.IndexFunc(st.d.People, func(p Person) bool { return p.Tailscale == l })
		if i < 0 {
			i = st.index(l)
		}
		if i >= 0 {
			p := &st.d.People[i]
			p.Tailscale, p.FromConfig, p.Off, p.Role, p.Perms, p.Ends = l, true, false, Owner, nil, nil
			continue
		}
		name, _, _ := strings.Cut(l, "@")
		p := Person{ID: l, Name: name, Role: Owner, Tailscale: l, FromConfig: true, Created: st.Now().UTC()}
		if p.check() == nil {
			st.d.People = append(st.d.People, p)
		}
	}
	return changed
}

func (st *Store) index(id string) int {
	return slices.IndexFunc(st.d.People, func(p Person) bool { return p.ID == id })
}

// change applies f to a copy, checks the whole of it, writes it and only
// then starts using it.
func (st *Store) change(f func(d *doc) error) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.broken != nil {
		return st.broken
	}
	b, err := json.Marshal(st.d)
	if err != nil {
		return err
	}
	var next doc
	if err := json.Unmarshal(b, &next); err != nil {
		return err
	}
	if err := f(&next); err != nil {
		return err
	}
	if err := st.check(&next); err != nil {
		return err
	}
	if err := fsutil.WriteJSON(st.path, next, 0o600); err != nil {
		return fmt.Errorf("couldn't save the change: %w", err)
	}
	st.d = next
	return nil
}

func (st *Store) check(d *doc) error {
	if len(d.People) > maxPeople {
		return fmt.Errorf("up to %d people", maxPeople)
	}
	seen := map[string]string{}
	for i := range d.People {
		p := &d.People[i]
		if err := p.check(); err != nil {
			return err
		}
		// One name for one person: a login can't be another's sign-in name.
		for _, n := range []string{p.ID, p.Tailscale} {
			if by, taken := seen[n]; n != "" && taken && by != p.ID {
				return fmt.Errorf("%s is already %s", n, by)
			}
			seen[n] = p.ID
		}
	}
	if err := d.Rules.check(); err != nil {
		return err
	}
	for role, p := range d.Starts {
		if role == Owner || !slices.Contains(Roles, role) {
			return errors.New("an owner always has everything")
		}
		if err := p.check(); err != nil {
			return err
		}
	}
	if st.owners(d) == 0 && st.owners(&st.d) > 0 {
		return ErrLastOwner
	}
	return nil
}

// owners counts the owners who can get in.
func (st *Store) owners(d *doc) int {
	n := 0
	for _, p := range d.People {
		if p.Role == Owner && p.Active(st.Now()) && st.WayIn(p, d.Rules) {
			n++
		}
	}
	if st.SharedOn(d.SharedOff) { // whatever the rules say: it is root's way in
		n++
	}
	return n
}

// ---- reading ----

func clone(p Person) Person {
	b, _ := json.Marshal(p)
	var out Person
	_ = json.Unmarshal(b, &out)
	return out
}

// People is everyone, in the order they were added.
func (st *Store) People() []Person {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make([]Person, len(st.d.People))
	for i, p := range st.d.People {
		out[i] = clone(p)
	}
	return out
}

func (st *Store) Get(id string) (Person, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if i := st.index(id); i >= 0 {
		return clone(st.d.People[i]), true
	}
	return Person{}, false
}

func (st *Store) Rules() Rules {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.d.Rules
}

func (st *Store) SharedOff() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.d.SharedOff
}

func (st *Store) Requests() []Request {
	st.mu.Lock()
	defer st.mu.Unlock()
	return slices.Clone(st.d.Requests)
}

// StartsWith is what a role gives before anyone changes a person's own.
func (st *Store) StartsWith() map[string]Perms {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := map[string]Perms{}
	for _, r := range Roles {
		out[r] = st.starts(r)
	}
	return out
}

func (st *Store) starts(role string) Perms {
	out := Perms{}
	for a, l := range Starts[role] {
		out[a] = l
	}
	if role != Owner {
		for a, l := range st.d.Starts[role] {
			out[a] = l
		}
	}
	return out
}

// Access is what a person may do now; ok is false when they may not be
// here at all.
func (st *Store) Access(id string) (a Access, ok bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	i := st.index(id)
	if i < 0 {
		return Access{}, false
	}
	return st.access(&st.d.People[i])
}

func (st *Store) access(p *Person) (Access, bool) {
	if !p.Active(st.Now()) {
		return Access{}, false
	}
	a := Access{ID: p.ID, Name: p.Name, Role: p.Role, Perms: st.starts(p.Role), Folders: slices.Clone(p.Folders)}
	if p.Role != Owner {
		for area, l := range p.Perms {
			a.Perms[area] = l
		}
	}
	return a, true
}

// ByLogin finds the person the front end's sign-in names.
func (st *Store) ByLogin(login string) (Access, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if login == "" || !st.d.Rules.Tailscale {
		return Access{}, false
	}
	for i := range st.d.People {
		if st.d.People[i].Tailscale == login {
			return st.access(&st.d.People[i])
		}
	}
	return Access{}, false
}

// ---- changing ----

func (st *Store) Add(p Person) error {
	return st.change(func(d *doc) error { return st.add(d, p) })
}

func (st *Store) Update(id string, f func(p *Person) error) error {
	return st.change(func(d *doc) error { return d.update(id, f) })
}

// Batch is several changes that happen together or not at all.
type Batch struct {
	Add    []Person
	Edit   map[string]func(p *Person) error
	Rules  *Rules
	Starts map[string]Perms // nil leaves them
}

func (st *Store) Apply(b Batch) error {
	return st.change(func(d *doc) error {
		if b.Rules != nil {
			d.Rules = *b.Rules
		}
		if b.Starts != nil {
			d.setStarts(b.Starts)
		}
		for id, f := range b.Edit {
			if err := d.update(id, f); err != nil {
				return err
			}
		}
		for _, p := range b.Add {
			if err := st.add(d, p); err != nil {
				return err
			}
		}
		return nil
	})
}

func (st *Store) add(d *doc, p Person) error {
	if !NewIDRe.MatchString(p.ID) {
		return errors.New("a sign-in name starts with a letter, then lower-case letters, digits and dashes, up to 32")
	}
	if slices.ContainsFunc(d.People, func(x Person) bool { return x.ID == p.ID }) {
		return fmt.Errorf("there is already someone called %s", p.ID)
	}
	p.Created = st.Now().UTC()
	d.People = append(d.People, p)
	d.Requests = slices.DeleteFunc(d.Requests, func(r Request) bool { return r.Login == p.Tailscale })
	return nil
}

func (d *doc) update(id string, f func(p *Person) error) error {
	i := slices.IndexFunc(d.People, func(p Person) bool { return p.ID == id })
	if i < 0 {
		return ErrNoPerson
	}
	login := d.People[i].Tailscale
	if err := f(&d.People[i]); err != nil {
		return err
	}
	p := &d.People[i]
	if p.ID != id {
		return errors.New("a sign-in name can't be changed")
	}
	if p.Tailscale != login {
		p.FromConfig = false
		d.Requests = slices.DeleteFunc(d.Requests, func(r Request) bool { return r.Login == p.Tailscale })
	}
	return nil
}

func (st *Store) Remove(id string) error {
	return st.change(func(d *doc) error {
		n := len(d.People)
		d.People = slices.DeleteFunc(d.People, func(p Person) bool { return p.ID == id })
		if len(d.People) == n {
			return ErrNoPerson
		}
		for repo, by := range d.Repos {
			if by == id {
				delete(d.Repos, repo) // a later person of that name gets none of it
			}
		}
		return nil
	})
}

func (st *Store) SetRules(r Rules) error {
	return st.change(func(d *doc) error { d.Rules = r; return nil })
}

// SetStarts changes what roles start with, for everyone who has them.
func (st *Store) SetStarts(m map[string]Perms) error {
	return st.change(func(d *doc) error { d.setStarts(m); return nil })
}

func (d *doc) setStarts(m map[string]Perms) {
	d.Starts = map[string]Perms{}
	for role, p := range m {
		if role == Owner {
			continue
		}
		only := Perms{}
		for a, l := range p {
			if Starts[role][a] != l {
				only[a] = l
			}
		}
		if len(only) > 0 {
			d.Starts[role] = only
		}
	}
}

func (st *Store) SetSharedOff(tag string) error {
	return st.change(func(d *doc) error { d.SharedOff = tag; return nil })
}

// Ask notes that someone unknown opened the panel. It reports whether they
// are new to the list.
func (st *Store) Ask(login, name string) (added bool, err error) {
	if !line(login, 200) || login == "" {
		return false, errors.New("bad login")
	}
	if !line(name, 80) {
		name = ""
	}
	err = st.change(func(d *doc) error {
		if !d.Rules.AskNew || slices.ContainsFunc(d.Requests, func(r Request) bool { return r.Login == login }) {
			return nil
		}
		if len(d.Requests) >= maxRequests {
			return errors.New("too many people are asking already")
		}
		d.Requests, added = append(d.Requests, Request{Login: login, Name: name, At: st.Now().UTC()}), true
		return nil
	})
	return added, err
}

func (st *Store) DropRequest(login string) error {
	return st.change(func(d *doc) error {
		d.Requests = slices.DeleteFunc(d.Requests, func(r Request) bool { return r.Login == login })
		return nil
	})
}

// UseCode spends a two-step or recovery code. The spent code is written
// down before it counts, so it can't be used twice.
func (st *Store) UseCode(id, code string) (ok bool, err error) {
	err = st.Update(id, func(p *Person) error {
		ok = p.TOTP != nil && p.TOTP.use(code, st.Now())
		return nil
	})
	return ok && err == nil, err
}

// Seen notes that a person was here, once an hour at most.
func (st *Store) Seen(id string) {
	now := st.Now().UTC()
	if p, ok := st.Get(id); ok && (p.LastSeen == nil || now.Sub(*p.LastSeen) > time.Hour) {
		_ = st.Update(id, func(p *Person) error { p.LastSeen = &now; return nil })
	}
}

// ---- who made which repository ----

func (st *Store) MadeRepo(id, name string) error {
	return st.change(func(d *doc) error {
		if d.Repos == nil {
			d.Repos = map[string]string{}
		}
		d.Repos[name] = id
		return nil
	})
}

func (st *Store) RenamedRepo(from, to string) error {
	return st.change(func(d *doc) error {
		if by, ok := d.Repos[from]; ok {
			delete(d.Repos, from)
			d.Repos[to] = by
		} else {
			delete(d.Repos, to)
		}
		return nil
	})
}

func (st *Store) RepoOf(name string) string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.d.Repos[name]
}
