package gateway

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/hex"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"cirrusux/internal/githost"
)

// Personal access tokens let git sign in where the identity header can't
// reach it (a reverse proxy's login page, scripts). Only a SHA-256 of
// each secret is kept.

type GitToken struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Owner    string     `json:"owner"`
	Scope    string     `json:"scope"` // read or read-write
	Hash     string     `json:"hash,omitempty"`
	Created  time.Time  `json:"created"`
	LastUsed *time.Time `json:"lastUsed,omitempty"`
	// Repo limits the token to one repository; empty reaches them all.
	Repo string `json:"repo,omitempty"`
	// Expires is when the token stops working; nil is never.
	Expires *time.Time `json:"expires,omitempty"`
}

// maxTokenDays is the longest a token with an end date can last.
const maxTokenDays = 3650

type gitTokenStore struct {
	path string
	now  func() time.Time
	mu   sync.Mutex
	list []GitToken
}

const tokenPrefix = "cxg_"

var errNoToken = githost.Errf(githost.CodeNoToken, "There's no such token")

func openGitTokens(path string) *gitTokenStore {
	t := &gitTokenStore{path: path, now: time.Now}
	_ = readFileJSON(path, &t.list)
	return t
}

func hashToken(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func (t *gitTokenStore) save() error { return writeFileJSON(t.path, t.list) }

// Create makes a token and returns its secret, which is never stored.
// repo limits it to one repository ("" for all), and days is how long it
// lasts (0 for no end).
func (t *gitTokenStore) Create(owner, name, scope, repo string, days int) (string, GitToken, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 60 || strings.ContainsAny(name, "\r\n") {
		return "", GitToken{}, githost.Errf(githost.CodeTokenInvalid, "a token's name is one line of up to 60 characters")
	}
	if scope != "read" && scope != "read-write" {
		return "", GitToken{}, githost.Errf(githost.CodeTokenInvalid, "a token can read, or read and write")
	}
	if days < 0 || days > maxTokenDays {
		return "", GitToken{}, githost.Errf(githost.CodeTokenInvalid, "a token lasts up to ten years, or has no end date")
	}
	// Two tokens with one name can't be told apart in the list or in
	// Activity, so a person's tokens each have their own.
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, old := range t.list {
		if old.Owner == owner && old.Name == name {
			return "", GitToken{}, githost.Errf(githost.CodeTokenInvalid, "You have a token called %s. Pick another name, or revoke that one first", name)
		}
	}
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	secret := tokenPrefix + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw))
	id := make([]byte, 8)
	_, _ = rand.Read(id)
	tok := GitToken{ID: hex.EncodeToString(id), Name: name, Owner: owner, Scope: scope, Hash: hashToken(secret), Created: t.now().UTC(), Repo: repo}
	if days > 0 {
		end := tok.Created.AddDate(0, 0, days)
		tok.Expires = &end
	}
	t.list = append(t.list, tok)
	if err := t.save(); err != nil {
		t.list = t.list[:len(t.list)-1]
		return "", GitToken{}, errSave("the token", err)
	}
	tok.Hash = ""
	return secret, tok, nil
}

// List is owner's tokens, or everyone's for "", without their hashes.
func (t *gitTokenStore) List(owner string) []GitToken {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := []GitToken{}
	for _, tok := range t.list {
		if owner == "" || tok.Owner == owner {
			tok.Hash = ""
			out = append(out, tok)
		}
	}
	return out
}

// Revoke deletes one of owner's tokens, or anyone's for "".
func (t *gitTokenStore) Revoke(owner, id string) (GitToken, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i, tok := range t.list {
		if tok.ID == id && (owner == "" || tok.Owner == owner) {
			t.list = append(t.list[:i:i], t.list[i+1:]...)
			if err := t.save(); err != nil {
				return GitToken{}, errSave("the change", err)
			}
			tok.Hash = ""
			return tok, nil
		}
	}
	return GitToken{}, errNoToken
}

// Check finds the token a secret belongs to, comparing every hash in
// constant time. Last use is saved at most once a minute.
func (t *gitTokenStore) Check(secret string) (GitToken, bool) {
	if !strings.HasPrefix(secret, tokenPrefix) || len(secret) < len(tokenPrefix)+40 {
		return GitToken{}, false
	}
	h := []byte(hashToken(secret))
	t.mu.Lock()
	defer t.mu.Unlock()
	found := -1
	for i, tok := range t.list {
		if subtle.ConstantTimeCompare(h, []byte(tok.Hash)) == 1 {
			found = i
		}
	}
	if found < 0 {
		return GitToken{}, false
	}
	tok := &t.list[found]
	now := t.now().UTC()
	if tok.Expires != nil && !now.Before(*tok.Expires) {
		return GitToken{}, false
	}
	if tok.LastUsed == nil || now.Sub(*tok.LastUsed) >= time.Minute {
		tok.LastUsed = &now
		if err := t.save(); err != nil {
			slog.Warn("git tokens", "err", err)
		}
	}
	out := *tok
	out.Hash = ""
	return out, true
}

// renameRepo moves the tokens limited to a repository along with it.
func (t *gitTokenStore) renameRepo(from, to string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	changed := false
	for i := range t.list {
		if t.list[i].Repo == from {
			t.list[i].Repo, changed = to, true
		}
	}
	if changed {
		if err := t.save(); err != nil {
			slog.Warn("git tokens", "err", err)
		}
	}
}

// dropOwner deletes a removed person's tokens.
func (t *gitTokenStore) dropOwner(who string) {
	t.drop(func(tok GitToken) bool { return tok.Owner == who })
}

// dropRepo deletes the tokens limited to a repository of this name. A
// new repository that takes the name must not inherit them.
func (t *gitTokenStore) dropRepo(name string) {
	t.drop(func(tok GitToken) bool { return tok.Repo == name })
}

func (t *gitTokenStore) drop(gone func(GitToken) bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	kept := t.list[:0:0]
	for _, tok := range t.list {
		if !gone(tok) {
			kept = append(kept, tok)
		}
	}
	if len(kept) == len(t.list) {
		return
	}
	t.list = kept
	if err := t.save(); err != nil {
		slog.Warn("git tokens", "err", err)
	}
}
