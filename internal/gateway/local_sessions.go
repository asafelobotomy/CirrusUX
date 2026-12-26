package gateway

import (
	"crypto/rand"
	"encoding/base64"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"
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
	maxSessions  = 100
)

type localSession struct {
	Created  time.Time `json:"created"`
	LastSeen time.Time `json:"lastSeen"`
	// Password is passwordTag of the password it signed in with.
	Password string `json:"password"`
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

	mu       sync.Mutex
	sessions map[string]localSession // by hashToken(cookie)
	fails    map[netip.Prefix]failState
	pw       struct {
		mod    time.Time
		size   int64
		stored string
	}
	// checking lets one password check run at a time: each costs a few
	// hundred milliseconds of CPU on purpose.
	checking sync.Mutex
}

func newLocalAuth(cfg LocalConfig, dataDir string) *localAuth {
	a := &localAuth{
		cfg: cfg, now: time.Now,
		pwPath:   filepath.Join(dataDir, localPasswordFile),
		sesPath:  filepath.Join(dataDir, sessionsFile),
		sessions: map[string]localSession{},
		fails:    map[netip.Prefix]failState{},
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

// HasPassword reports whether one has been set.
func (a *localAuth) HasPassword() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, err := a.password()
	return err == nil
}

// session returns who a cookie signs in, or "".
func (a *localAuth) session(cookie string) string {
	if cookie == "" || len(cookie) > 100 {
		return ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	stored, err := a.password()
	if err != nil {
		return ""
	}
	id := hashToken(cookie)
	s, ok := a.sessions[id]
	if !ok {
		return ""
	}
	now := a.now()
	if s.Password != passwordTag(stored) || now.Sub(s.LastSeen) > sessionIdle || now.Sub(s.Created) > sessionMax {
		delete(a.sessions, id)
		a.save()
		return ""
	}
	if now.Sub(s.LastSeen) > time.Hour { // saved now and then, not on every request
		s.LastSeen = now
		a.sessions[id] = s
		a.save()
	}
	return a.cfg.User
}

// signIn checks a password and, if it is right, returns a new session's
// cookie. A wrong one counts against the address it came from, which after
// a few must wait before it tries again: wait says how long.
func (a *localAuth) signIn(from netip.Addr, pw string) (cookie string, wait time.Duration, err error) {
	a.mu.Lock()
	stored, err := a.password()
	a.mu.Unlock()
	if err != nil {
		return "", 0, err
	}
	a.checking.Lock()
	k := failKey(from)
	a.mu.Lock()
	wait = a.fails[k].until.Sub(a.now())
	a.mu.Unlock()
	if wait > 0 {
		a.checking.Unlock()
		return "", wait, nil
	}
	ok := verifyLocalPassword(stored, pw)
	a.checking.Unlock()

	a.mu.Lock()
	defer a.mu.Unlock()
	if !ok {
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
		return "", 0, nil
	}
	delete(a.fails, k)
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", 0, err
	}
	cookie = base64.RawURLEncoding.EncodeToString(b)
	now := a.now()
	a.prune(now)
	a.sessions[hashToken(cookie)] = localSession{Created: now, LastSeen: now, Password: passwordTag(stored)}
	a.save()
	return cookie, 0, nil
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
