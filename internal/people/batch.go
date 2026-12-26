package people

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
