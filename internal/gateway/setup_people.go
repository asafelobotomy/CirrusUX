package gateway

import (
	"errors"
	"slices"
	"strings"

	"cirrusux/internal/people"
)

// setupPeople is the People step: accounts to make or change, the sign-in
// rules, and what each role starts with.
type setupPeople struct {
	Add    []PersonEdit            `json:"add"`
	Edit   map[string]PersonEdit   `json:"edit"`
	Rules  *people.Rules           `json:"rules"`
	Starts map[string]people.Perms `json:"starts"`
}

// applyPeople makes every change or none, and says what it did as steps
// that are already done.
func (s *Server) applyPeople(who string, q setupPeople) ([]setupStep, error) {
	b := people.Batch{Rules: q.Rules, Starts: q.Starts, Edit: map[string]func(*people.Person) error{}}
	var names []string
	for _, e := range q.Add {
		p, err := s.newPerson(e)
		if err != nil {
			return nil, err
		}
		b.Add = append(b.Add, p)
		names = append(names, p.ID+" ("+p.Role+")")
	}
	was := map[string]people.Person{}
	for id, e := range q.Edit {
		b.Edit[id] = func(p *people.Person) error {
			was[id] = *p
			return e.apply(p, s.zone)
		}
	}
	if len(b.Add)+len(b.Edit) == 0 && b.Rules == nil && b.Starts == nil {
		return nil, nil
	}
	if err := s.people.Apply(b); err != nil {
		return nil, err
	}
	var steps []setupStep
	did := func(label string) {
		steps = append(steps, setupStep{Kind: stepPeople, Label: label, State: "done"})
	}
	if len(names) > 0 {
		s.recordPeople(who, "Made accounts for "+strings.Join(names, ", "))
		what := "Make accounts for "
		if len(names) == 1 {
			what = "Make an account for "
		}
		did(what + strings.Join(names, ", "))
	}
	var changed []string
	for id := range q.Edit {
		p, _ := s.people.Get(id)
		if q.Edit[id].Password != "" && s.local != nil {
			s.local.signOutAll(id, "", "")
		}
		if what := s.changed(was[id], p, q.Edit[id].Password != ""); what != "" {
			s.recordPeople(who, what)
			changed = append(changed, id)
		}
	}
	if slices.Sort(changed); len(changed) > 0 {
		did("Change what " + strings.Join(changed, ", ") + " may do")
	}
	if q.Rules != nil {
		s.recordPeople(who, "Changed the sign-in rules")
		did("Set the sign-in rules")
	}
	if q.Starts != nil {
		s.recordPeople(who, "Changed what the roles start with")
		did("Set what each role starts with")
	}
	s.endTerminals()
	return steps, nil
}

// newPerson is the account e describes, not yet made.
func (s *Server) newPerson(e PersonEdit) (people.Person, error) {
	p := people.Person{ID: strings.TrimSpace(e.ID), Role: people.Member}
	if p.ID == s.cfg.Local.User || p.ID == devUser {
		return p, errors.New("that name is taken by the panel itself")
	}
	return p, e.apply(&p, s.zone)
}
