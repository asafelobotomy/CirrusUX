package gateway

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// mcpOn is a server with connecting apps switched on.
func mcpOn(t *testing.T, cfg Config) (*Server, http.Handler) {
	t.Helper()
	s, h := newTestServerWith(t, cfg)
	if err := s.store.SaveSnapshot(awakeSnap()); err != nil {
		t.Fatal(err)
	}
	if w := do(h, "PUT", "/api/mcp", `{"on":true}`, ownerPost); w.Code != 200 {
		t.Fatalf("switch on: %d %s", w.Code, w.Body)
	}
	return s, h
}

func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token, "MCP-Protocol-Version": "2025-11-25"}
}

func addMCPKey(t *testing.T, h http.Handler, may string) (secret, id string) {
	t.Helper()
	w := do(h, "POST", "/api/mcp/apps", `{"name":"Desk","may":"`+may+`","days":30}`, ownerPost)
	var v struct {
		Secret string
		App    mcpAppView
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != http.StatusCreated {
		t.Fatalf("make a key: %d %s", w.Code, w.Body)
	}
	return v.Secret, v.App.ID
}

// callTool calls a tool and returns its text, and whether it failed.
func callTool(t *testing.T, h http.Handler, token, name, args string) (string, bool) {
	t.Helper()
	w := do(h, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+name+`","arguments":`+args+`}}`, bearer(token))
	var v struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
		Error *struct{ Message string }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("%s: %d %s", name, w.Code, w.Body)
	}
	if v.Error != nil {
		return v.Error.Message, true
	}
	return v.Result.Content[0].Text, v.Result.IsError
}

func toolNames(t *testing.T, h http.Handler, token string) string {
	t.Helper()
	w := do(h, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, bearer(token))
	var v struct {
		Result struct{ Tools []struct{ Name string } }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}
	out := " "
	for _, x := range v.Result.Tools {
		out += x.Name + " "
	}
	return out
}

func TestMCPNeedsItsOwnToken(t *testing.T) {
	_, h := newTestServer(t)
	for _, p := range []string{"/mcp", "/.well-known/oauth-authorization-server", "/.well-known/oauth-protected-resource/mcp", "/oauth/authorize", "/.well-known/other"} {
		if w := do(h, "GET", p, "", owner); w.Code != http.StatusNotFound {
			t.Errorf("%s while switched off: %d", p, w.Code)
		}
	}
	s, h := mcpOn(t, testConfig())
	secret, id := addMCPKey(t, h, mcpLook)
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	// The panel's own sign-in is no way in, and neither is a git token's shape.
	for name, hdr := range map[string]map[string]string{"nothing": nil, "the panel's sign-in": ownerPost, "a made-up token": bearer("cxm_" + strings.Repeat("a", 52)), "its hash": bearer(hashToken(secret))} {
		w := do(h, "POST", "/mcp", list, hdr)
		if w.Code != http.StatusUnauthorized || !strings.Contains(w.Header().Get("WWW-Authenticate"), `resource_metadata="https://example.com/.well-known/oauth-protected-resource/mcp"`) {
			t.Errorf("%s: %d %q", name, w.Code, w.Header().Get("WWW-Authenticate"))
		}
	}
	if w := do(h, "POST", "/mcp", list, bearer(secret)); w.Code != 200 {
		t.Errorf("with the key: %d %s", w.Code, w.Body)
	}
	// The token opens nothing else.
	if w := do(h, "GET", "/api/state", "", bearer(secret)); w.Code != http.StatusForbidden {
		t.Errorf("the key on the panel's API: %d", w.Code)
	}
	cross := bearer(secret)
	cross["Origin"] = "https://evil.example"
	if w := do(h, "POST", "/mcp", list, cross); w.Code != http.StatusForbidden {
		t.Errorf("from another site: %d", w.Code)
	}
	b, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "mcp.json"))
	if len(b) == 0 || strings.Contains(string(b), secret) {
		t.Error("mcp.json is missing or holds the key itself")
	}
	if w := do(h, "GET", "/api/mcp", "", owner); strings.Contains(w.Body.String(), hashToken(secret)) || strings.Contains(w.Body.String(), s.mcp.read().Secret) {
		t.Error("the page is told a hash or the signing secret")
	}
	if w := do(h, "DELETE", "/api/mcp/apps/"+id, "", ownerPost); w.Code != http.StatusNoContent {
		t.Errorf("disconnect: %d", w.Code)
	}
	if w := do(h, "POST", "/mcp", list, bearer(secret)); w.Code != http.StatusUnauthorized {
		t.Errorf("after disconnecting: %d", w.Code)
	}
}

