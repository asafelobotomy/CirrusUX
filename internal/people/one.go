package people

import (
	"errors"
	"slices"
)

// One person, for now: the panel has a single user, who owns it. The roles
// and everything else for more people stay, switched off by Store.One:
//
//   - Nobody but an owner gets in, whatever the file says.
//   - One account can be made, an owner's, while there is none.
//   - Logins that root lists in CIRRUS_ALLOWED_USERS keep working, also
//     when there are several: which of them is the owner's can't be told
//     from here, and guessing wrong would lock the owner out. The owner
//     removes the others on the People page.

// ErrOne refuses a second person.
var ErrOne = errors.New("CirrusUX is for one person for now: its owner")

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
	return nil
}

// AddFirst adds the owner's own account, only while there is no account.
func (st *Store) AddFirst(p Person) error {
	return st.add(p, true)
}
