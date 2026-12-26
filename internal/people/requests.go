package people

import (
	"errors"
	"slices"
)

// What the store keeps beside the accounts: people asking to be let in, and
// who made which repository.

func (st *Store) Requests() []Request {
	st.mu.Lock()
	defer st.mu.Unlock()
	return slices.Clone(st.d.Requests)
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
		if st.One || !d.Rules.AskNew || slices.ContainsFunc(d.Requests, func(r Request) bool { return r.Login == login }) {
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
