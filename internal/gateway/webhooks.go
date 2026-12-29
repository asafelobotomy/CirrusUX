package gateway

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"cirrusux/internal/build"
	"cirrusux/internal/githost"
	"cirrusux/internal/seal"
)

// Webhooks (docs/GIT.md "Webhooks"): a repository tells an address of
// the owner's when it is pushed to and when a build of it ends. Each
// message is JSON, named by X-Cirrus-Event, and signed with the
// webhook's secret when it has one:
//
//	X-Cirrus-Signature: sha256=<HMAC-SHA256 of the body, in hex>
//
// An address can hold a key of its own (a chat app's webhook does), so
// the panel gets back only its host, and it is stored locked (sealed.go).

const (
	maxWebhooks = 5
	hookPing    = "ping"
	hookPush    = "push"
	hookBuild   = "build"
)

// Webhook is one address of one repository, as kept.
type Webhook struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Secret string `json:"secret,omitempty"`
	// Name is what the person calls it, to tell apart two on one host.
	Name string `json:"name,omitempty"`
	// How the last message went.
	LastAt    *time.Time `json:"lastAt,omitempty"`
	LastEvent string     `json:"lastEvent,omitempty"`
	LastError string     `json:"lastError,omitempty"`
}

// WebhookView is what the panel gets.
type WebhookView struct {
	ID        string     `json:"id"`
	Host      string     `json:"host"`
	Name      string     `json:"name,omitempty"`
	Signed    bool       `json:"signed"`
	LastAt    *time.Time `json:"lastAt,omitempty"`
	LastEvent string     `json:"lastEvent,omitempty"`
	LastError string     `json:"lastError,omitempty"`
}

type webhookFile struct {
	Repos      map[string][]Webhook `json:"repos"`
	BuildsSeen time.Time            `json:"buildsSeen"`
}

func (f *webhookFile) each(do eachSecret) {
	for _, list := range f.Repos {
		for i := range list {
			do("webhook/"+list[i].ID+"/url", &list[i].URL)
			do("webhook/"+list[i].ID+"/secret", &list[i].Secret)
		}
	}
}

type webhookStore struct {
	path   string
	box    *seal.Box
	mu     sync.Mutex
	f      webhookFile
	sweep  sync.Mutex
	client *http.Client
}

