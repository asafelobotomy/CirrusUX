package gateway

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"cirrusux/internal/people"
	"cirrusux/internal/qr"
)

// Signing in on the local address, one plain form after another: the name
// and password, then whatever that account still needs (a code, setting
// codes up, keeping the recovery codes, a password of their own). Only
// after the last does the browser get a session.

const (
	stepCookie = "__Host-cirrusux-step"
	stepTime   = 15 * time.Minute
	maxSteps   = 200
)

func setCookie(w http.ResponseWriter, name, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: age, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

func (s *Server) signinPage(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.signedIn(r); ok {
		s.afterSignin(w, r)
		return
	}
	s.signinForm(w, r, http.StatusOK, "", "")
}

// signinForm is the first page: a name and password, or the shared
// password alone where nobody has one of their own.
func (s *Server) signinForm(w http.ResponseWriter, r *http.Request, code int, msg, name string) {
	v := signView{Page: "signin", Msg: msg, Name: name, Shared: s.local.shared() != "", One: s.people.One, SharedUser: s.cfg.Local.User, Stay: stayWords(s.people.Rules().StayHours)}
	if s.people.Rules().Password {
		v.People = slices.ContainsFunc(s.people.People(), func(p people.Person) bool { return p.Password != "" })
	}
	if s.wrongNetwork(r) {
		v.Page = "away"
	} else if s.sharesName(r) {
		v.Page = "sharedname"
	} else if !v.Shared && !v.People {
		v.Page = "nopassword"
		if code == http.StatusOK && r.Method == http.MethodPost {
			code = http.StatusServiceUnavailable
		}
	}
	if r.URL.Query().Get("shared") == "1" || r.PostForm.Get("shared") == "1" {
		v.People = v.People && !v.Shared
	}
	s.signPage(w, code, v)
}

func stayWords(h int) string {
	if h <= 24 {
		return fmt.Sprintf("%d hours", h)
	}
	return fmt.Sprintf("%d days", h/24)
}

// signForm reads a sign-in form; ok is false when it has answered.
func (s *Server) signForm(w http.ResponseWriter, r *http.Request) bool {
	if !formSameOrigin(r) {
		http.Error(w, "cross-site request refused", http.StatusForbidden)
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "That didn't come through. Go back and try again.", http.StatusBadRequest)
		return false
	}
	if s.wrongNetwork(r) {
		s.signPage(w, http.StatusForbidden, signView{Page: "away"})
		return false
	}
	if s.sharesName(r) {
		s.signPage(w, http.StatusForbidden, signView{Page: "sharedname"})
		return false
	}
	return true
}

func (s *Server) signinPost(w http.ResponseWriter, r *http.Request) {
	if !s.signForm(w, r) {
		return
	}
	from, pw := remoteAddr(r), r.PostForm.Get("password")
	name := strings.ToLower(strings.TrimSpace(r.PostForm.Get("username")))
	shared := name == "" || name == s.cfg.Local.User
	var p people.Person
	stored, known := "", ""
	if shared {
		if stored = s.local.shared(); stored == "" {
			if name == "" {
				s.signinForm(w, r, http.StatusOK, "", "")
				return
			}
		}
	} else if s.people.Rules().Password {
		if x, ok := s.people.Get(name); ok && x.Password != "" {
			p, stored, known = x, x.Password, x.ID
		}
	}
	if p.Locked {
		stored = "" // no password opens it, and nothing here says why
	}
	wait, _, good, _ := s.try(r, known, func() (bool, error) { return s.local.check(stored, pw), nil })
	if wait > 0 {
		s.refusedLocal(r, shared, known, "too many wrong tries")
		s.tooMany(w, r, wait, name)
		return
	}
	if !good {
		if p.Locked {
			s.refusedLocal(r, shared, known, "the account is locked")
		} else {
			s.refusedLocal(r, shared, known, "wrong password")
		}
		slog.Warn("wrong password on the local address", "from", from.String())
		msg := "Wrong name or password."
		if shared {
			msg = "Wrong password."
		}
		s.signinForm(w, r, http.StatusUnauthorized, msg, name)
		return
	}
	if shared {
		s.local.passed(from, "")
		setCookie(w, sessionCookie, s.local.open(localSession{Password: passwordTag(stored)}), int(sessionMax.Seconds()))
		s.record(AuditEntry{Who: s.cfg.Local.User, Area: areaPeople, What: "Signed in on the local address from " + from.String() + " with the home network password"})
		s.afterSignin(w, r)
		return
	}
	if _, ok := s.people.Access(p.ID); !ok {
		offMsg := "This account is switched off. An owner can switch it on again."
		if s.people.One {
			offMsg = "This account doesn't open the panel, which is for its owner alone."
		}
		s.refusedLocal(r, false, p.ID, "the account may not open the panel")
		s.signinForm(w, r, http.StatusForbidden, offMsg, name)
		return
	}
	s.startSteps(w, r, signStep{person: p.ID, tag: passwordTag(p.Password), trust: r.PostForm.Get("trust") == "1"})
}

