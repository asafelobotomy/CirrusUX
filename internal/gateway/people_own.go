package gateway

import (
	"errors"
	"net/http"

	"cirrusux/internal/people"
)

// The owner's own account, on a panel set up with only the shared password.

// canMakeOwn reports whether the asker is signed in with the shared
// password and there is no account yet to be theirs.
func (s *Server) canMakeOwn(r *http.Request) bool {
	return s.local != nil && viaLocal(r) && userOf(r) == s.cfg.Local.User && len(s.people.People()) == 0
}

// myAccount makes that account, and leads on to signing in with it, which
// sets up codes if the rules ask for them.
func (s *Server) myAccount(w http.ResponseWriter, r *http.Request) {
	var body struct{ ID, Name, Password, Tailscale string }
	if !readBody(w, r, &body) {
		return
	}
	switch {
	case !s.canMakeOwn(r):
		http.Error(w, "The panel's owner has an account already, or you aren't signed in with the shared password", http.StatusConflict)
		return
	case !s.people.Rules().Password:
		http.Error(w, "Passwords are off in the sign-in rules", http.StatusConflict)
		return
	}
	h, err := HashLocalPassword(body.Password)
	if err != nil {
		peopleError(w, err)
		return
	}
	p := people.Person{ID: body.ID}
	owner := people.Owner
	if p.ID == s.cfg.Local.User || p.ID == devUser {
		err = errors.New("that name is taken by the panel itself")
	} else if err = (PersonEdit{Name: &body.Name, Role: &owner, Tailscale: &body.Tailscale}).apply(&p, s.zone); err == nil {
		p.Password = h
		err = s.people.AddFirst(p)
	}
	if err != nil {
		peopleError(w, err)
		return
	}
	s.recordPeople(userOf(r), "Made the owner's account "+p.ID)
	st := signStep{person: p.ID, tag: passwordTag(h)}
	setCookie(w, stepCookie, s.local.begin(&st), int(stepTime.Seconds()))
	writeJSONStatus(w, http.StatusCreated, map[string]string{"next": "/signin/next"})
}
