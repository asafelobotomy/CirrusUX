package people

import (
	"errors"
	"slices"
)

// One person: the panel has a single user, who owns it. The roles and
// everything else for more people stay, switched off by Store.One:
//
//   - The file names the owner's account (doc.Owner), and only that account
//     gets in, whatever else the file holds and whatever its role.
//   - One account can be made, the owner's, while there is none.
//   - Who the owner is comes from root: the first login in
//     CIRRUS_ALLOWED_USERS. Further logins there open nothing.

// ErrOne refuses a second person.
var ErrOne = errors.New("CirrusUX is for one person: its owner")

// errOwnerFirst refuses to remove the owner while others are still listed:
// one of them would be next in line.
var errOwnerFirst = errors.New("this is the owner's account. Remove the other accounts first")

// lets reports whether an account may be used at all.
func (st *Store) lets(d *doc, p *Person) bool {
	return p.Active(st.Now()) && (!st.One || p.Role == Owner && p.ID == d.Owner)
}

// checkOne refuses a change that brings in someone new, or gives anyone
// another role than owner.
func (st *Store) checkOne(d *doc) error {
	if !st.One {
		return nil
	}
	for _, p := range d.People {
		i := slices.IndexFunc(st.d.People, func(x Person) bool { return x.ID == p.ID })
		if i < 0 && (len(d.People) > 1 || p.Role != Owner) || i >= 0 && p.Role != st.d.People[i].Role && p.Role != Owner {
			return ErrOne
		}
	}
	if len(d.People) > 0 && !slices.ContainsFunc(d.People, func(p Person) bool { return p.ID == d.Owner }) {
		return errOwnerFirst
	}
	return nil
}

// AddFirst adds the owner's own account, only while there is no account.
func (st *Store) AddFirst(p Person) error {
	return st.add(p, true)
}

// OwnerID is the account of the panel's one person, or "" when there is
// none yet or the panel is for several.
func (st *Store) OwnerID() string {
	st.mu.Lock()
	defer st.mu.Unlock()
	if !st.One {
		return ""
	}
	return st.d.Owner
}

// settleOne makes one account the owner's, by the logins in the settings.
// cameByLogin reports whether the owner so far had a login of their own
// before this start.
func (st *Store) settleOne(logins []string, cameByLogin bool) (changed bool) {
	d := &st.d
	was := d.Owner
	now := slices.IndexFunc(d.People, func(p Person) bool { return p.ID == was && p.Role == Owner })
	by := func(l string) int {
		return slices.IndexFunc(d.People, func(p Person) bool { return p.Tailscale == l })
	}
	// The first login counts. While nobody is the owner yet, one whose
	// account was removed in the panel is passed over.
	first := ""
	for _, l := range logins {
		if l != "" && (now >= 0 || by(l) >= 0 || !slices.Contains(d.Imported, l)) {
			first = l
			break
		}
	}
	switch i := by(first); {
	case first == "":
	case i >= 0 && slices.Contains(d.Imported, first):
		if d.People[i].Role == Owner && d.People[i].Active(st.Now()) {
			now = i
		}
	case !slices.Contains(d.Imported, first):
		if i < 0 && now >= 0 && !cameByLogin {
			// The owner's account from before they had a login: it is theirs.
			i = now
		}
		now, changed = st.rescue(first, i), true
	}
	if now < 0 { // no login decides it: the account they made themselves
		now = slices.IndexFunc(d.People, func(p Person) bool {
			return p.Role == Owner && p.Active(st.Now()) && (p.Password != "" || p.Tailscale != "")
		})
	}
	d.Owner = ""
	if now >= 0 {
		d.Owner = d.People[now].ID
	}
	return changed || d.Owner != was
}
