package gateway

import (
	"net/http"

	"cirrusux/internal/people"
)

// What the People page sets for everyone: the sign-in rules, what each role
// starts with, the shared password, and who is asking to be let in.

// SetRules changes the sign-in rules for everyone.
func (s *Server) SetRules(who string, rules people.Rules) error {
	if err := s.people.SetRules(rules); err != nil {
		return err
	}
	s.recordPeople(who, "Changed the sign-in rules")
	return nil
}

func (s *Server) rulesPut(w http.ResponseWriter, r *http.Request) {
	rules := s.people.Rules()
	if !readBody(w, r, &rules) {
		return
	}
	if err := s.SetRules(userOf(r), rules); err != nil {
		peopleError(w, err)
		return
	}
	writeJSON(w, s.people.Rules())
}

func (s *Server) rolesPut(w http.ResponseWriter, r *http.Request) {
	var m map[string]people.Perms
	if !readBody(w, r, &m) {
		return
	}
	if err := s.people.SetStarts(m); err != nil {
		peopleError(w, err)
		return
	}
	s.endTerminals()
	s.recordPeople(userOf(r), "Changed what the roles start with")
	writeJSON(w, s.people.StartsWith())
}

// sharedPut turns the shared local password off, or on again.
func (s *Server) sharedPut(w http.ResponseWriter, r *http.Request) {
	var body struct {
		On bool `json:"on"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if s.local == nil || !s.local.sharedOn("") {
		http.Error(w, "There is no home network password (sudo cirrusux-setup panel-passwd sets one)", http.StatusConflict)
		return
	}
	tag, what := "", "Turned the home network password on"
	if !body.On {
		tag, what = s.local.sharedTag(), "Turned the home network password off"
	}
	if err := s.people.SetSharedOff(tag); err != nil {
		peopleError(w, err)
		return
	}
	s.endTerminals()
	if !body.On {
		s.dropApps(s.cfg.Local.User)
	}
	s.recordPeople(userOf(r), what)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) requestDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.people.DropRequest(r.PathValue("login")); err != nil {
		peopleError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// endTerminals closes the terminals of people who may no longer have one.
func (s *Server) endTerminals() {
	s.terms.mu.Lock()
	var gone []*termSession
	for _, t := range s.terms.sessions {
		if a, ok := s.accessNow(t.owner); !ok || !a.At(people.Terminal, people.Allowed) {
			gone = append(gone, t)
		}
	}
	s.terms.mu.Unlock()
	for _, t := range gone {
		s.stopTerminal(t, "this account may no longer use the terminal")
	}
}
