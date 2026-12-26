package people

// What each role starts with, and where an owner changed it.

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
