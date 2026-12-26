package gateway

import (
	"errors"
	"log/slog"
	"net/http"

	"cirrusux/internal/people"
)

// The owner's own account, on a panel set up with only the shared password.

// canMakeOwn reports whether the asker is signed in with the shared
// password and there is no account yet to be theirs.
func (s *Server) canMakeOwn(r *http.Request) bool {
	return s.local != nil && viaLocal(r) && userOf(r) == s.cfg.Local.User && len(s.people.People()) == 0
}

// retireShared turns the home network password off once the owner has signed
// in with the account they made with it: it opens everything, without a
// code. Root can set a new one, so there is always a way back in.
func (s *Server) retireShared(id string) {
	if !s.people.One || !s.local.sharedOn(s.people.SharedOff()) {
		return
	}
	if err := s.people.SetSharedOff(s.local.sharedTag()); err != nil {
		slog.Warn("the home network password is still on", "err", err)
		return
	}
	s.endTerminals()
	s.dropShared()
	s.recordPeople(id, "Turned the home network password off, now that the owner has a sign-in of their own")
}

// dropShared ends what was let in with the home network password: its Git
// tokens and connected apps. They would work again with the next password.
func (s *Server) dropShared() {
	if s.gitTokens != nil {
		s.gitTokens.dropOwner(s.cfg.Local.User)
	}
	s.dropApps(s.cfg.Local.User)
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
		http.Error(w, "The panel's owner has an account already, or you aren't signed in with the home network password", http.StatusConflict)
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
	st := signStep{person: p.ID, tag: passwordTag(h), made: true}
	setCookie(w, stepCookie, s.local.begin(&st), int(stepTime.Seconds()))
	writeJSONStatus(w, http.StatusCreated, map[string]string{"next": "/signin/next"})
}
