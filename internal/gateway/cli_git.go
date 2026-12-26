package gateway

import (
	"net/http"
	"strings"
	"time"

	"cirrusux/internal/githost"
	"cirrusux/internal/people"
)

// Git signed in by the command line tool (docs/CLI.md). Git asks the tool
// for a password, and the tool asks here for a pass: good for /git/ only,
// for an hour, and for as long as its key has full access. So git, and
// whatever else on that computer keeps git's passwords, never has the key.

const (
	gitPassPrefix = "cxw_"
	gitPassFor    = time.Hour
	maxGitPasses  = 1000
)

type gitPass struct {
	key  string // the CLIKey's ID
	ends time.Time
}

func (s *Server) cliGitPass(w http.ResponseWriter, r *http.Request) {
	k, ok := cliKeyOf(r)
	if !ok {
		http.Error(w, "This is for the command line tool", http.StatusForbidden)
		return
	}
	if s.git == nil {
		gitError(w, errGitOff())
		return
	}
	secret, ends := s.cli.pass(k)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, map[string]any{"username": "cirrusux", "password": secret, "expires": ends, "url": s.cloneBase(r)})
}

// pass makes a pass for git. They are kept in memory: after a restart the
// tool gets another.
func (st *cliStore) pass(k CLIKey) (string, time.Time) {
	secret := newMCPSecret(gitPassPrefix)
	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.now()
	soonest := ""
	for h, p := range st.passes {
		if !now.Before(p.ends) {
			delete(st.passes, h)
		} else if soonest == "" || p.ends.Before(st.passes[soonest].ends) {
			soonest = h
		}
	}
	if len(st.passes) >= maxGitPasses {
		delete(st.passes, soonest)
	}
	ends := now.Add(gitPassFor).UTC()
	st.passes[hashToken(secret)] = gitPass{k.ID, ends}
	return secret, ends
}

// ofPass is the key behind a pass, if both still count.
func (st *cliStore) ofPass(secret string) (CLIKey, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.now()
	p, ok := st.passes[hashToken(secret)]
	if !ok || !now.Before(p.ends) {
		return CLIKey{}, false
	}
	for _, k := range st.keys {
		if k.ID == p.key {
			return k, k.May == mcpFull && !k.ended(now)
		}
	}
	return CLIKey{}, false
}

// gitByPass signs a git client in with a pass. ok is false when what it
// brought isn't one.
func (s *Server) gitByPass(secret string) (c gitCaller, ok bool, err error) {
	if !strings.HasPrefix(secret, gitPassPrefix) {
		return gitCaller{}, false, nil
	}
	k, good := s.cli.ofPass(secret)
	a, still := s.accessNow(k.Owner)
	if !good || !still || !a.At(people.Code, people.Look) {
		return gitCaller{}, true, githost.Errf(githost.CodeBadToken, "This sign-in ended. Try again, or run cirrusux login")
	}
	c, err = s.gitAs(a, `command line "`+k.Name+`" of `+a.ID, true, "")
	c.key = &k
	return c, true, err
}