func TestMCPKeyEndsAndLimits(t *testing.T) {
	s, h := mcpOn(t, testConfig())
	secret, id := addMCPKey(t, h, mcpLook)
	now := time.Now()
	s.mcp.now = func() time.Time { return now }
	for i := range mcpPerMinute + 1 {
		if ok := s.mcp.allowed(id); ok != (i < mcpPerMinute) {
			t.Fatalf("request %d allowed: %v", i, ok)
		}
	}
	if w := do(h, "POST", "/mcp", "{}", bearer(secret)); w.Code != http.StatusTooManyRequests {
		t.Errorf("past the limit: %d", w.Code)
	}
	now = now.Add(31 * 24 * time.Hour)
	if _, ok := s.mcp.check(secret); ok {
		t.Error("a key works after its end")
	}
}

func TestMCPLevels(t *testing.T) {
	cfg := testConfig()
	cfg.Terminal = TerminalConfig{On: true, Host: "homeserver", Port: 22}
	_, h := mcpOn(t, cfg)
	look, _ := addMCPKey(t, h, mcpLook)
	full, id := addMCPKey(t, h, mcpFull)
	if got := toolNames(t, h, look); !strings.Contains(got, " containers ") || strings.Contains(got, "run_command") || strings.Contains(got, "container ") && strings.Contains(got, "restart_") || strings.Contains(got, "propose") {
		t.Errorf("an app that looks gets %s", got)
	}
	for _, x := range []string{"run_command", "restart_container", "wake_server", "sleep_now"} {
		if msg, bad := callTool(t, h, look, x, `{"command":"id","name":"kavita"}`); !bad || !strings.Contains(msg, "Unknown tool") {
			t.Errorf("an app that looks called %s: %s", x, msg)
		}
	}
	names := toolNames(t, h, full)
	for _, x := range []string{" containers ", " restart_container ", " run_command ", " wake_server ", " action_status "} {
		if !strings.Contains(names, x) {
			t.Errorf("full access is missing%s: %s", x, names)
		}
	}
	for _, x := range []string{"ssh_key", "account", "net_", "upgrade", "archive"} {
		if strings.Contains(names, x) {
			t.Errorf("full access offers %s: %s", x, names)
		}
	}
	if w := do(h, "PUT", "/api/mcp/apps/"+id, `{"may":"look"}`, ownerPost); w.Code != 200 {
		t.Fatalf("change: %d", w.Code)
	}
	if got := toolNames(t, h, full); strings.Contains(got, "run_command") {
		t.Errorf("after taking full access away: %s", got)
	}
}

func TestMCPAction(t *testing.T) {
	s, h := mcpOn(t, testConfig())
	full, _ := addMCPKey(t, h, mcpFull)
	go func() {
		c := s.queue.Next(t.Context())
		if c != nil && c.Action == "container_restart" && c.Args["name"] == "kavita" {
			s.queue.Complete(c.ID, true, []string{"kavita", "PASSWORD=hunter2"}, "")
			done, _ := s.queue.Get(c.ID)
			s.recordCommand(done)
		}
	}()
	got, bad := callTool(t, h, full, "restart_container", `{"name":"kavita"}`)
	if bad || !strings.Contains(got, "kavita") || strings.Contains(got, "hunter2") {
		t.Errorf("restart: %v %s", bad, got)
	}
	time.Sleep(50 * time.Millisecond)
	if a := s.store.RecentAudit(1)[0]; a.What != "Restarted kavita (by the app Desk)" || a.Who != "owner@example.com" {
		t.Errorf("the log says %q by %q", a.What, a.Who)
	}
	if got, bad := callTool(t, h, full, "restart_container", `{"name":"nope"}`); !bad || !strings.Contains(got, "unknown container") {
		t.Errorf("a container there isn't: %v %s", bad, got)
	}
	if got, bad := callTool(t, h, full, "wake_server", `{}`); !bad || !strings.Contains(got, "already awake") {
		t.Errorf("wake: %v %s", bad, got)
	}
}

