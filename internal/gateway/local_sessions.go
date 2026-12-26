package gateway

import (
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"

	"cirrusux/internal/people"
)

// Sign-ins on the local address (local.go). A session is a random cookie;
// only its SHA-256 is kept, in CIRRUS_DATA_DIR/local-sessions.json, so a
// restart doesn't sign anyone out and the file gives nobody a way in.

const (
	sessionIdle  = 7 * 24 * time.Hour  // unused this long, it ends
	sessionMax   = 30 * 24 * time.Hour // and it ends this long after sign-in regardless
	sessionsFile = "local-sessions.json"
	failsFree    = 5                // wrong passwords before waits begin
	failWaitMax  = 15 * time.Minute // the longest wait
	maxSessions  = 500
	// untrustedStay is how long a person stays signed in on a device they
	// didn't say to remember.
	untrustedStay = 12 * time.Hour
)

type localSession struct {
	Created  time.Time `json:"created"`
	LastSeen time.Time `json:"lastSeen"`
	// Password is passwordTag of the password it signed in with.
	Password string `json:"password"`
	// Person is who signed in; empty is the shared password.
	Person string `json:"person,omitempty"`
	// Coded: they gave a second step too.
	Coded bool `json:"coded,omitempty"`
	// Trusted: the person asked for this device to stay signed in.
	Trusted bool `json:"trusted,omitempty"`
}

type failState struct {
	n     int
	until time.Time
}

type localAuth struct {
	cfg     LocalConfig
	pwPath  string
	sesPath string
	now     func() time.Time
	people  *people.Store

	mu       sync.Mutex
	sessions map[string]localSession // by hashToken(cookie)
	fails    map[netip.Prefix]failState
	// names counts wrong tries for each account, wherever they come from.
	names map[string]failState
	// steps are people part way through signing in (signin.go).
	steps map[string]*signStep
	pw    struct {
		mod    time.Time
		size   int64
		stored string
	}
	// trying lets one sign-in be checked at a time: each costs a few
	// hundred milliseconds of CPU on purpose.
	trying sync.Mutex
	dummy  string // a hash of nothing anyone knows
}

func newLocalAuth(cfg LocalConfig, dataDir string, st *people.Store) *localAuth {
	a := &localAuth{
		cfg: cfg, now: time.Now, people: st,
		pwPath:   filepath.Join(dataDir, localPasswordFile),
		sesPath:  filepath.Join(dataDir, sessionsFile),
		sessions: map[string]localSession{},
		fails:    map[netip.Prefix]failState{},
		names:    map[string]failState{},
		steps:    map[string]*signStep{},
	}
	_ = readFileJSON(a.sesPath, &a.sessions)
	return a
}

// password returns the stored password, read again when its file changed.
// Call with mu held.
func (a *localAuth) password() (string, error) {
	fi, err := os.Stat(a.pwPath)
	if err != nil {
		a.pw.stored = ""
		return readLocalPassword(a.pwPath)
	}
	if a.pw.stored == "" || !fi.ModTime().Equal(a.pw.mod) || fi.Size() != a.pw.size {
		s, err := readLocalPassword(a.pwPath)
		if err != nil {
			return "", err
		}
		a.pw.stored, a.pw.mod, a.pw.size = s, fi.ModTime(), fi.Size()
	}
	return a.pw.stored, nil
}

// sharedOn reports whether the shared password works: there is one, and it
// isn't the one an owner turned off. A new one, which only root can set,
// works again, so the server's owner always has a way back in.
func (a *localAuth) sharedOn(off string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	stored, err := a.password()
	return err == nil && passwordTag(stored) != off
}

// valid reports whether a session still counts. Call with mu held, and p
// as Get returned it for a person's session.
func (a *localAuth) valid(s localSession, p people.Person, rules people.Rules, sharedOff string) bool {
	now := a.now()
	if s.Person == "" {
		stored, err := a.password()
		return err == nil && passwordTag(stored) != sharedOff && s.Password == passwordTag(stored) &&
			now.Sub(s.LastSeen) <= sessionIdle && now.Sub(s.Created) <= sessionMax
	}
	stay := untrustedStay
	if s.Trusted {
		stay = time.Duration(rules.StayHours) * time.Hour
	}
	return p.ID == s.Person && p.Password != "" && !p.Locked && !p.MustChange && rules.Password && s.Password == passwordTag(p.Password) &&
		(s.Coded || p.TOTP == nil && !rules.NeedsCode(p.Role)) && now.Sub(s.Created) <= stay
}

// session returns who a cookie signs in: a person's sign-in name, or the
// shared password's user. Whether that person may still be here is for the
// caller to ask.
func (a *localAuth) session(cookie string) string {
	if cookie == "" || len(cookie) > 100 {
		return ""
	}
	id := hashToken(cookie)
	a.mu.Lock()
	s, ok := a.sessions[id]
	a.mu.Unlock()
	if !ok {
		return ""
	}
	p, _ := a.people.Get(s.Person)
	rules, off := a.people.Rules(), a.people.SharedOff()
	a.mu.Lock()
	defer a.mu.Unlock()
	if s, ok = a.sessions[id]; !ok {
		return ""
	}
	if !a.valid(s, p, rules, off) {
		delete(a.sessions, id)
		a.save()
		return ""
	}
	if now := a.now(); now.Sub(s.LastSeen) > time.Hour { // saved now and then, not on every request
		s.LastSeen = now
		a.sessions[id] = s
		a.save()
	}
	if s.Person == "" {
		return a.cfg.User
	}
	return s.Person
}

