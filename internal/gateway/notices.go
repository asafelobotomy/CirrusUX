package gateway

import (
	"bytes"
	"context"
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

	"cirrusux/internal/build"
	"cirrusux/internal/githost"
	"cirrusux/internal/people"
	"cirrusux/internal/seal"
)

// Notices (docs/NOTICES.md): what went wrong while nobody was looking.
// The server's own problems (alerts.go), a build that failed, a copy or
// timed bring-in that stopped working. They are listed in the panel, and
// posted to one address when the owner sets it: an ntfy topic, or any
// address that takes JSON. Nothing leaves the server until then.

// The kinds of notice.
const (
	NoticeServer   = "server"   // it stopped reporting
	NoticeBackup   = "backup"   // a backup failed, or didn't run
	NoticeApp      = "app"      // an app stopped or isn't answering
	NoticeDisk     = "disk"     // a disk is almost full, or failing
	NoticeSecurity = "security" // an infected file, a missing firewall rule

	NoticeBuild  = "build"
	NoticeCopy   = "copy"
	NoticePull   = "pull"
	NoticeHealth = "health"
	noticeTest   = "test"

	noticesKept = 100
	// The ways to post one.
	NoticeNtfy = "ntfy"
	NoticeJSON = "json"
)

// noticeKinds are the kinds the owner can turn off, in the panel's order.
var noticeKinds = []string{NoticeServer, NoticeBackup, NoticeApp, NoticeDisk, NoticeSecurity, NoticeBuild, NoticeCopy, NoticePull, NoticeHealth}

// Notice is one thing to tell the owner.
type Notice struct {
	ID    int64     `json:"id"`
	Time  time.Time `json:"time"`
	Kind  string    `json:"kind"`
	Repo  string    `json:"repo,omitempty"`
	Title string    `json:"title"`
	Text  string    `json:"text,omitempty"`
	// Link is the page in the panel that shows more, from "#/".
	Link string `json:"link,omitempty"`
	Read bool   `json:"read,omitempty"`
}

type noticeFile struct {
	URL    string   `json:"url,omitempty"`
	Format string   `json:"format,omitempty"`
	Next   int64    `json:"next"`
	List   []Notice `json:"list,omitempty"` // newest first
	// BuildsSeen is up to when ended builds have been looked at.
	BuildsSeen time.Time `json:"buildsSeen"`
	// SendError is how the last post to URL went wrong.
	SendError string `json:"sendError,omitempty"`
	// Off are the kinds the owner doesn't want: not listed, not posted.
	Off []string `json:"off,omitempty"`
	// Alerts is what is wrong with the server and was told (alerts.go).
	Alerts alertState `json:"alerts"`
}

func (f *noticeFile) each(do eachSecret) { do("notices/url", &f.URL) }

type noticeStore struct {
	path string
	box  *seal.Box
	mu   sync.Mutex
	f    noticeFile
	// sweep lets one look at the builds go at a time.
	sweep  sync.Mutex
	client *http.Client
}

