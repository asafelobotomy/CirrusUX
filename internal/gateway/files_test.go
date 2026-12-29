package gateway

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/helperapi"
)

// agentSide asks for the next command the way the agent does.
func agentSide(t *testing.T, srv *httptest.Server) command {
	t.Helper()
	var c command
	resp := agentDo(t, srv, "GET", "/agent/commands", nil)
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
		t.Fatal(err)
	}
	return c
}

type command struct {
	ID, Action string
	Args       map[string]string
}

func agentDo(t *testing.T, srv *httptest.Server, method, path string, body io.Reader) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if strings.HasSuffix(path, "/done") {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func panelDo(t *testing.T, srv *httptest.Server, method, path string, body []byte) (int, string) {
	req, _ := http.NewRequest(method, srv.URL+path, bytes.NewReader(body))
	for k, v := range actor {
		req.Header.Set(k, v)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Error(err)
		return 0, ""
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, "cut short"
	}
	return resp.StatusCode, string(b)
}

func filesServer(t *testing.T, features ...string) (*Server, *httptest.Server) {
	s, h := newTestServer(t)
	s.cfg.TrustedProxies = append(s.cfg.TrustedProxies, netip.MustParsePrefix("127.0.0.1/32"))
	s.cfg.Hosts = append(s.cfg.Hosts, "127.0.0.1")
	snap := awakeSnap()
	snap.Features = features
	if err := s.store.SaveSnapshot(snap); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return s, srv
}

func TestFilesNeedTheModule(t *testing.T) {
	_, srv := filesServer(t)
	for _, x := range [][2]string{{"POST", "/api/actions"}, {"GET", "/api/files/download?path=/srv/media/a"}, {"PUT", "/api/files/upload?path=/srv/media/a"}} {
		if code, msg := panelDo(t, srv, x[0], x[1], []byte(`{"action":"files_list","args":{"file":"/srv/media"}}`)); code < 400 || !strings.Contains(msg, "file manager isn't switched on") {
			t.Errorf("%s: %d %s", x[1], code, msg)
		}
	}
}

func TestFileActions(t *testing.T) {
	s, srv := filesServer(t, helperapi.ModFiles)
	for _, bad := range []string{
		`{"action":"files_list","args":{"file":"../etc"}}`,
		`{"action":"files_list","args":{"file":"/srv/../etc"}}`,
		`{"action":"files_move","args":{"file":"/srv/a","to":"b"}}`,
		`{"action":"files_permit","args":{"file":"/srv/a","was":"644","mode":"4755"}}`,
		`{"action":"files_restore","args":{"trash":"../x"}}`,
		`{"action":"files_restore","args":{"trash":"20261226-120000-0123abcd","file":"/srv/a/x","to":"/srv/b/x"}}`,
		`{"action":"files_restore","args":{"trash":"20261226-120000-0123abcd","to":"/srv/a/x (2)"}}`,
		`{"action":"files_purge","args":{"trash":"20261226-120000-0123abcd","file":"/srv/a","confirm":"b"}}`,
		`{"action":"files_get","args":{"file":"/srv/a"}}`,
	} {
		if code, _ := panelDo(t, srv, "POST", "/api/actions", []byte(bad)); code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
	// The panel can't choose who asked, or the name a deleted file gets.
	code, _ := panelDo(t, srv, "POST", "/api/actions", []byte(`{"action":"files_delete","args":{"file":"/srv/a","by":"someone","trash":"x"}}`))
	if code != http.StatusAccepted {
		t.Fatal(code)
	}
	c := agentSide(t, srv)
	if c.Args["by"] != "owner@example.com" || len(c.Args["trash"]) != 24 {
		t.Errorf("args: %v", c.Args)
	}
	agentDo(t, srv, "POST", "/agent/results", strings.NewReader(`{"id":"`+c.ID+`","ok":true}`)).Body.Close()
	e := s.store.RecentAudit(1)[0]
	if e.UndoAction == nil || e.UndoAction.Action != "files_restore" || e.UndoAction.Args["trash"] != c.Args["trash"] {
		t.Errorf("undo: %+v", e)
	}
}

func TestDownload(t *testing.T) {
	s, srv := filesServer(t, helperapi.ModFiles)
	type reply struct {
		code int
		body string
	}
	got := make(chan reply, 1)
	ask := func() {
		go func() {
			code, body := panelDo(t, srv, "GET", "/api/files/download?path=/srv/media/a.txt", nil)
			got <- reply{code, body}
		}()
	}
	ask()
	c := agentSide(t, srv)
	if c.Action != "files_get" || c.Args["file"] != "/srv/media/a.txt" {
		t.Fatalf("%+v", c)
	}
	if resp := agentDo(t, srv, "GET", "/agent/files/"+c.ID, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("a download answered as an upload: %d", resp.StatusCode)
	}
	if resp := agentDo(t, srv, "POST", "/agent/files/"+c.ID, strings.NewReader("hello")); resp.StatusCode != http.StatusNoContent {
		t.Errorf("agent: %d", resp.StatusCode)
	}
	if r := <-got; r.code != 200 || r.body != "hello" {
		t.Errorf("browser: %+v", r)
	}
	if resp := agentDo(t, srv, "POST", "/agent/files/"+c.ID, strings.NewReader("again")); resp.StatusCode != http.StatusNotFound {
		t.Errorf("a finished transfer was taken again: %d", resp.StatusCode)
	}
	ask()
	c = agentSide(t, srv)
	agentDo(t, srv, "POST", "/agent/files/"+c.ID+"/done", strings.NewReader(url.Values{"error": {"that is locked"}}.Encode())).Body.Close()
	if r := <-got; r.code != http.StatusConflict || !strings.Contains(r.body, "That is locked") {
		t.Errorf("a refusal: %+v", r)
	}
	s.files.mu.Lock()
	defer s.files.mu.Unlock()
	if len(s.files.past) != 2 || s.files.past[0].Bytes != 5 || !s.files.past[1].Failed || len(s.files.now) != 0 {
		t.Errorf("history: %+v, %d still open", s.files.past, len(s.files.now))
	}
}

func TestUpload(t *testing.T) {
	s, srv := filesServer(t, helperapi.ModFiles)
	body := bytes.Repeat([]byte("0123456789"), 100_000)
	got := make(chan int, 1)
	go func() {
		code, _ := panelDo(t, srv, "PUT", "/api/files/upload?path=/srv/media/b.bin", body)
		got <- code
	}()
	c := agentSide(t, srv)
	if c.Action != "files_put" || c.Args["size"] != "1000000" {
		t.Fatalf("%+v", c)
	}
	resp := agentDo(t, srv, "GET", "/agent/files/"+c.ID, nil)
	b, err := io.ReadAll(resp.Body)
	if err != nil || !bytes.Equal(b, body) {
		t.Fatalf("the agent got %d bytes, %v", len(b), err)
	}
	agentDo(t, srv, "POST", "/agent/files/"+c.ID+"/done", strings.NewReader("")).Body.Close()
	select {
	case code := <-got:
		if code != 200 {
			t.Errorf("browser: %d", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the browser still waits")
	}
	if e := s.store.RecentAudit(1)[0]; e.What != "Uploaded /srv/media/b.bin" || e.UndoAction == nil || e.UndoAction.Action != "files_delete" {
		t.Errorf("activity: %+v", e)
	}
	// Uploads need the panel's own header, like every change.
	req, _ := http.NewRequest("PUT", srv.URL+"/api/files/upload?path=/srv/media/c", strings.NewReader("x"))
	req.Header.Set("Tailscale-User-Login", "owner@example.com")
	if resp, err := srv.Client().Do(req); err != nil || resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site upload: %v %v", resp.StatusCode, err)
	}
}

func TestAttachmentKeepsOddNames(t *testing.T) {
	for name, want := range map[string]string{
		"note.txt":       `attachment; filename="note.txt"; filename*=UTF-8''note.txt`,
		"pct%20name.txt": `attachment; filename="pct_20name.txt"; filename*=UTF-8''pct%2520name.txt`,
		`a "b" c\d.txt`:  `attachment; filename="a _b_ c_d.txt"; filename*=UTF-8''a%20%22b%22%20c%5Cd.txt`,
		"ünï.mkv":        `attachment; filename="__n__.mkv"; filename*=UTF-8''%C3%BCn%C3%AF.mkv`,
	} {
		got := attachment(name)
		if got != want {
			t.Errorf("%q: %s", name, got)
		}
		_, p, err := mime.ParseMediaType(got)
		if err != nil || p["filename"] != name {
			t.Errorf("%q is read back as %q (%v)", name, p["filename"], err)
		}
	}
}