func openWebhooks(path string, box *seal.Box) *webhookStore {
	st := &webhookStore{path: path, box: box, client: &http.Client{Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if err := readSealed(box, path, &st.f, (*webhookFile).each); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Error("webhooks: file not readable, starting empty; it is left as it is", "err", err)
		st.f = webhookFile{}
	}
	if st.f.Repos == nil {
		st.f.Repos = map[string][]Webhook{}
	}
	if st.f.BuildsSeen.IsZero() {
		st.f.BuildsSeen = time.Now()
	}
	return st
}

func (st *webhookStore) save() {
	if err := writeSealed(st.box, st.path, st.f, (*webhookFile).each); err != nil {
		slog.Error("webhooks: saving failed", "err", err)
	}
}

func (st *webhookStore) view(repo string) []WebhookView {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := []WebhookView{}
	for _, h := range st.f.Repos[repo] {
		v := WebhookView{ID: h.ID, Name: h.Name, Signed: h.Secret != "", LastAt: h.LastAt, LastEvent: h.LastEvent, LastError: h.LastError}
		if u, err := url.Parse(h.URL); err == nil {
			v.Host = u.Host
		}
		out = append(out, v)
	}
	return out
}

func (st *webhookStore) has(repo string) bool {
	if st == nil {
		return false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return len(st.f.Repos[repo]) > 0
}

func (st *webhookStore) rename(from, to string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if v, ok := st.f.Repos[from]; ok {
		delete(st.f.Repos, from)
		st.f.Repos[to] = v
		st.save()
	}
}

func (st *webhookStore) drop(repo string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if _, ok := st.f.Repos[repo]; ok {
		delete(st.f.Repos, repo)
		st.save()
	}
}

// maxHookName is the longest name a webhook can be given.
const maxHookName = 40

func (st *webhookStore) add(repo, addr, secret, name string) error {
	if utf8.RuneCountInString(name) > maxHookName || strings.ContainsFunc(name, unicode.IsControl) {
		return githost.Errf(githost.CodeHookAddress, "A webhook's name is one line of up to %d characters", maxHookName)
	}
	if checkNoticeURL(addr) != nil {
		return githost.Errf(githost.CodeHookAddress, "Write the address as https://host/path, with no name or password in it")
	}
	if len(secret) > 200 {
		return githost.Errf(githost.CodeHookAddress, "A secret can be up to 200 characters")
	}
	id := make([]byte, 6)
	_, _ = rand.Read(id)
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.f.Repos[repo]) >= maxWebhooks {
		return githost.Errf(githost.CodeHookAddress, "A repository can have up to %d webhooks. Remove one first", maxWebhooks)
	}
	st.f.Repos[repo] = append(st.f.Repos[repo], Webhook{ID: hex.EncodeToString(id), URL: addr, Secret: secret, Name: name})
	st.save()
	return nil
}

func (st *webhookStore) remove(repo, id string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	list := st.f.Repos[repo]
	kept := slices.DeleteFunc(slices.Clone(list), func(h Webhook) bool { return h.ID == id })
	if len(kept) == len(list) {
		return false
	}
	if st.f.Repos[repo] = kept; len(kept) == 0 {
		delete(st.f.Repos, repo)
	}
	st.save()
	return true
}

// send posts one message to one webhook and remembers how it went.
func (st *webhookStore) send(ctx context.Context, repo string, h Webhook, event string, body []byte) error {
	err := st.post(ctx, h, event, body)
	now, msg := time.Now().UTC(), ""
	if err != nil {
		msg = err.Error()
		slog.Info("webhooks: sending failed", "repo", repo, "event", event, "err", msg)
	}
	st.mu.Lock()
	for i := range st.f.Repos[repo] {
		if w := &st.f.Repos[repo][i]; w.ID == h.ID {
			w.LastAt, w.LastEvent, w.LastError = &now, event, msg
		}
	}
	st.save()
	st.mu.Unlock()
	return err
}

func (st *webhookStore) post(ctx context.Context, h Webhook, event string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.URL, bytes.NewReader(body))
	if err != nil {
		return githost.Errf(githost.CodeHookSend, "The webhook's address can't be used")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "CirrusUX")
	req.Header.Set("X-Cirrus-Event", event)
	if h.Secret != "" {
		mac := hmac.New(sha256.New, []byte(h.Secret))
		mac.Write(body)
		req.Header.Set("X-Cirrus-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	res, err := st.client.Do(req)
	var slow interface{ Timeout() bool }
	if errors.As(err, &slow) && slow.Timeout() {
		// The message may have arrived: only the answer is missing.
		return githost.Errf(githost.CodeHookSend, "The webhook's address didn't answer within %d seconds. It may have got the message all the same", int(st.client.Timeout/time.Second))
	}
	if err != nil {
		return githost.Errf(githost.CodeHookSend, "The webhook's address couldn't be reached")
	}
	res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return githost.Errf(githost.CodeHookSend, "The webhook's address answered %d, so the message wasn't taken", res.StatusCode)
	}
	return nil
}

// hook tells a repository's webhooks of an event, without waiting.
func (s *Server) hook(repo, event string, what map[string]any) {
	st := s.webhooks
	if st == nil {
		return
	}
	st.mu.Lock()
	list := slices.Clone(st.f.Repos[repo])
	st.mu.Unlock()
	if len(list) == 0 {
		return
	}
	what["event"], what["repo"], what["at"] = event, repo, time.Now().UTC()
	body, _ := json.Marshal(what)
	for _, h := range list {
		go func() { _ = st.send(context.Background(), repo, h, event, body) }()
	}
}

// RefChange is one branch or tag a push moved. An empty before is a new
// one, an empty after a deleted one.
type RefChange struct {
	Ref    string `json:"ref"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// hookPushed tells of what a push changed.
func (s *Server) hookPushed(repo, who string, before, after map[string]string) {
	var changes []RefChange
	for ref, sha := range after {
		if before[ref] != sha {
			changes = append(changes, RefChange{Ref: ref, Before: before[ref], After: sha})
		}
	}
	for ref, sha := range before {
		if _, ok := after[ref]; !ok {
			changes = append(changes, RefChange{Ref: ref, Before: sha})
		}
	}
	if len(changes) == 0 {
		return
	}
	slices.SortFunc(changes, func(a, b RefChange) int { return cmpString(a.Ref, b.Ref) })
	s.hook(repo, hookPush, map[string]any{"by": who, "changes": changes})
}

func cmpString(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// hookBuilds tells of the builds that ended since it last looked.
func (s *Server) hookBuilds() {
	st := s.webhooks
	if st == nil || s.builds == nil {
		return
	}
	st.sweep.Lock()
	defer st.sweep.Unlock()
	st.mu.Lock()
	seen := st.f.BuildsSeen
	st.mu.Unlock()
	newest := seen
	var ended []BuildRun
	for _, b := range s.builds.all() {
		if b.Finished == nil || !b.Finished.After(seen) || !build.Finished(b.State) {
			continue
		}
		if b.Finished.After(newest) {
			newest = *b.Finished
		}
		ended = append(ended, b)
	}
	if !newest.After(seen) {
		return
	}
	st.mu.Lock()
	st.f.BuildsSeen = newest
	st.save()
	st.mu.Unlock()
	for i := len(ended) - 1; i >= 0; i-- { // oldest first
		b := ended[i]
		s.hook(b.Repo, hookBuild, map[string]any{"id": b.ID, "ref": b.Ref, "commit": b.Commit, "state": b.State,
			"pipeline": b.File, "by": b.Who, "error": b.Error})
	}
}
