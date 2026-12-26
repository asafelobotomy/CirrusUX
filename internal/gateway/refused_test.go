package gateway

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRefusedSigninsAreLogged(t *testing.T) {
	s, h := localServer(t, true)
	try := func(name string) {
		do(h, "POST", "/signin", url.Values{"username": {name}, "password": {"hunter2hunter2"}}.Encode(), map[string]string{
			"Content-Type": "application/x-www-form-urlencoded", "Origin": "http://example.com"})
	}
	try("")
	try("my-password-by-mistake")
	try("another")
	got := whats(s)
	if strings.Contains(got, "mistake") || strings.Contains(got, "hunter2") {
		t.Errorf("what was typed is in Activity:\n%s", got)
	}
	const (
		unknown = "Refused a sign-in for an unknown name on the local address from 192.0.2.1: wrong password"
		shared  = "Refused a sign-in with the home network password on the local address from 192.0.2.1: wrong password"
	)
	if got != unknown+": \n"+shared+": " {
		t.Errorf("the log says:\n%s", got)
	}
	s.countRefused(time.Now()) // too soon
	s.countRefused(time.Now().Add(refusedFor))
	if e := s.store.RecentAudit(9); len(e) != 3 || e[0].What != unknown+", 1 more time within an hour" {
		t.Errorf("counted: %+v", e)
	}
}

func TestRefusalsCannotFlood(t *testing.T) {
	s, _ := newTestServer(t)
	for i := range 500 {
		s.refused("Refused number " + strconv.Itoa(i))
	}
	s.Close()
	e := s.store.RecentAudit(1000)
	if len(e) != refusedKinds+1 || !strings.HasPrefix(e[0].What, "Refused 490 more sign-ins") {
		t.Errorf("%d entries, the last: %+v", len(e), e[0])
	}
}

func TestRefusedTokensAndLogins(t *testing.T) {
	s, h := mcpOn(t, testConfig())
	secret, _ := addMCPKey(t, h, mcpLook)
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	before := len(s.store.RecentAudit(99))
	do(h, "POST", "/mcp", list, nil) // how every app begins
	if err := s.mcp.change(func(d *mcpDoc) error {
		past := time.Now().Add(-time.Hour)
		d.Apps[0].AccessEnds = &past
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	do(h, "POST", "/mcp", list, bearer(secret)) // and renews
	if n := len(s.store.RecentAudit(99)); n != before {
		t.Errorf("an app at work was logged as refused: %s", whats(s))
	}
	do(h, "POST", "/mcp", list, bearer("cxm_"+strings.Repeat("a", 52)))
	do(h, "GET", "/api/state", "", map[string]string{"Tailscale-User-Login": "stranger@example.com"})
	do(h, "GET", "/agent/commands", "", bearer("nope"))
	got := whats(s)
	for _, want := range []string{"Refused a connected app's token that isn't known", "Refused stranger@example.com: that login may not open the panel", "Refused a wrong agent token from 192.0.2.1"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestArrivals(t *testing.T) {
	s, h := newTestServer(t)
	s.NoteArrivals()
	for _, ip := range []string{"100.64.0.7", "100.64.0.7", "198.51.100.1, 100.64.0.8"} {
		do(h, "GET", "/api/state", "", map[string]string{"Tailscale-User-Login": "owner@example.com", "X-Forwarded-For": ip})
	}
	if got := whats(s); got != "Opened the panel through Tailscale from 100.64.0.8: \nOpened the panel through Tailscale from 100.64.0.7: " {
		t.Errorf("the log says:\n%s", got)
	}
}

func TestOwnLog(t *testing.T) {
	s, h := newTestServer(t)
	if w := do(h, "GET", "/api/gateway-log", "", owner); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("without one: %d %s", w.Code, w.Body)
	}
	l := OpenOwnLog(t.TempDir())
	l.max = 60
	s.OwnLog = l
	for i := range 5 {
		_, _ = l.Write([]byte("line " + strconv.Itoa(i) + " password=hunter2 and more\n"))
	}
	w := do(h, "GET", "/api/gateway-log?lines=3", "", owner)
	if strings.Contains(w.Body.String(), "hunter2") || !strings.Contains(w.Body.String(), "line 4") || strings.Count(w.Body.String(), "line") != 3 {
		t.Errorf("the newest: %s", w.Body)
	}
	if st, err := os.Stat(l.path); err != nil || st.Mode().Perm() != 0o600 || st.Size() > 120 {
		t.Errorf("the file: %v %v", st, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(l.path), "gateway.log.old")); err != nil {
		t.Error(err)
	}
}
