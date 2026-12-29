package gateway

import (
	"errors"
	"net/http"
	"time"

	"cirrusux/internal/people"
	"cirrusux/internal/qr"
)

// A person's own sign-in: their password, codes and recovery codes.
// Changing one asks for what they have now, so an unattended browser isn't
// enough to take an account over.

var errOwnSignin = errors.New("this sign-in isn't an account of its own, so there is nothing to change here. Make yourself an account on the People page")

// own finds the asker's account; ok is false when it has answered.
func (s *Server) own(w http.ResponseWriter, r *http.Request) (people.Person, bool) {
	p, ok := s.people.Get(userOf(r))
	if !ok {
		http.Error(w, sentence(errOwnSignin.Error()), http.StatusConflict)
	}
	return p, ok
}

func (s *Server) mySignin(w http.ResponseWriter, r *http.Request) {
	p, ok := s.people.Get(userOf(r))
	rules := s.people.Rules()
	left := 0
	if !ok {
		p.Role = people.Owner // the account they can make here is the owner's
	}
	if p.TOTP != nil {
		left = len(p.TOTP.Recovery)
	}
	writeJSON(w, map[string]any{
		"account": ok, "canMake": s.canMakeOwn(r), "password": p.Password != "", "twoStep": p.TOTP != nil, "recoveryLeft": left, "tailscale": p.Tailscale,
		"needsCode": rules.NeedsCode(p.Role), "passwords": s.local != nil && rules.Password,
	})
}

// prove checks the password someone has now, with the same limit on wrong
// tries as signing in. Someone without one has nothing to prove.
func (s *Server) prove(w http.ResponseWriter, r *http.Request, p people.Person, pw string) bool {
	if p.Password == "" {
		return true
	}
	return s.tried(w, r, p.ID, "Wrong password.", func() (bool, error) { return s.local.check(p.Password, pw), nil })
}

func (s *Server) tried(w http.ResponseWriter, r *http.Request, id, wrong string, check func() (bool, error)) bool {
	wait, _, good, err := s.try(r, id, check)
	switch {
	case wait > 0:
		http.Error(w, "Too many wrong tries. Try again in "+waitWords(wait)+".", http.StatusTooManyRequests)
	case err != nil:
		peopleError(w, err)
	case !good:
		http.Error(w, wrong, http.StatusForbidden)
	default:
		return true
	}
	return false
}

// needLocal refuses where passwords have no use.
func (s *Server) needLocal(w http.ResponseWriter) bool {
	if s.local == nil {
		http.Error(w, "Passwords and codes are for the panel's local address, which is off (CIRRUS_LOCAL_LISTEN)", http.StatusConflict)
	}
	return s.local != nil
}

func cookieOf(r *http.Request) string {
	if !viaLocal(r) {
		return ""
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *Server) myPassword(w http.ResponseWriter, r *http.Request) {
	var body struct{ Current, New string }
	p, ok := s.own(w, r)
	if !ok || !s.needLocal(w) || !readBody(w, r, &body) || !s.prove(w, r, p, body.Current) {
		return
	}
	if p.Password != "" && verifyLocalPassword(p.Password, body.New) {
		http.Error(w, "That is the password you have now. Choose another.", http.StatusBadRequest)
		return
	}
	h, err := HashLocalPassword(body.New)
	if err == nil {
		err = s.people.Update(p.ID, func(p *people.Person) error {
			p.Password, p.MustChange, p.Invite = h, false, nil
			return nil
		})
	}
	if err != nil {
		peopleError(w, err)
		return
	}
	s.local.passed(remoteAddr(r), p.ID)
	s.local.signOutAll(p.ID, cookieOf(r), passwordTag(h))
	s.recordPeople(p.ID, "Changed their own password")
	w.WriteHeader(http.StatusNoContent)
}

// myTOTPStart makes a secret for an authenticator app. It counts once a
// code from the app comes back with it.
func (s *Server) myTOTPStart(w http.ResponseWriter, r *http.Request) {
	p, ok := s.own(w, r)
	if !ok || !s.needLocal(w) {
		return
	}
	if p.TOTP != nil {
		http.Error(w, "Two-step sign-in is on already. Turn it off first to use another app.", http.StatusConflict)
		return
	}
	secret := people.NewSecret()
	c, err := qr.Encode(people.URI(secret, "CirrusUX", p.ID+" on "+s.serverName()))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"secret": secret, "qr": c.SVG()})
}

func (s *Server) myTOTPOn(w http.ResponseWriter, r *http.Request) {
	var body struct{ Secret, Code, Password string }
	p, ok := s.own(w, r)
	if !ok || !s.needLocal(w) || !readBody(w, r, &body) || !s.prove(w, r, p, body.Password) {
		return
	}
	n := int64(0)
	if len(body.Secret) == 32 {
		n = people.CheckCode(body.Secret, body.Code, 0, time.Now())
	}
	if n == 0 {
		http.Error(w, "Wrong code. Type the one the app shows now.", http.StatusForbidden)
		return
	}
	codes, hashes := people.NewRecoveryCodes()
	if err := s.people.Update(p.ID, func(p *people.Person) error {
		if p.TOTP != nil {
			return errors.New("two-step sign-in is on already")
		}
		p.TOTP = &people.TOTP{Secret: body.Secret, Last: n, Recovery: hashes}
		return nil
	}); err != nil {
		peopleError(w, err)
		return
	}
	s.local.passed(remoteAddr(r), p.ID)
	s.local.coded(cookieOf(r))
	s.recordPeople(p.ID, "Turned on two-step sign-in")
	writeJSON(w, map[string]any{"codes": codes})
}

// proveCode spends one of the person's codes.
func (s *Server) proveCode(w http.ResponseWriter, r *http.Request, p people.Person) bool {
	var body struct{ Code string }
	if !readBody(w, r, &body) {
		return false
	}
	if p.TOTP == nil {
		http.Error(w, "Two-step sign-in is off.", http.StatusConflict)
		return false
	}
	return s.tried(w, r, p.ID, "Wrong or expired code.", func() (bool, error) { return s.people.UseCode(p.ID, body.Code) })
}

func (s *Server) myTOTPOff(w http.ResponseWriter, r *http.Request) {
	p, ok := s.own(w, r)
	if !ok || !s.needLocal(w) || !s.proveCode(w, r, p) {
		return
	}
	if err := s.people.Update(p.ID, func(p *people.Person) error { p.TOTP = nil; return nil }); err != nil {
		peopleError(w, err)
		return
	}
	s.recordPeople(p.ID, "Turned off two-step sign-in")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) myRecovery(w http.ResponseWriter, r *http.Request) {
	p, ok := s.own(w, r)
	if !ok || !s.needLocal(w) || !s.proveCode(w, r, p) {
		return
	}
	codes, hashes := people.NewRecoveryCodes()
	if err := s.people.Update(p.ID, func(p *people.Person) error {
		if p.TOTP == nil {
			return errors.New("two-step sign-in is off")
		}
		p.TOTP.Recovery = hashes
		return nil
	}); err != nil {
		peopleError(w, err)
		return
	}
	s.recordPeople(p.ID, "Made new recovery codes")
	writeJSON(w, map[string]any{"codes": codes})
}

// mySignout signs the person out everywhere but here.
func (s *Server) mySignout(w http.ResponseWriter, r *http.Request) {
	p, ok := s.own(w, r)
	if !ok || !s.needLocal(w) {
		return
	}
	s.local.signOutAll(p.ID, cookieOf(r), passwordTag(p.Password))
	s.recordPeople(p.ID, "Signed out of the panel everywhere else")
	w.WriteHeader(http.StatusNoContent)
}
