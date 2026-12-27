package gateway

import (
	"cmp"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"cirrusux/internal/seal"
)

// Connected apps (docs/MCP.md): programs on somebody's computer whose
// language model may use this server. Each has a connection of its own that
// the owner approved, kept in mcp.json with only the hashes of its keys.

// What a connection may do.
const (
	mcpLook = "look" // read what the panel knows
	mcpFull = "full" // act on the server too, commands included
)

// MCPApp is one connected app.
type MCPApp struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Owner string `json:"owner"`
	May   string `json:"may"`
	// Client is the hash of the client id it signed in with; empty for an
	// app that was given a key by hand.
	Client   string     `json:"client,omitempty"`
	Created  time.Time  `json:"created"`
	LastUsed *time.Time `json:"lastUsed,omitempty"`
	// Expires is when it stops working. For an app that signed in, each
	// renewal moves it on; nil is never.
	Expires *time.Time `json:"expires,omitempty"`

	// Access is the hash of what it sends with each request, and AccessEnds
	// when that has to be renewed (never, for a key).
	Access     string     `json:"access"`
	AccessEnds *time.Time `json:"accessEnds,omitempty"`
	// Refresh renews it, once; Spent is the one before, and when it went.
	Refresh string    `json:"refresh,omitempty"`
	Spent   string    `json:"spent,omitempty"`
	SpentAt time.Time `json:"spentAt,omitzero"`
}

type mcpDoc struct {
	On bool `json:"on"`
	// Account is the server's account commands run as; empty is none.
	Account string `json:"account"`
	// Secret signs client ids (mcp_oauth.go).
	Secret string   `json:"secret"`
	Apps   []MCPApp `json:"apps"`
}

const (
	mcpKeyPrefix     = "cxm_"
	mcpRefreshPrefix = "cxr_"
	mcpAccessFor     = time.Hour
	mcpIdleFor       = 30 * 24 * time.Hour // a signed-in app unused this long signs in again
	// mcpSpentGrace is how long a spent renewal still works: an answer can
	// get lost, and one app can run twice.
	mcpSpentGrace = 30 * time.Second
	maxMCPApps    = 50
)

func (d *mcpDoc) each(f eachSecret) { f("mcp/secret", &d.Secret) }

type mcpStore struct {
	path string
	box  *seal.Box
	now  func() time.Time
	mu   sync.Mutex
	doc  mcpDoc
	// calls counts each app's requests in the current minute.
	calls  map[string]int
	minute time.Time
	broken error
}

func openMCP(path string, box *seal.Box) *mcpStore {
	st := &mcpStore{path: path, box: box, now: time.Now, calls: map[string]int{}}
	if err := readSealed(box, path, &st.doc, (*mcpDoc).each); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Error("connected apps: not readable, so none can connect; the file is left as it is", "err", err)
		st.doc, st.broken = mcpDoc{}, err
	}
	return st
}

func (st *mcpStore) read() mcpDoc {
	st.mu.Lock()
	defer st.mu.Unlock()
	d := st.doc
	d.Apps = slices.Clone(d.Apps)
	return d
}

func (st *mcpStore) change(f func(*mcpDoc) error) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.changeLocked(f)
}

func (st *mcpStore) changeLocked(f func(*mcpDoc) error) error {
	if st.broken != nil {
		return errors.New("the gateway can't read its list of connected apps (mcp.json): its log says why")
	}
	next := st.doc
	next.Apps = slices.Clone(next.Apps)
	if err := f(&next); err != nil {
		return err
	}
	if err := writeSealed(st.box, st.path, next, (*mcpDoc).each); err != nil {
		return err
	}
	st.doc = next
	return nil
}

func newMCPSecret(prefix string) string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return prefix + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
}

func newMCPID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// cleanAppName is an app's name as it may be shown: one short line.
func cleanAppName(s string) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return r < ' ' || r == 0x7f || r >= 0x2028 && r <= 0x202e || r >= 0x2066 && r <= 0x2069
	}), " ")
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > 60 {
		s = string([]rune(s)[:60])
	}
	return s
}

func addMCPApp(d *mcpDoc, a MCPApp) error {
	if len(d.Apps) >= maxMCPApps {
		return errors.New("that is as many apps as the panel keeps: disconnect one first")
	}
	d.Apps = append(d.Apps, a)
	return nil
}

// addKey connects an app by a key somebody pastes into it. days is how
// long it works, 0 for no end.
func (st *mcpStore) addKey(owner, name, may string, days int) (string, MCPApp, error) {
	name = cleanAppName(name)
	if name == "" {
		return "", MCPApp{}, errors.New("give the app a name")
	}
	if may != mcpLook && may != mcpFull {
		return "", MCPApp{}, errors.New("pick what the app may do")
	}
	if days < 0 || days > maxTokenDays {
		return "", MCPApp{}, errors.New("a key lasts up to ten years, or has no end date")
	}
	secret := newMCPSecret(mcpKeyPrefix)
	a := MCPApp{ID: newMCPID(), Name: name, Owner: owner, May: may, Created: st.now().UTC(), Access: hashToken(secret)}
	if days > 0 {
		end := a.Created.AddDate(0, 0, days)
		a.Expires = &end
	}
	err := st.change(func(d *mcpDoc) error { return addMCPApp(d, a) })
	return secret, a, err
}

