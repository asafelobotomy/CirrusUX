package gateway

import (
	"errors"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/fsutil"
)

// Keys of the command line tool, cirrusux (docs/CLI.md). Each computer or
// script has one of its own, kept in cli.json as a hash. They are a kind
// apart from the keys of connected apps, which never open the panel's API.

// CLIKey is one computer or script that may use the tool.
type CLIKey struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Owner string `json:"owner"`
	May   string `json:"may"` // mcpLook or mcpFull
	Hash  string `json:"hash"`
	// SignedIn: it was let in through the browser (cirrusux login), rather
	// than made by hand. Its end moves on as it is used.
	SignedIn bool       `json:"signedIn,omitempty"`
	Created  time.Time  `json:"created"`
	LastUsed *time.Time `json:"lastUsed,omitempty"`
	Expires  *time.Time `json:"expires,omitempty"` // nil is never
}

const (
	cliKeyPrefix = "cxl_"
	cliIdleFor   = 30 * 24 * time.Hour // a signed-in computer unused this long signs in again
	maxCLIKeys   = 50
)

type cliStore struct {
	path   string
	now    func() time.Time
	mu     sync.Mutex
	keys   []CLIKey
	broken error
	// going are the requests under way, by key, so cutting a key off ends
	// them too.
	going map[string]map[int]func()
	next  int
	// passes are git's, by the hash of their secret (cli_git.go).
	passes map[string]gitPass
}

func openCLI(path string) *cliStore {
	st := &cliStore{path: path, now: time.Now, going: map[string]map[int]func(){}, passes: map[string]gitPass{}}
	if err := readFileJSON(path, &st.keys); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Error("command line keys: not readable, so none works; the file is left as it is", "err", err)
		st.keys, st.broken = nil, err
	}
	return st
}

func (st *cliStore) list() []CLIKey {
	st.mu.Lock()
	defer st.mu.Unlock()
	return slices.Clone(st.keys)
}

// change saves what f makes of the keys. The caller holds the lock.
func (st *cliStore) change(f func([]CLIKey) ([]CLIKey, error)) error {
	if st.broken != nil {
		return errors.New("the gateway can't read its list of command line keys (cli.json): its log says why")
	}
	next, err := f(slices.Clone(st.keys))
	if err != nil {
		return err
	}
	if err := fsutil.WriteJSON(st.path, next, 0o600); err != nil {
		return err
	}
	st.keys = next
	return nil
}

// add makes a key. days is how long it works, 0 for no end; one that was
// signed in for ends when it goes unused instead.
func (st *cliStore) add(owner, name, may string, days int, signedIn bool) (string, CLIKey, error) {
	name = cleanAppName(name)
	switch {
	case name == "":
		return "", CLIKey{}, errors.New("give the key a name, such as the computer's")
	case may != mcpLook && may != mcpFull:
		return "", CLIKey{}, errors.New("pick what the key may do")
	case days < 0 || days > maxTokenDays:
		return "", CLIKey{}, errors.New("a key lasts up to ten years, or has no end date")
	}
	secret := newMCPSecret(cliKeyPrefix)
	now := st.now().UTC()
	k := CLIKey{ID: newMCPID(), Name: name, Owner: owner, May: may, Hash: hashToken(secret), SignedIn: signedIn, Created: now}
	if signedIn {
		end := now.Add(cliIdleFor)
		k.Expires = &end
	} else if days > 0 {
		end := now.AddDate(0, 0, days)
		k.Expires = &end
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	err := st.change(func(list []CLIKey) ([]CLIKey, error) {
		// Computers whose sign-in ran out leave room for new ones.
		list = slices.DeleteFunc(list, func(x CLIKey) bool { return x.SignedIn && x.ended(now) })
		if len(list) >= maxCLIKeys {
			return nil, errors.New("that is as many command line keys as the panel keeps: remove one first")
		}
		return append(list, k), nil
	})
	return secret, k, err
}

func (k CLIKey) ended(now time.Time) bool { return k.Expires != nil && !now.Before(*k.Expires) }

// check finds the key a request brings. Last use, and with it the end of a
// signed-in one, is saved at most once a minute.
func (st *cliStore) check(secret string) (CLIKey, bool) {
	if !strings.HasPrefix(secret, cliKeyPrefix) || len(secret) > 100 {
		return CLIKey{}, false
	}
	h := hashToken(secret)
	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.now().UTC()
	i := slices.IndexFunc(st.keys, func(k CLIKey) bool { return sameHash(h, k.Hash) })
	if i < 0 || st.keys[i].ended(now) {
		return CLIKey{}, false
	}
	if last := st.keys[i].LastUsed; last == nil || now.Sub(*last) >= time.Minute {
		if err := st.change(func(list []CLIKey) ([]CLIKey, error) {
			list[i].LastUsed = &now
			if list[i].SignedIn {
				end := now.Add(cliIdleFor)
				list[i].Expires = &end
			}
			return list, nil
		}); err != nil {
			slog.Warn("command line keys", "err", err)
		}
	}
	return st.keys[i], true
}

var errNoCLIKey = errors.New("that key isn't there any more")

// setMay changes what a key may do, and ends what it has going.
func (st *cliStore) setMay(id, may string) (CLIKey, error) {
	if may != mcpLook && may != mcpFull {
		return CLIKey{}, errors.New("pick what the key may do")
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	var k CLIKey
	err := st.change(func(list []CLIKey) ([]CLIKey, error) {
		i := slices.IndexFunc(list, func(x CLIKey) bool { return x.ID == id })
		if i < 0 {
			return nil, errNoCLIKey
		}
		list[i].May = may
		k = list[i]
		return list, nil
	})
	if err == nil && may != mcpFull {
		st.stop(id)
	}
	return k, err
}

// remove cuts off every key that gone picks, and what they have going.
func (st *cliStore) remove(gone func(CLIKey) bool) ([]CLIKey, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	var out []CLIKey
	for _, k := range st.keys {
		if gone(k) {
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	if err := st.change(func(list []CLIKey) ([]CLIKey, error) { return slices.DeleteFunc(list, gone), nil }); err != nil {
		return nil, err
	}
	for _, k := range out {
		st.stop(k.ID)
	}
	return out, nil
}

// begin notes a request under way. It fails if the key was cut off, or
// may do less, since the request was let in.
func (st *cliStore) begin(k CLIKey, cancel func()) (done func(), ok bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if !slices.ContainsFunc(st.keys, func(x CLIKey) bool { return x.ID == k.ID && x.May == k.May }) {
		return nil, false
	}
	if st.going[k.ID] == nil {
		st.going[k.ID] = map[int]func(){}
	}
	st.next++
	n := st.next
	st.going[k.ID][n] = cancel
	return func() {
		st.mu.Lock()
		defer st.mu.Unlock()
		delete(st.going[k.ID], n)
		if len(st.going[k.ID]) == 0 {
			delete(st.going, k.ID)
		}
	}, true
}

// stop ends a key's requests. The caller holds the lock.
func (st *cliStore) stop(id string) {
	for _, cancel := range st.going[id] {
		cancel()
	}
}