func (s *Server) startSteps(w http.ResponseWriter, r *http.Request, st signStep) {
	setCookie(w, stepCookie, s.local.begin(&st), int(stepTime.Seconds()))
	http.Redirect(w, r, "/signin/next", http.StatusSeeOther)
}

func (s *Server) tooMany(w http.ResponseWriter, r *http.Request, wait time.Duration, name string) {
	w.Header().Set("Retry-After", fmt.Sprint(int(wait.Seconds())+1))
	s.signinForm(w, r, http.StatusTooManyRequests, "Too many wrong tries. Try again in "+waitWords(wait)+".", name)
}

// try checks a password or code, one at a time so that many at once can't
// slip past the count, and counts a wrong one.
func (s *Server) try(r *http.Request, id string, check func() (bool, error)) (wait time.Duration, left int, good bool, err error) {
	s.local.trying.Lock()
	defer s.local.trying.Unlock()
	if wait = s.local.waiting(remoteAddr(r), id); wait > 0 {
		return wait, 0, false, nil
	}
	if good, err = check(); err == nil && !good {
		left = s.wrongTry(r, id)
	}
	return 0, left, good, err
}

// wrongTry counts a wrong password or code, and locks the account when the
// rules say so and somebody else can still open it again.
func (s *Server) wrongTry(r *http.Request, id string) (left int) {
	rule := s.people.Rules().Wrong
	left, lock := s.local.failed(remoteAddr(r), id, rule)
	if !lock {
		return left
	}
	if err := s.people.Update(id, func(p *people.Person) error { p.Locked = true; return nil }); err != nil {
		slog.Warn("account not locked; it waits an hour instead", "id", id, "err", err)
		return left
	}
	s.local.signOutAll(id, "", "") // or unlocking would bring old sessions back
	s.record(AuditEntry{Who: id, Area: areaPeople, What: "Locked the account " + id + " after five wrong tries"})
	return left
}

// current is the step's person as they are now, or false when the step no
// longer counts: the password changed, or the account was switched off.
func (s *Server) current(st signStep) (people.Person, bool) {
	p, _ := s.people.Get(st.person)
	_, ok := s.people.Access(st.person)
	return p, ok && s.people.Rules().Password && !p.Locked && p.Password != "" && passwordTag(p.Password) == st.tag
}

// stage is what a person still has to do.
func (s *Server) stage(st signStep, p people.Person) string {
	switch {
	case p.TOTP != nil && !st.coded:
		return "code"
	case len(st.codes) > 0:
		return "recovery"
	case p.MustChange:
		return "password"
	case p.TOTP == nil && s.people.Rules().NeedsCode(p.Role):
		return "setup"
	}
	return "done"
}