func TestMCPCommands(t *testing.T) {
	cfg := testConfig()
	cfg.Terminal = TerminalConfig{On: true, Host: "homeserver", Port: 22}
	s, h := mcpOn(t, cfg)
	real := s.commandArgv("alice", "echo 'a b'")
	if n := len(real); real[n-1] != "echo 'a b'" || real[n-3] != "--" || !strings.Contains(strings.Join(real, " "), "StrictHostKeyChecking=yes") {
		t.Errorf("ssh is run as %q", real)
	}
	s.mcpCmd = func(_, command string) []string { return []string{"setsid", "/bin/sh", "-c", command} } // a group of its own, as sshd gives
	s.terms.keyOnce.Do(func() {})
	s.terms.keyErr = nil // there may be no ssh-keygen here
	if err := os.MkdirAll(s.termDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.termDir(), "id_ed25519.pub"), []byte("ssh-ed25519 AAAA x"), 0o600); err != nil {
		t.Fatal(err)
	}
	full, id := addMCPKey(t, h, mcpFull)
	if got, bad := callTool(t, h, full, "run_command", `{"command":"id"}`); !bad || !strings.Contains(got, "picked an account") {
		t.Errorf("before an account is picked: %s", got)
	}
	if w := do(h, "PUT", "/api/mcp", `{"account":"-oProxyCommand=x"}`, ownerPost); w.Code != http.StatusBadRequest {
		t.Errorf("a bad account: %d", w.Code)
	}
	if w := do(h, "PUT", "/api/mcp", `{"account":"alice"}`, ownerPost); w.Code != 200 {
		t.Fatalf("pick an account: %d %s", w.Code, w.Body)
	}
	if got, bad := callTool(t, h, full, "run_command", `{"command":"cat; echo /srv/x TOKEN=abc; exit 3","stdin":"in "}`); !bad || !strings.Contains(got, "in /srv/x TOKEN=[secret]") || !strings.Contains(got, "exit code 3") {
		t.Errorf("a command: %v %q", bad, got)
	}
	if a := s.store.RecentAudit(1)[0].What; a != "Ran a command as alice (by the app Desk, with 3 bytes of input): cat; echo /srv/x TOKEN=[secret] exit 3" {
		t.Errorf("the log says %q", a)
	}
	if a := s.store.RecentAudit(1)[0]; a.Result != "exit code 3" || !a.Full {
		t.Errorf("how it ended: %+v", a)
	}
	if got, bad := callTool(t, h, full, "run_command", `{"command":"exec sleep 30","timeout_seconds":1}`); !bad || !strings.Contains(got, "stopped waiting after 1s") {
		t.Errorf("a slow one: %v %q", bad, got)
	}
	if got, _ := callTool(t, h, full, "run_command", `{"command":"head -c 200000 /dev/zero | tr '\\0' x; echo end"}`); len(got) > 70_000 || !strings.HasSuffix(got, "end") || !strings.Contains(got, "bytes left out") {
		t.Errorf("a long answer: %d bytes", len(got))
	}
	// Cutting the app off stops what it has going.
	begun, mark := filepath.Join(t.TempDir(), "begun"), filepath.Join(t.TempDir(), "still-going")
	go func() {
		for i := 0; i < 1000; i++ {
			if _, err := os.Stat(begun); err == nil {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		do(h, "DELETE", "/api/mcp/apps/"+id, "", ownerPost)
	}()
	start := time.Now()
	if got, bad := callTool(t, h, full, "run_command", `{"command":"touch `+begun+`; (sleep 4; touch `+mark+`) & sleep 30; touch `+mark+`"}`); !bad || !strings.Contains(got, "so the command was stopped") || time.Since(start) > 10*time.Second {
		t.Errorf("cut off part-way: %v %q", bad, got)
	}
	time.Sleep(max(0, 5*time.Second-time.Since(start)))
	if _, err := os.Stat(mark); err == nil {
		t.Error("the command went on after the app was cut off")
	}
}
