package deps

import (
	"slices"
	"strings"
)

// Change is a package whose versions differ between two readings of a
// file. A lock file can hold several versions of one package.
type Change struct {
	Name string
	// From is empty for a package that is new, To for one that is gone.
	From, To string
}

// Changes compares two readings, by name.
func Changes(before, after []Package) []Change {
	type key struct{ ecosystem, name string }
	versions := func(in []Package) map[key][]string {
		m := map[key][]string{}
		for _, p := range in {
			m[key{p.Ecosystem, p.Name}] = append(m[key{p.Ecosystem, p.Name}], p.Version)
		}
		return m
	}
	was, is := versions(before), versions(after)
	var out []Change
	add := func(k key) {
		if from, to := strings.Join(was[k], ", "), strings.Join(is[k], ", "); from != to {
			out = append(out, Change{Name: k.name, From: from, To: to})
		}
	}
	for k := range was {
		add(k)
	}
	for k := range is {
		if was[k] == nil {
			add(k)
		}
	}
	slices.SortFunc(out, func(a, b Change) int { return strings.Compare(a.Name, b.Name) })
	return out
}
