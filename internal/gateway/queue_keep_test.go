package gateway

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sweep(s *Server, now time.Time) {
	s.queue.mu.Lock()
	s.queue.expire(now)
	s.queue.unlock()
}

func agentSays(h http.Handler, id, rest string) int {
	return do(h, "POST", "/agent/results", `{"id":"`+id+`",`+rest+`}`, map[string]string{"Authorization": "Bearer " + token}).Code
}

func queued(s *Server, label string) *Command {
	c := &Command{ActionReq: ActionReq{Action: "stay_awake"}, Label: label, Who: "ana", Undo: &ActionReq{Action: "allow_sleep"}}
	s.queue.Add(c)
	return c
}

func whats(s *Server) string {
	var out []string
	for _, e := range s.store.RecentAudit(20) {
		out = append(out, e.What+": "+e.Result)
	}
	return strings.Join(out, "\n")
}

func TestNeverPickedUpIsLogged(t *testing.T) {
	s, _ := newTestServer(t)
	queued(s, "Kept it awake")
	s.queue.Add(&Command{ActionReq: ActionReq{Action: "logs"}, Label: "Looked", ReadOnly: true})
	for range 2 { // once, however often anyone looks
		sweep(s, time.Now().Add(pendingMax+time.Second))
	}
	if got := whats(s); got != "Kept it awake (failed): the server didn't pick it up (asleep, or the agent isn't running)" {
		t.Errorf("the log says:\n%s", got)
	}
}

func TestLateAnswerIsLogged(t *testing.T) {
	s, h := newTestServer(t)
	a, b := queued(s, "One"), queued(s, "Two")
	s.queue.Next(t.Context())
	s.queue.Next(t.Context())
	sweep(s, time.Now().Add(sentMax+time.Second))
	const none = ": the server took it but didn't report back"
	if got := whats(s); got != "Two (no answer)"+none+"\nOne (no answer)"+none {
		t.Fatalf("no answer:\n%s", got)
	}
	if code := agentSays(h, a.ID, `"ok":true`); code != http.StatusNoContent {
		t.Errorf("late: %d", code)
	}
	if code := agentSays(h, a.ID, `"ok":true`); code != http.StatusNotFound {
		t.Errorf("the same again: %d", code)
	}
	if e := s.store.RecentAudit(1)[0]; e.What != "One" || e.Result != "the answer came late" || e.UndoAction == nil {
		t.Errorf("late: %+v", e)
	}
	if c, _ := s.queue.Get(a.ID); c.State != "done" {
		t.Errorf("late: %+v", c)
	}
	agentSays(h, b.ID, `"ok":false,"error":"no"`)
	if e := s.store.RecentAudit(1)[0]; e.What != "Two (failed)" || e.Result != "no" {
		t.Errorf("late and failed: %+v", e)
	}
	c := queued(s, "Three")
	s.queue.Next(t.Context())
	sweep(s, time.Now().Add(sentMax+time.Second))
	sweep(s, time.Now().Add(lateMax+time.Second))
	if code := agentSays(h, c.ID, `"ok":true`); code != http.StatusNotFound {
		t.Errorf("after an hour: %d", code)
	}
}

// restarted is the gateway started again on the same data.
func restarted(t *testing.T, s *Server) (*Server, http.Handler) {
	t.Helper()
	store, err := OpenStore(s.store.dir)
	if err != nil {
		t.Fatal(err)
	}
	next := NewServer(s.cfg, store, testPower(), s.web)
	t.Cleanup(next.Close)
	return next, next.Handler()
}

func TestRestartKeepsUnfinishedActions(t *testing.T) {
	s, _ := newTestServer(t)
	gone := queued(s, "Gone")
	s.queue.Next(t.Context())
	sweep(s, time.Now().Add(sentMax+time.Second))
	sent := queued(s, "Sent")
	s.queue.Next(t.Context())
	queued(s, "Waiting")
	s.queue.AddLocal(&Command{ActionReq: ActionReq{Action: "git_import"}, Label: "Imported", Who: "ana"})
	if st, err := os.Stat(filepath.Join(s.store.dir, "queue.json")); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("the file: %v %v", st, err)
	}

	next, h := restarted(t, s)
	got := whats(next)
	if !strings.HasPrefix(got, "Imported (interrupted): ") || !strings.Contains(got, "\nWaiting (failed): the gateway restarted") {
		t.Errorf("after the restart:\n%s", got)
	}
	for _, c := range next.queue.cmds {
		if c.State == "pending" {
			t.Errorf("would run again: %+v", c)
		}
	}
	for _, id := range []string{sent.ID, gone.ID} {
		if code := agentSays(h, id, `"ok":true`); code != http.StatusNoContent {
			t.Errorf("answered after the restart: %d", code)
		}
	}
	if got := whats(next); !strings.HasPrefix(got, "Gone: the answer came late\nSent: \n") {
		t.Errorf("answered:\n%s", got)
	}
	again, _ := restarted(t, next)
	if len(again.queue.cmds) != 0 || whats(again) != whats(next) {
		t.Errorf("logged again:\n%s", whats(again))
	}
}
