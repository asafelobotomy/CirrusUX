package gateway

import (
	"net/http"
	"strings"
	"testing"

	"cirrusux/internal/helperapi"
)

// On a server that never sleeps, nothing about sleep is offered or tried.
func TestSleepNotSetUp(t *testing.T) {
	s, h := newTestServer(t)
	snap := awakeSnap()
	snap.Features = []string{helperapi.ModBackup}
	if err := s.store.SaveSnapshot(snap); err != nil {
		t.Fatal(err)
	}
	before := len(s.store.RecentAudit(50))
	for _, body := range []string{`{"action":"stay_awake","args":{"minutes":"30"}}`, `{"action":"allow_sleep"}`, `{"action":"sleep_now"}`} {
		for _, at := range []string{"/api/actions/check", "/api/actions"} {
			if w := do(h, "POST", at, body, ownerPost); w.Code != http.StatusConflict || strings.TrimSpace(w.Body.String()) != noSleep {
				t.Errorf("%s %s: %d %s", at, body, w.Code, w.Body)
			}
		}
	}
	if after := len(s.store.RecentAudit(50)); after != before {
		t.Errorf("Activity got %d lines for what was never possible", after-before)
	}
	if w := do(h, "GET", "/api/actions", "", owner); strings.Contains(w.Body.String(), "sleep") || !strings.Contains(w.Body.String(), "backup_run") {
		t.Errorf("the actions: %s", w.Body)
	}
	app := MCPApp{Owner: "owner@example.com", Name: "Desk", May: mcpFull}
	for _, tool := range s.mcpTools(app) {
		if strings.Contains(tool.Name, "sleep") || strings.Contains(tool.Name, "awake") {
			t.Errorf("an app is offered %s", tool.Name)
		}
	}
	for _, tool := range proposalTools(s.store.Snapshot()) {
		if strings.Contains(tool.Name, "sleep") || strings.Contains(tool.Name, "awake") {
			t.Errorf("the chat is offered %s", tool.Name)
		}
	}
	// With the modules, they are.
	snap.Features = []string{helperapi.ModSleep, helperapi.ModStayAwake}
	if err := s.store.SaveSnapshot(snap); err != nil {
		t.Fatal(err)
	}
	if n := len(proposalTools(s.store.Snapshot())); n != 6 {
		t.Errorf("the chat's proposals: %d", n)
	}
	if w := do(h, "POST", "/api/actions/check", `{"action":"allow_sleep"}`, ownerPost); w.Code != http.StatusOK {
		t.Errorf("allow_sleep with the module: %d %s", w.Code, w.Body)
	}
}
