package gateway

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"time"
)

// The steps between a right password and a session, kept by a cookie.

// signStep is someone who has given a right password and isn't done.
type signStep struct {
	person  string
	tag     string // of the password they gave
	started time.Time
	trust   bool
	coded   bool
	made    bool     // the owner has just made this account (people_own.go)
	secret  string   // for the authenticator app being set up
	codes   []string // recovery codes they are looking at
}

// afterLastTry says what follows the last wrong try, as the rules have it.
func afterLastTry(rule string) string {
	switch rule {
	case "lock":
		return "then the account is locked"
	case "1h":
		return "then you wait an hour"
	}
	return "then you wait 5 minutes"
}

func newSecret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// begin remembers a step and returns its cookie.
func (a *localAuth) begin(st *signStep) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	oldest := ""
	for id, x := range a.steps {
		if now.Sub(x.started) > stepTime {
			delete(a.steps, id)
		} else if oldest == "" || x.started.Before(a.steps[oldest].started) {
			oldest = id
		}
	}
	if len(a.steps) >= maxSteps {
		delete(a.steps, oldest)
	}
	c := newSecret()
	st.started = now
	a.steps[hashToken(c)] = st
	return c
}

// step finds the browser's step; the caller gets a copy to change and keep.
func (a *localAuth) step(r *http.Request) (string, signStep, bool) {
	c, err := r.Cookie(stepCookie)
	if err != nil {
		return "", signStep{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	id := hashToken(c.Value)
	st, ok := a.steps[id]
	if !ok || a.now().Sub(st.started) > stepTime {
		return "", signStep{}, false
	}
	return id, *st, true
}

func (a *localAuth) keep(id string, st signStep) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.steps[id]; ok {
		a.steps[id] = &st
	}
}

func (a *localAuth) drop(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.steps, id)
}
