package gateway

import (
	"cmp"
	"errors"
	"net/http"
	"time"

	"cirrusux/internal/people"
)

// Joining by a link an owner made: choose a password, then the same steps as
// any sign-in.

// invited finds whose link a token is.
func (s *Server) invited(token string) (people.Person, bool) {
	if s.people.One {
		return people.Person{}, false // a link from when there were more people
	}
	h := hashToken(token)
	for _, p := range s.people.People() {
		if p.Invite != nil && p.Invite.Hash == h && time.Now().Before(p.Invite.Expires) && p.Active(time.Now()) {
			return p, true
		}
	}
	return people.Person{}, false
}

func (s *Server) joinPage(w http.ResponseWriter, r *http.Request) {
	p, ok := s.invited(r.PathValue("token"))
	if !ok {
		s.signPage(w, http.StatusNotFound, signView{Page: "nolink"})
		return
	}
	s.signPage(w, http.StatusOK, signView{Page: "join", Name: cmp.Or(p.Name, p.ID), ID: p.ID})
}

func (s *Server) joinPost(w http.ResponseWriter, r *http.Request) {
	if !s.signForm(w, r) {
		return
	}
	token := r.PathValue("token")
	p, ok := s.invited(token)
	if !ok {
		s.signPage(w, http.StatusNotFound, signView{Page: "nolink"})
		return
	}
	bad := func(err error) {
		s.signPage(w, http.StatusBadRequest, signView{Page: "join", Name: cmp.Or(p.Name, p.ID), ID: p.ID, Msg: sentence(err.Error())})
	}
	pw, err := newPassword(r)
	if err != nil {
		bad(err)
		return
	}
	if err := s.people.Update(p.ID, func(p *people.Person) error {
		if p.Invite == nil || p.Invite.Hash != hashToken(token) { // used a moment ago
			return errors.New("this link has been used")
		}
		p.Password, p.MustChange, p.Invite, p.Locked = pw, false, nil, false
		return nil
	}); err != nil {
		bad(err)
		return
	}
	s.local.signOutAll(p.ID, "", "")
	s.record(AuditEntry{Who: p.ID, Area: areaPeople, What: "Set a password with a link from an owner"})
	s.startSteps(w, r, signStep{person: p.ID, tag: passwordTag(pw)})
}