func openNotices(path string, box *seal.Box) *noticeStore {
	st := &noticeStore{path: path, box: box, client: &http.Client{Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if err := readSealed(box, path, &st.f, (*noticeFile).each); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Error("notices: file not readable, starting empty; it is left as it is", "err", err)
		st.f = noticeFile{}
	}
	if st.f.BuildsSeen.IsZero() {
		st.f.BuildsSeen = time.Now() // old failures aren't news
	}
	return st
}

func (st *noticeStore) save() {
	if err := writeSealed(st.box, st.path, st.f, (*noticeFile).each); err != nil {
		slog.Error("notices: saving", "err", err)
	}
}

// NoticesView is what the panel gets. The address can hold a secret (an
// ntfy topic is one), so only its host comes back.
type NoticesView struct {
	List      []Notice `json:"list"`
	Unread    int      `json:"unread"`
	Host      string   `json:"host,omitempty"`
	Format    string   `json:"format,omitempty"`
	SendError string   `json:"sendError,omitempty"`
	// Kinds are those that can be turned off, and Off those that are.
	Kinds []string `json:"kinds"`
	Off   []string `json:"off"`
}

func (st *noticeStore) view() NoticesView {
	st.mu.Lock()
	defer st.mu.Unlock()
	v := NoticesView{List: append([]Notice{}, st.f.List...), Format: st.f.Format, SendError: st.f.SendError, Kinds: noticeKinds, Off: append([]string{}, st.f.Off...)}
	for _, n := range v.List {
		if !n.Read {
			v.Unread++
		}
	}
	if u, err := url.Parse(st.f.URL); err == nil {
		v.Host = u.Host
	}
	return v
}

// notice keeps a notice and posts it to the owner's address, if one is set.
func (s *Server) notice(kind, repo, title, text, link string) {
	st := s.notices
	if st == nil {
		return
	}
	st.mu.Lock()
	if slices.Contains(st.f.Off, kind) {
		st.mu.Unlock()
		return
	}
	st.f.Next++
	n := Notice{ID: st.f.Next, Time: time.Now().UTC(), Kind: kind, Repo: repo, Title: title, Text: cut(text, 600), Link: link}
	if kind != noticeTest {
		st.f.List = append([]Notice{n}, st.f.List...)
		if len(st.f.List) > noticesKept {
			st.f.List = st.f.List[:noticesKept]
		}
	}
	addr, format := st.f.URL, st.f.Format
	st.save()
	st.mu.Unlock()
	if addr != "" {
		go func() { _ = st.post(context.Background(), addr, format, n) }()
	}
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// post sends one notice and remembers how it went.
func (st *noticeStore) post(ctx context.Context, addr, format string, n Notice) error {
	err := st.send(ctx, addr, format, n)
	msg := ""
	if err != nil {
		msg = err.Error()
		slog.Info("notices: posting failed", "err", msg)
	}
	st.mu.Lock()
	if st.f.SendError != msg {
		st.f.SendError = msg
		st.save()
	}
	st.mu.Unlock()
	return err
}

func (st *noticeStore) send(ctx context.Context, addr, format string, n Notice) error {
	var body []byte
	head := map[string]string{}
	if format == NoticeJSON {
		body, _ = json.Marshal(n)
		head["Content-Type"] = "application/json"
	} else {
		body = []byte(n.Text)
		if len(body) == 0 {
			body = []byte(n.Title)
		}
		head["Content-Type"] = "text/plain; charset=utf-8"
		head["Title"] = asciiOnly(n.Title)
		head["Tags"] = map[bool]string{true: "white_check_mark", false: "warning"}[n.Kind == noticeTest]
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, addr, bytes.NewReader(body))
	if err != nil {
		return githost.Errf(githost.CodeNoticeSend, "The address for notices can't be used")
	}
	for k, v := range head {
		req.Header.Set(k, v)
	}
	req.Header.Set("User-Agent", "CirrusUX")
	res, err := st.client.Do(req)
	if err != nil {
		return githost.Errf(githost.CodeNoticeSend, "The address for notices couldn't be reached")
	}
	res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return githost.Errf(githost.CodeNoticeSend, "The address for notices answered %d, so the notice wasn't taken", res.StatusCode)
	}
	return nil
}

// asciiOnly makes a header value: ntfy reads Title as plain ASCII.
func asciiOnly(s string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r > '~' {
			return '-'
		}
		return r
	}, s)
}

// noticeBuilds tells of the builds that failed since it last looked.
// Builds a person cancelled aren't news.
func (s *Server) noticeBuilds() {
	st := s.notices
	if st == nil || s.builds == nil {
		return
	}
	st.sweep.Lock()
	defer st.sweep.Unlock()
	st.mu.Lock()
	seen := st.f.BuildsSeen
	st.mu.Unlock()
	newest := seen
	var failed []BuildRun
	for _, b := range s.builds.all() {
		if b.Finished == nil || !b.Finished.After(seen) {
			continue
		}
		if b.Finished.After(newest) {
			newest = *b.Finished
		}
		if b.State == build.Failed {
			failed = append(failed, b)
		}
	}
	if !newest.After(seen) {
		return
	}
	st.mu.Lock()
	st.f.BuildsSeen = newest
	st.save()
	st.mu.Unlock()
	for i := len(failed) - 1; i >= 0; i-- { // oldest first
		b := failed[i]
		text := b.Subject
		if b.Error != "" {
			text = b.Error
		}
		s.notice(NoticeBuild, b.Repo, "A build of "+b.Repo+" failed on "+b.Ref, text, "#/git/"+url.PathEscape(b.Repo)+"/build/"+url.PathEscape(b.ID))
	}
}

func repoLink(repo, tab string) string { return "#/git/" + url.PathEscape(repo) + "/" + tab }

