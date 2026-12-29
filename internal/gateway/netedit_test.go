package gateway

import (
	"strings"
	"testing"
	"time"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/snapshot"
)

func TestAccountCreateRemove(t *testing.T) {
	snap := accessSnap()
	snap.Access.Users[3].CreatedByPanel = true // carol
	ok := ActionReq{Action: "account_create", Args: map[string]string{"user": "dave", "role": "user"}}
	c, spec, err := ok.Validate(&snap)
	if err != nil {
		t.Fatal(err)
	}
	if u := spec.undo(c.Args); u.Action != "account_remove" || u.Args["user"] != "dave" {
		t.Errorf("undo %+v", u)
	}
	for _, a := range []ActionReq{
		{Action: "account_create", Args: map[string]string{"user": "alice", "role": "user"}}, // exists
		{Action: "account_create", Args: map[string]string{"user": "Dave", "role": "user"}},  // bad name
		{Action: "account_create", Args: map[string]string{"user": "dave", "role": "root"}},  // bad role
		{Action: "account_remove", Args: map[string]string{"user": "alice"}},                 // not made here
		{Action: "account_remove", Args: map[string]string{"user": "root"}},                  // not a person
	} {
		if _, _, err := a.Validate(&snap); err == nil {
			t.Errorf("%+v should be refused", a)
		}
	}
	c, spec, err = (ActionReq{Action: "account_remove", Args: map[string]string{"user": "carol", "role": "admin"}}).Validate(&snap)
	if err != nil {
		t.Fatal(err)
	}
	if u := spec.undo(c.Args); u.Action != "account_create" || u.Args["role"] != "user" {
		t.Errorf("undo should recreate with the real role: %+v", u)
	}
}

func TestNetActions(t *testing.T) {
	snap := awakeSnap()
	if _, _, err := (ActionReq{Action: "net_dns_set", Args: map[string]string{"servers": "192.0.2.53", "search": "-"}}).Validate(&snap); err == nil {
		t.Error("accepted without the network-edit module")
	}
	snap.NetEdit = &helperapi.NetStatus{Resolved: true, DNS: []string{"192.0.2.1"}, Tailscale: &helperapi.TSPrefs{AcceptDNS: true}}
	c, spec, err := (ActionReq{Action: "net_dns_set", Args: map[string]string{"servers": "192.0.2.53", "search": "lan"}}).Validate(&snap)
	if err != nil {
		t.Fatal(err)
	}
	if u := spec.undo(c.Args); u.Args["servers"] != "192.0.2.1" || u.Args["search"] != "-" {
		t.Errorf("undo should restore the old servers: %+v", u)
	}
	c, spec, err = (ActionReq{Action: "net_tailscale_set", Args: map[string]string{"dns": "no", "routes": "yes"}}).Validate(&snap)
	if err != nil {
		t.Fatal(err)
	}
	if u := spec.undo(c.Args); u.Args["dns"] != "yes" || u.Args["routes"] != "no" {
		t.Errorf("tailscale undo: %+v", u)
	}
	for _, a := range []ActionReq{
		{Action: "net_dns_set", Args: map[string]string{"servers": "127.0.0.1", "search": "-"}},
		{Action: "net_tailscale_set", Args: map[string]string{"dns": "maybe", "routes": "no"}},
		{Action: "net_confirm"}, // nothing pending
	} {
		if _, _, err := a.Validate(&snap); err == nil {
			t.Errorf("%+v should be refused", a)
		}
	}
	snap.NetEdit.Pending = &helperapi.NetPending{Kind: "dns", Deadline: time.Now().Add(time.Minute)}
	for _, a := range []string{"net_confirm", "net_revert"} {
		if _, _, err := (ActionReq{Action: a}).Validate(&snap); err != nil {
			t.Errorf("%s: %v", a, err)
		}
	}
}

// A change the server undid by itself gets its own Changelog line; one
// that was kept or undone by hand, or is still waiting, doesn't.
func TestNetRevertedIsRecorded(t *testing.T) {
	undone := func(s *Server) int {
		n := 0
		for _, e := range s.store.RecentAudit(50) {
			if strings.Contains(e.What, "wasn't kept") {
				n++
			}
		}
		return n
	}
	with := func(p *helperapi.NetPending) snapshot.Snapshot {
		snap := awakeSnap()
		snap.NetEdit = &helperapi.NetStatus{Resolved: true, Pending: p}
		return snap
	}
	late := &helperapi.NetPending{Kind: "dns", What: "DNS servers 192.0.2.53", Deadline: time.Now().Add(-time.Second)}

	s, _ := newTestServer(t)
	_ = s.store.SaveSnapshot(with(late))
	next := with(nil)
	s.noteNetReverted(&next)
	if undone(s) != 1 {
		t.Fatalf("an auto-reverted change wasn't recorded: %+v", s.store.RecentAudit(5))
	}

	s, _ = newTestServer(t)
	_ = s.store.SaveSnapshot(with(late))
	s.record(AuditEntry{Who: "alice", What: netKept})
	s.noteNetReverted(&next)
	if undone(s) != 0 {
		t.Error("a kept change was recorded as undone")
	}

	s, _ = newTestServer(t)
	_ = s.store.SaveSnapshot(with(&helperapi.NetPending{Kind: "dns", What: "DNS", Deadline: time.Now().Add(time.Minute)}))
	s.noteNetReverted(&next)
	still := with(late)
	s.noteNetReverted(&still)
	if undone(s) != 0 {
		t.Error("recorded a change that was undone by hand or is still waiting")
	}
}

func TestAnUndoneNetworkChangeHasNoUndo(t *testing.T) {
	undo := &ActionReq{Action: "net_dns_set", Args: map[string]string{"servers": "-", "search": "-"}}
	change := func(what string) AuditEntry { return AuditEntry{Who: "alice", What: what, Undo: "x", UndoAction: undo} }
	// Newest first, as the log is read.
	list := []AuditEntry{
		change("Set DNS servers to 192.0.2.6"), // still on trial
		{Who: "alice", What: netUndone + " (failed)", Result: "no answer"},
		change("Set DNS servers to 192.0.2.5"), // the undo failed
		{Who: "alice", What: netUndone},
		change("Set DNS servers to 192.0.2.4"),
		{Who: "server", What: netLapsed + "DNS servers 192.0.2.3) wasn't kept within two minutes, so the server undid it"},
		{Who: "alice", What: "Started a system backup"},
		change("Set DNS servers to 192.0.2.3"),
		{Who: "alice", What: netKept},
		change("Set DNS servers to 192.0.2.2"),
	}
	dropNetUndos(list)
	var left []string
	for _, e := range list {
		if e.UndoAction != nil {
			left = append(left, strings.TrimPrefix(e.What, "Set DNS servers to "))
		}
	}
	if got := strings.Join(left, " "); got != "192.0.2.6 192.0.2.5 192.0.2.2" {
		t.Errorf("Undo is still offered for: %s", got)
	}
}