// open starts a session and returns its cookie.
func (a *localAuth) open(s localSession) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	cookie := newSecret()
	now := a.now()
	a.prune(now)
	s.Created, s.LastSeen = now, now
	a.sessions[hashToken(cookie)] = s
	a.save()
	return cookie
}

// waiting is how long an address, or an account, must wait before it can
// try again.
func (a *localAuth) waiting(from netip.Addr, name string) time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	return max(a.fails[failKey(from)].until.Sub(now), a.names[name].until.Sub(now), 0)
}

// failed counts a wrong try against the address it came from and against
// the account it was for (name, unless empty). locked reports that the
// account has had its five and is to be locked.
func (a *localAuth) failed(from netip.Addr, name, rule string) (left int, locked bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	k := failKey(from)
	f := a.fails[k]
	f.n++
	if f.n >= failsFree {
		wait := 30 * time.Second << min(f.n-failsFree, 5)
		f.until = a.now().Add(min(wait, failWaitMax))
	}
	a.fails[k] = f
	if len(a.fails) > 10_000 {
		a.fails = map[netip.Prefix]failState{k: f} // bounded, whatever comes
	}
	if name == "" {
		return 0, false
	}
	n := a.names[name] // only of accounts there are, so bounded by them
	n.n++
	if n.n >= failsFree {
		wait := time.Hour
		if rule == "5min" {
			wait = 5 * time.Minute
		}
		n = failState{until: a.now().Add(wait)}
		a.names[name] = n
		return 0, rule == "lock"
	}
	a.names[name] = n
	return failsFree - n.n, false
}

// passed forgets the wrong tries before a right one.
func (a *localAuth) passed(from netip.Addr, name string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.fails, failKey(from))
	delete(a.names, name)
}

// forgive forgets an account's wrong tries.
func (a *localAuth) forgive(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.names, name)
}

// sharedTag names the shared password there is now, or "".
func (a *localAuth) sharedTag() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	stored, err := a.password()
	if err != nil {
		return ""
	}
	return passwordTag(stored)
}

// check compares a password with its stored form. Call with trying held.
// Without one to compare with it takes as long all the same, so the time doesn't
// tell which names there are.
func (a *localAuth) check(stored, pw string) bool {
	if stored == "" {
		if a.dummy == "" {
			a.dummy, _ = HashLocalPassword(newSecret())
		}
		verifyLocalPassword(a.dummy, pw)
		return false
	}
	return verifyLocalPassword(stored, pw)
}

// shared is the shared password's stored form, or "" when it is off.
func (a *localAuth) shared() string {
	off := a.people.SharedOff()
	a.mu.Lock()
	defer a.mu.Unlock()
	stored, err := a.password()
	if err != nil || passwordTag(stored) == off {
		return ""
	}
	return stored
}

// signOutAll ends a person's sessions, but for one cookie's, which goes on
// under tag, the password's new one.
func (a *localAuth) signOutAll(person, keep, tag string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for id, s := range a.sessions {
		if s.Person != person {
			continue
		}
		if keep != "" && id == hashToken(keep) {
			s.Password = tag
			a.sessions[id] = s
			continue
		}
		delete(a.sessions, id)
	}
	a.save()
}

// coded notes that the holder of a cookie has just given a code.
func (a *localAuth) coded(cookie string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s, ok := a.sessions[hashToken(cookie)]; ok {
		s.Coded = true
		a.sessions[hashToken(cookie)] = s
		a.save()
	}
}

// signOut ends the session a cookie belongs to.
func (a *localAuth) signOut(cookie string) {
	if cookie == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	id := hashToken(cookie)
	if _, ok := a.sessions[id]; ok {
		delete(a.sessions, id)
		a.save()
	}
}

// prune drops ended sessions, and the oldest past maxSessions. Call with
// mu held.
func (a *localAuth) prune(now time.Time) {
	var oldest string
	for id, s := range a.sessions {
		if now.Sub(s.LastSeen) > sessionIdle || now.Sub(s.Created) > sessionMax {
			delete(a.sessions, id)
		} else if oldest == "" || s.Created.Before(a.sessions[oldest].Created) {
			oldest = id
		}
	}
	if len(a.sessions) >= maxSessions && oldest != "" {
		delete(a.sessions, oldest)
	}
}

func (a *localAuth) save() { _ = writeFileJSON(a.sesPath, a.sessions) }

// failKey groups an IPv6 address with the rest of its /64, which one
// machine can use all of.
func failKey(a netip.Addr) netip.Prefix {
	a = a.Unmap()
	if a.Is6() {
		p, _ := a.Prefix(64)
		return p
	}
	return netip.PrefixFrom(a, 32)
}
