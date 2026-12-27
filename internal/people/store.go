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

	"cirrusux/internal/seal"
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
	// Owner is the one account that gets in while the panel is for one
	// person (one.go).
	Owner string `json:"owner,omitempty"`
}

// Store is the accounts file. Every change is checked as a whole, written,
// and only then used.
type Store struct {
	path string
	box  *seal.Box // locks what sealed.go names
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
	// One: the panel is for one person, its owner (one.go).
	One bool
	Now func() time.Time
}

const maxPeople, maxRequests = 200, 50

// ErrLastOwner is a change that would leave nobody in charge.
var ErrLastOwner = errors.New("nobody could sign in as the owner any more. Set up another way to sign in first, and check that it works")

var ErrNoPerson = errors.New("there's no such person")

// Load reads the accounts, and makes an owner of each login the gateway's
// settings name and the file hasn't seen: those people could do everything
// before there were accounts. With one, that is only the first (one.go).
func Load(path string, box *seal.Box, logins []string, one bool) *Store {
	st := &Store{path: path, box: box, One: one, Now: time.Now, d: doc{Rules: DefaultRules},
		WayIn: func(p Person, _ Rules) bool { return p.Tailscale != "" || p.Password != "" }, SharedOn: func(string) bool { return false }}
	b, err := os.ReadFile(path)
	plain := false
	if err == nil {
		if err = json.Unmarshal(b, &st.d); err == nil {
			plain, err = openSecrets(box, &st.d)
		}
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		st.broken, st.d = fmt.Errorf("the accounts file can't be read: %w", err), doc{Rules: DefaultRules}
	}
	if (st.settle(logins) || plain && box.Ready()) && st.broken == nil {
		_ = st.write(st.d) // tried again at the next change
	}
	return st
}

// Broken is why the accounts file can't be used, or nil.
func (st *Store) Broken() error { return st.broken }

// settle brings the accounts in line with the gateway's settings.
func (st *Store) settle(logins []string) (changed bool) {
	if st.One && st.d.Owner == "" && len(st.d.People) == 1 && st.d.People[0].Role == Owner {
		st.d.Owner, changed = st.d.People[0].ID, true // from a version that didn't write it down
	}
	i := st.index(st.d.Owner)
	cameByLogin := i >= 0 && st.d.People[i].Tailscale != ""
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
	if st.One {
		return st.settleOne(logins, cameByLogin) || changed
	}
	for _, l := range logins {
		if l != "" && !slices.Contains(st.d.Imported, l) {
			st.rescue(l, slices.IndexFunc(st.d.People, func(p Person) bool { return p.Tailscale == l }))
			changed = true
		}
	}
	return changed
}

// rescue makes an owner of a login that root added to the settings:
// whoever has it is one. This is also the way back in when no owner can
// sign in. i is the account it belongs to, if that is known; the account
// it ends up with is returned, or -1.
func (st *Store) rescue(l string, i int) int {
	st.d.Imported = append(st.d.Imported, l)
	if i < 0 {
		i = st.index(l)
	}
	if i >= 0 {
		p := &st.d.People[i]
		p.Tailscale, p.FromConfig, p.Off, p.Role, p.Perms, p.Ends = l, true, false, Owner, nil, nil
		return i
	}
	name, _, _ := strings.Cut(l, "@")
	p := Person{ID: l, Name: name, Role: Owner, Tailscale: l, FromConfig: true, Created: st.Now().UTC()}
	if p.check() != nil {
		return -1
	}
	st.d.People = append(st.d.People, p)
	return len(st.d.People) - 1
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
	if err := st.write(next); err != nil {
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
	if err := st.checkOne(d); err != nil {
		return err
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
		if p.Role == Owner && st.lets(d, &p) && st.WayIn(p, d.Rules) {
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
	if !st.lets(&st.d, p) {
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

func (st *Store) Add(p Person) error { return st.add(p, false) }

func (st *Store) add(p Person, first bool) error {
	return st.change(func(d *doc) error {
		if first && len(d.People) > 0 {
			return errors.New("the owner has an account already")
		}
		if !NewIDRe.MatchString(p.ID) {
			return errors.New("a sign-in name starts with a letter, then lower-case letters, digits and dashes, up to 32")
		}
		if slices.ContainsFunc(d.People, func(x Person) bool { return x.ID == p.ID }) {
			return fmt.Errorf("there is already someone called %s", p.ID)
		}
		p.Created = st.Now().UTC()
		if d.People = append(d.People, p); first {
			d.Owner = p.ID
		}
		d.Requests = slices.DeleteFunc(d.Requests, func(r Request) bool { return r.Login == p.Tailscale })
		return nil
	})
}

func (st *Store) Update(id string, f func(p *Person) error) error {
	return st.change(func(d *doc) error {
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
	})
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

func (st *Store) SetSharedOff(tag string) error {
	return st.change(func(d *doc) error { d.SharedOff = tag; return nil })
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