func (s *Server) stepPage(w http.ResponseWriter, r *http.Request) {
	id, st, ok := s.local.step(r)
	p, live := s.current(st)
	if !ok || !live {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	s.showStep(w, r, id, st, p, http.StatusOK, "")
}

// showStep shows the next page, or ends the sign-in.
func (s *Server) showStep(w http.ResponseWriter, r *http.Request, id string, st signStep, p people.Person, code int, msg string) {
	v := signView{Page: s.stage(st, p), Msg: msg, Name: cmp.Or(p.Name, p.ID), ID: p.ID, Codes: st.codes, Made: st.made}
	switch v.Page {
	case "done":
		s.local.drop(id)
		stay, age := localSession{Password: st.tag, Person: p.ID, Coded: st.coded, Trusted: st.trust}, 0
		if st.trust {
			age = s.people.Rules().StayHours * 3600
		}
		setCookie(w, sessionCookie, s.local.open(stay), age)
		setCookie(w, stepCookie, "", -1)
		s.record(AuditEntry{Who: p.ID, Area: areaPeople, What: "Signed in on the local address from " + remoteAddr(r).String()})
		if st.made {
			s.retireShared(p.ID)
		}
		s.afterSignin(w, r)
		return
	case "setup":
		if st.secret == "" {
			st.secret = people.NewSecret()
			s.local.keep(id, st)
		}
		v.setup(st.secret, s.serverName(), p.ID)
	}
	s.signPage(w, code, v)
}

func (v *signView) setup(secret, server, id string) {
	if c, err := qr.Encode(people.URI(secret, "CirrusUX", id+" on "+server)); err == nil {
		v.QR = c.SVG()
	}
	v.Secret = spaced(secret)
}

// spaced breaks a secret into fours, for typing.
func spaced(s string) string {
	var b strings.Builder
	for i, c := range s {
		if i > 0 && i%4 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(c)
	}
	return b.String()
}

func (s *Server) stepPost(w http.ResponseWriter, r *http.Request) {
	if !s.signForm(w, r) {
		return
	}
	id, st, ok := s.local.step(r)
	p, live := s.current(st)
	if !ok || !live {
		s.signinForm(w, r, http.StatusUnauthorized, "That took too long. Sign in again.", "")
		return
	}
	bad := func(code int, msg string) { s.showStep(w, r, id, st, p, code, msg) }
	from := remoteAddr(r)
	switch s.stage(st, p) {
	case "code":
		wait, left, good, err := s.try(r, p.ID, func() (bool, error) { return s.people.UseCode(p.ID, r.PostForm.Get("code")) })
		if wait > 0 {
			s.refusedLocal(r, false, p.ID, "too many wrong tries")
			s.tooMany(w, r, wait, p.ID)
			return
		}
		if err != nil {
			slog.Error("sign-in", "err", err)
			bad(http.StatusInternalServerError, "Something went wrong. See the gateway's log.")
			return
		}
		if !good {
			s.refusedLocal(r, false, p.ID, "wrong two-step code")
			msg := "Wrong or expired code."
			if left > 0 {
				msg += fmt.Sprintf(" %s left, %s.", count(left, "try", "tries"), afterLastTry(s.people.Rules().Wrong))
			}
			bad(http.StatusUnauthorized, msg)
			return
		}
		st.coded = true
	case "setup":
		if st.secret == "" { // they never saw the page that makes one
			bad(http.StatusBadRequest, "Add CirrusUX to your authenticator app first, then type the code it shows.")
			return
		}
		n := people.CheckCode(st.secret, r.PostForm.Get("code"), 0, time.Now())
		if n == 0 {
			bad(http.StatusUnauthorized, "Wrong code. Type the one the app shows now.")
			return
		}
		codes, hashes := people.NewRecoveryCodes()
		if err := s.people.Update(p.ID, func(p *people.Person) error {
			if p.TOTP != nil {
				return errors.New("two-step sign-in is already on")
			}
			p.TOTP = &people.TOTP{Secret: st.secret, Last: n, Recovery: hashes}
			return nil
		}); err != nil {
			bad(http.StatusConflict, sentence(err.Error()))
			return
		}
		st.coded, st.codes, st.secret = true, codes, ""
		s.record(AuditEntry{Who: p.ID, Area: areaPeople, What: "Turned on two-step sign-in"})
	case "recovery":
		if r.PostForm.Get("saved") != "1" {
			bad(http.StatusBadRequest, "Save the codes first, then tick the box.")
			return
		}
		st.codes = nil
	case "password":
		pw, err := newPassword(r)
		if err == nil && verifyLocalPassword(p.Password, r.PostForm.Get("new")) {
			err = errors.New("that is the password you were given: choose another")
		}
		if err != nil {
			bad(http.StatusBadRequest, sentence(err.Error()))
			return
		}
		if err := s.people.Update(p.ID, func(p *people.Person) error { p.Password, p.MustChange = pw, false; return nil }); err != nil {
			bad(http.StatusInternalServerError, sentence(err.Error()))
			return
		}
		st.tag = passwordTag(pw)
		s.record(AuditEntry{Who: p.ID, Area: areaPeople, What: "Chose a password of their own"})
	}
	s.local.passed(from, p.ID)
	s.local.keep(id, st)
	http.Redirect(w, r, "/signin/next", http.StatusSeeOther)
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// newPassword is the hash of a password typed twice.
func newPassword(r *http.Request) (string, error) {
	if r.PostForm.Get("new") != r.PostForm.Get("again") {
		return "", errors.New("the two passwords aren't the same")
	}
	return HashLocalPassword(r.PostForm.Get("new"))
}
