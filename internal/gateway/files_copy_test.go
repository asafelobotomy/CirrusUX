package gateway

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/helperapi"
)

func TestCopyAndMove(t *testing.T) {
	s, srv := filesServer(t, helperapi.ModFiles)
	type reply struct {
		code int
		body string
	}
	// try answers as the agent would: with these lines, then how it went.
	try := func(query, lines, failed string) (command, reply) {
		t.Helper()
		got := make(chan reply, 1)
		go func() {
			code, body := panelDo(t, srv, "POST", "/api/files/copy?"+query, nil)
			got <- reply{code, body}
		}()
		c := agentSide(t, srv)
		if lines != "" {
			if resp := agentDo(t, srv, "POST", "/agent/files/"+c.ID, io.MultiReader(strings.NewReader(lines))); resp.StatusCode != http.StatusNoContent {
				t.Errorf("agent: %d", resp.StatusCode)
			}
		}
		agentDo(t, srv, "POST", "/agent/files/"+c.ID+"/done", strings.NewReader(url.Values{"error": {failed}}.Encode())).Body.Close()
		return c, <-got
	}
	const some = "{\"done\":1,\"size\":2}\n"

	c, r := try("path=/srv/a&to=/srv/b", some+"{\"done\":2,\"size\":2,\"ended\":true}\n", "")
	if c.Action != "files_copy" || c.Args["file"] != "/srv/a" || c.Args["to"] != "/srv/b" || c.Args["move"] != "" || c.Args["by"] != "owner@example.com" {
		t.Errorf("%+v", c)
	}
	if r.code != 200 || r.body != some+"{\"done\":2,\"size\":2,\"ended\":true}\n" {
		t.Errorf("%+v", r)
	}
	if e := s.store.RecentAudit(1)[0]; e.What != "Copied /srv/a to /srv/b" || e.UndoAction == nil || e.UndoAction.Action != "files_delete" || e.UndoAction.Args["file"] != "/srv/b" {
		t.Errorf("%+v", e)
	}

	c, _ = try("path=/srv/a&to=/srv/b&move=1", "{\"done\":0,\"size\":0,\"ended\":true,\"renamed\":true}\n", "")
	if e := s.store.RecentAudit(1)[0]; c.Args["move"] != "1" || e.What != "Moved /srv/a to /srv/b" || e.UndoAction == nil || e.UndoAction.Action != "files_move" || e.UndoAction.Args["to"] != "/srv/a" {
		t.Errorf("%+v %+v", c, e)
	}
	_, _ = try("path=/srv/a&to=/mnt/b&move=1", "{\"done\":2,\"size\":2,\"ended\":true,\"left\":1}\n", "")
	if e := s.store.RecentAudit(1)[0]; e.UndoAction != nil || !strings.Contains(e.What, "still in the old place") || e.Result != "" {
		t.Errorf("a move to another disk: %+v", e)
	}

	_, r = try("path=/srv/a&to=/srv/b", some, "the disk is full")
	if r.code != 200 || !strings.HasSuffix(r.body, "\"error\":\"The disk is full\"}\n") {
		t.Errorf("a failure halfway: %+v", r)
	}
	if e := s.store.RecentAudit(1)[0]; e.Result != "The disk is full" || e.UndoAction != nil {
		t.Errorf("%+v", e)
	}
	_, r = try("path=/srv/a&to=/srv/b", "", "that is locked")
	if r.code != http.StatusConflict || !strings.Contains(r.body, "That is locked") {
		t.Errorf("a refusal: %+v", r)
	}
	for _, bad := range []string{"path=/srv/a", "path=/srv/a&to=b", "path=/srv/a&to=/srv/../etc", "path=a&to=/srv/b"} {
		if code, _ := panelDo(t, srv, "POST", "/api/files/copy?"+bad, nil); code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
}

// When the person stops a copy, the agent has to hear of it while it still
// has more to say.
func TestAStoppedCopyIsToldToTheAgent(t *testing.T) {
	s, srv := filesServer(t, helperapi.ModFiles)
	ctx, stop := context.WithCancel(t.Context())
	first := make(chan string, 1)
	go func() {
		req, _ := http.NewRequestWithContext(ctx, "POST", srv.URL+"/api/files/copy?path=/srv/a&to=/srv/b", nil)
		for k, v := range actor {
			req.Header.Set(k, v)
		}
		req.Header.Set("X-Cirrus-Request", "1")
		resp, err := srv.Client().Do(req)
		if err != nil {
			first <- err.Error()
			return
		}
		defer resp.Body.Close()
		line, _ := bufio.NewReader(resp.Body).ReadString('\n')
		first <- line
		stop()
	}()
	c := agentSide(t, srv)
	out, in := io.Pipe()
	defer in.Close()
	go func() {
		for {
			if _, err := io.WriteString(in, "{\"done\":1,\"size\":9}\n"); err != nil {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	told := make(chan int, 1)
	go func() { told <- agentDo(t, srv, "POST", "/agent/files/"+c.ID, out).StatusCode }()
	if line := <-first; line != "{\"done\":1,\"size\":9}\n" {
		t.Fatalf("first line %q", line)
	}
	select {
	case code := <-told:
		if code != http.StatusNoContent {
			t.Errorf("agent: %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the agent still waits")
	}
	agentDo(t, srv, "POST", "/agent/files/"+c.ID+"/done", strings.NewReader("error=it+was+stopped")).Body.Close()
	for range 100 {
		if e := s.store.RecentAudit(1); len(e) == 1 && e[0].Result == "It was stopped" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("activity: %+v", s.store.RecentAudit(1))
}