// mcpTokens is what an app that signed in is given.
type mcpTokens struct{ Access, Refresh string }

func (st *mcpStore) fresh(a *MCPApp) mcpTokens {
	t := mcpTokens{newMCPSecret(mcpKeyPrefix), newMCPSecret(mcpRefreshPrefix)}
	now := st.now().UTC()
	ends, idle := now.Add(mcpAccessFor), now.Add(mcpIdleFor)
	a.Access, a.AccessEnds, a.Refresh, a.Expires = hashToken(t.Access), &ends, hashToken(t.Refresh), &idle
	return t
}

// signIn connects an app the owner has just approved. The same app
// signing in again takes the place of its last connection.
func (st *mcpStore) signIn(owner, name, client, may string) (mcpTokens, MCPApp, error) {
	a := MCPApp{ID: newMCPID(), Name: cmp.Or(cleanAppName(name), "An app without a name"), Owner: owner, May: may, Client: client, Created: st.now().UTC()}
	t := st.fresh(&a)
	err := st.change(func(d *mcpDoc) error {
		if !d.On {
			return errMCPOff
		}
		d.Apps = slices.DeleteFunc(d.Apps, func(x MCPApp) bool { return x.Client == client && x.Owner == owner })
		return addMCPApp(d, a)
	})
	return t, a, err
}

var (
	errMCPOff     = errors.New("connecting apps is switched off")
	errMCPRefresh = errors.New("this renewal isn't accepted: sign in again")
)

// renew swaps a renewal for new tokens. One used a second time may have
// been stolen, so that ends the connection.
func (st *mcpStore) renew(refresh, client string) (mcpTokens, MCPApp, error) {
	h := hashToken(refresh)
	var t mcpTokens
	var out MCPApp
	stolen := false
	err := st.change(func(d *mcpDoc) error {
		now := st.now()
		i := slices.IndexFunc(d.Apps, func(a MCPApp) bool {
			return a.Refresh != "" && (sameHash(h, a.Refresh) || a.Spent != "" && sameHash(h, a.Spent))
		})
		if !d.On || i < 0 || d.Apps[i].Client != client || d.Apps[i].ended(now) {
			return errMCPRefresh
		}
		a := &d.Apps[i]
		if !sameHash(h, a.Refresh) && now.Sub(a.SpentAt) > mcpSpentGrace {
			out, stolen = *a, true
			d.Apps = slices.Delete(d.Apps, i, i+1)
			return nil
		}
		a.Spent, a.SpentAt = a.Refresh, now.UTC()
		t = st.fresh(a)
		out = *a
		return nil
	})
	if err == nil && stolen {
		err = errMCPStolen
	}
	return t, out, err
}

var errMCPStolen = errors.New("this renewal was used before, so the connection has been ended: sign in again")

func (a MCPApp) ended(now time.Time) bool { return a.Expires != nil && !now.Before(*a.Expires) }

func sameHash(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// check finds the app a request's token belongs to. Last use is saved at
// most once a minute.
func (st *mcpStore) check(secret string) (MCPApp, bool) {
	if !strings.HasPrefix(secret, mcpKeyPrefix) || len(secret) > 100 {
		return MCPApp{}, false
	}
	h := hashToken(secret)
	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.now().UTC()
	for _, a := range st.doc.Apps {
		if !sameHash(h, a.Access) {
			continue
		}
		if !st.doc.On || a.ended(now) || a.AccessEnds != nil && !now.Before(*a.AccessEnds) {
			return MCPApp{}, false
		}
		if a.LastUsed == nil || now.Sub(*a.LastUsed) >= time.Minute {
			if err := st.changeLocked(func(d *mcpDoc) error {
				i := slices.IndexFunc(d.Apps, func(x MCPApp) bool { return x.ID == a.ID })
				d.Apps[i].LastUsed = &now
				return nil
			}); err != nil {
				slog.Warn("connected apps", "err", err)
			}
		}
		return a, true
	}
	return MCPApp{}, false
}

// knows reports a token that is an app's, if perhaps past its time: apps
// find out that way that they have to renew it.
func (st *mcpStore) knows(secret string) bool {
	h := hashToken(secret)
	return slices.ContainsFunc(st.read().Apps, func(a MCPApp) bool { return sameHash(h, a.Access) })
}

const mcpPerMinute = 120

// allowed counts a request, and reports whether the app may make it now.
func (st *mcpStore) allowed(id string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if m := st.now().Truncate(time.Minute); !m.Equal(st.minute) {
		st.minute, st.calls = m, map[string]int{}
	}
	st.calls[id]++
	return st.calls[id] <= mcpPerMinute
}

// dropOwner disconnects a removed person's apps.
func (st *mcpStore) dropOwner(who string) {
	if err := st.change(func(d *mcpDoc) error {
		d.Apps = slices.DeleteFunc(d.Apps, func(a MCPApp) bool { return a.Owner == who })
		return nil
	}); err != nil {
		slog.Warn("connected apps", "err", err)
	}
}