// ---- the panel ----

func (s *Server) noticeRoutes(api routes) {
	api.HandleFunc("GET /api/notices", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, s.notices.view()) })
	api.HandleFunc("POST /api/notices/read", func(w http.ResponseWriter, _ *http.Request) {
		st := s.notices
		st.mu.Lock()
		for i := range st.f.List {
			st.f.List[i].Read = true
		}
		st.save()
		st.mu.Unlock()
		writeJSON(w, st.view())
	})
	api.HandleFunc("PUT /api/notices/address", s.noticeAddressPut)
	api.HandleFunc("DELETE /api/notices/address", func(w http.ResponseWriter, r *http.Request) {
		st := s.notices
		st.mu.Lock()
		had := st.f.URL != ""
		st.f.URL, st.f.Format, st.f.SendError = "", "", ""
		st.save()
		st.mu.Unlock()
		if had {
			s.record(AuditEntry{Who: userOf(r), Area: people.Server, What: "Stopped posting notices off the server"})
		}
		writeJSON(w, st.view())
	})
	api.HandleFunc("PUT /api/notices/kinds", s.noticeKindsPut)
	api.HandleFunc("POST /api/notices/test", func(w http.ResponseWriter, r *http.Request) {
		st := s.notices
		st.mu.Lock()
		addr, format := st.f.URL, st.f.Format
		st.mu.Unlock()
		if addr == "" {
			gitError(w, githost.Errf(githost.CodeNoticeAddress, "Set an address for notices first"))
			return
		}
		n := Notice{Time: time.Now().UTC(), Kind: noticeTest, Title: "A test from CirrusUX", Text: "Notices from CirrusUX reach this address."}
		if err := st.post(r.Context(), addr, format, n); err != nil {
			gitError(w, err)
			return
		}
		writeJSON(w, st.view())
	})
}

// checkNoticeURL takes an http or https address with a host and no name
// or password in it. Plain http is allowed: an ntfy of one's own on the
// tailnet often has no certificate.
func checkNoticeURL(addr string) error {
	u, err := url.Parse(addr)
	if err != nil || len(addr) > 500 || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || u.User != nil || u.Fragment != "" ||
		strings.ContainsFunc(addr, func(c rune) bool { return c <= ' ' || c > '~' }) {
		return githost.Errf(githost.CodeNoticeAddress, "Write the address as https://host/topic, with no name or password in it")
	}
	return nil
}

func (s *Server) noticeAddressPut(w http.ResponseWriter, r *http.Request) {
	var body struct{ URL, Format string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
		gitError(w, errBadBody())
		return
	}
	addr := strings.TrimSpace(body.URL)
	if err := checkNoticeURL(addr); err != nil {
		gitError(w, err)
		return
	}
	if body.Format != NoticeNtfy && body.Format != NoticeJSON {
		gitError(w, githost.Errf(githost.CodeNoticeAddress, "format: ntfy or json"))
		return
	}
	st := s.notices
	st.mu.Lock()
	st.f.URL, st.f.Format, st.f.SendError = addr, body.Format, ""
	st.save()
	st.mu.Unlock()
	u, _ := url.Parse(addr)
	s.record(AuditEntry{Who: userOf(r), Area: people.Server, What: "Set notices to be posted to " + u.Host})
	writeJSON(w, st.view())
}

// noticeKindsPut turns kinds of notice off; those left out are on.
func (s *Server) noticeKindsPut(w http.ResponseWriter, r *http.Request) {
	var body struct{ Off []string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
		gitError(w, errBadBody())
		return
	}
	off := []string{}
	for _, k := range noticeKinds { // in one order, each once
		if slices.Contains(body.Off, k) {
			off = append(off, k)
		}
	}
	for _, k := range body.Off {
		if !slices.Contains(noticeKinds, k) {
			http.Error(w, "no such kind of notice", http.StatusBadRequest)
			return
		}
	}
	st := s.notices
	st.mu.Lock()
	changed := !slices.Equal(st.f.Off, off)
	st.f.Off = off
	st.save()
	st.mu.Unlock()
	if changed {
		what := "Turned every kind of notice on"
		if len(off) > 0 {
			what = "Turned off notices of: " + strings.Join(off, ", ")
		}
		s.record(AuditEntry{Who: userOf(r), Area: people.Server, What: what})
	}
	writeJSON(w, st.view())
}
