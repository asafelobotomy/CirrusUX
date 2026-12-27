package gateway

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/offsite"
	"cirrusux/internal/passwords"
	"cirrusux/internal/snapshot"
)

const aBackup = "atlas-system-2026-12-20_033000.tar.zst.age"

func backupSnap() snapshot.Snapshot {
	snap := awakeSnap()
	snap.Backups.Files = []snapshot.BackupFile{{Name: aBackup, Encrypted: true}, {Name: "atlas-system-old.tar.zst"}}
	snap.Apps = []snapshot.App{{ID: "jellyfin", Name: "Jellyfin"}}
	return snap
}

// A key the owner types reaches the agent once, and shows up nowhere else.
func TestActionSecretGoesToTheAgentOnly(t *testing.T) {
	s, h := newTestServer(t)
	if err := s.store.SaveSnapshot(backupSnap()); err != nil {
		t.Fatal(err)
	}
	key := "AGE-SECRET-KEY-1" + strings.Repeat("Q", 58)
	body, _ := json.Marshal(map[string]any{"action": "app_restore", "args": map[string]string{"app": "jellyfin", "file": aBackup}, "secret": "# my key\n" + key + "\n"})
	w := do(h, "POST", "/api/actions", string(body), actor)
	if w.Code != http.StatusAccepted {
		t.Fatalf("post: %d %s", w.Code, w.Body)
	}
	var made struct{ ID string }
	json.Unmarshal(w.Body.Bytes(), &made)
	agent := map[string]string{"Authorization": "Bearer " + token}
	w = do(h, "GET", "/agent/commands", "", agent)
	var cmd struct{ ID, Action, Secret string }
	json.Unmarshal(w.Body.Bytes(), &cmd)
	if cmd.ID != made.ID || cmd.Secret != key {
		t.Errorf("the agent got %s %s, key right: %v", cmd.ID, cmd.Action, cmd.Secret == key)
	}
	if c, _ := s.queue.Get(made.ID); c.secret != "" {
		t.Error("the queue still holds the key")
	}
	do(h, "POST", "/agent/results", `{"id":"`+made.ID+`","ok":true,"output":["started"]}`, agent)
	for _, p := range []string{"/api/actions/" + made.ID, "/api/audit", "/api/state"} {
		if w := do(h, "GET", p, "", owner); strings.Contains(w.Body.String(), "SECRET-KEY") {
			t.Errorf("%s shows the key", p)
		}
	}
	if a := s.store.RecentAudit(1); len(a) != 1 || a[0].What != "Started restoring Jellyfin from "+aBackup {
		t.Errorf("audit %+v", a)
	}
}

func TestBackupActionChecks(t *testing.T) {
	snap := backupSnap()
	key := "AGE-SECRET-KEY-1" + strings.Repeat("Q", 58)
	sftp := map[string]string{"mode": "sftp", "name": "nas.example.net", "port": "22", "user": "copy", "file": "backups", "keep": "14"}
	s3 := map[string]string{"mode": "s3", "url": "https://s3.example.com", "bucket": "home-backups", "key": "AK0001", "keep": "0"}
	for _, a := range []ActionReq{
		{Action: "backup_copy_set", Args: sftp},
		{Action: "backup_copy_set", Args: s3, secret: "hush"},
		{Action: "backup_check", Args: map[string]string{"file": aBackup}, secret: key},
	} {
		if _, _, err := a.Validate(&snap); err != nil {
			t.Errorf("%s: %v", a.Action, err)
		}
	}
	for name, a := range map[string]ActionReq{
		"no key":            {Action: "backup_check", Args: map[string]string{"file": aBackup}},
		"public key":        {Action: "backup_check", Args: map[string]string{"file": aBackup}, secret: "age1abc"},
		"not encrypted":     {Action: "backup_check", Args: map[string]string{"file": "atlas-system-old.tar.zst"}, secret: key},
		"another file":      {Action: "backup_check", Args: map[string]string{"file": "x-" + aBackup}, secret: key},
		"app not installed": {Action: "app_restore", Args: map[string]string{"app": "immich", "file": aBackup}, secret: key},
		"copy when off":     {Action: "backup_copy_now"},
		"secret for sftp":   {Action: "backup_copy_set", Args: sftp, secret: "hush"},
		"no keep":           {Action: "backup_copy_set", Args: map[string]string{"mode": "s3"}},
	} {
		if _, _, err := a.Validate(&snap); err == nil || strings.Contains(err.Error(), "QQ") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestFailedCopyIsATrouble(t *testing.T) {
	s, _ := newTestServer(t)
	snap := backupSnap()
	snap.Backups.Copy = &offsite.Status{Where: "backups on nas.example.net", Last: &offsite.Last{End: time.Now(), Error: "no route to host"}}
	if got := s.serverTroubles(&snap); len(got) != 1 || !strings.Contains(got[0].Title, "nas.example.net failed") {
		t.Errorf("%+v", got)
	}
}

func TestSigningInToAPasswordManager(t *testing.T) {
	var snap snapshot.Snapshot
	if _, _, err := (ActionReq{Action: "passwords_signin"}).Validate(&snap); err == nil {
		t.Error("a server that can't took it")
	}
	snap.Backups.Passwords = &passwords.Status{}
	for _, ok := range []ActionReq{{Action: "passwords_signin"}, {Action: "passwords_signin", secret: "hush hush"}, {Action: "passwords_progress"}, {Action: "passwords_cancel"},
		{Action: "passwords_choose", Args: map[string]string{"options": "0,2"}}} {
		if _, _, err := ok.Validate(&snap); err != nil {
			t.Errorf("%s: %v", ok.Action, err)
		}
	}
	for _, bad := range []ActionReq{{Action: "passwords_signin", secret: "hush\nhush"}, {Action: "passwords_choose"}, {Action: "passwords_choose", Args: map[string]string{"options": "0 2"}}} {
		if _, _, err := bad.Validate(&snap); err == nil || strings.Contains(err.Error(), "hush") {
			t.Errorf("%s: %v", bad.Action, err)
		}
	}
	if !actionSpecs["passwords_progress"].readOnly {
		t.Error("its answer, with the vaults' names, would be logged")
	}
}

func TestPasswordActionsAndTroubles(t *testing.T) {
	snap := awakeSnap()
	set := ActionReq{Action: "passwords_set", secret: "pst_hush-hush-0123456789"}
	if _, _, err := set.Validate(&snap); err == nil {
		t.Error("set on a server that can't")
	}
	p := &passwords.Status{}
	snap.Backups.Passwords = p
	if _, _, err := set.Validate(&snap); err != nil {
		t.Error(err)
	}
	for _, a := range []ActionReq{{Action: "passwords_set"}, {Action: "passwords_set", secret: "two words hush, too many"}, {Action: "passwords_now"}, {Action: "passwords_off"}} {
		if _, _, err := a.Validate(&snap); err == nil || strings.Contains(err.Error(), "hush") {
			t.Errorf("%s: %v", a.Action, err)
		}
	}
	now := time.Now()
	snap.TakenAt = now
	if len(passwordTroubles(&snap)) != 0 {
		t.Error("off is no trouble")
	}
	p.On, p.Since = true, now
	good := &passwords.Last{End: now, OK: true, Items: 3}
	for want, st := range map[string]passwords.Last{
		"failed":     {End: now, Error: "bad token"},
		"far fewer":  {End: now, OK: true, Items: 3, Before: 200},
		"A vault in": {End: now, OK: true, Items: 3, Shrunk: 1},
		"is missing": {End: now, OK: true, Items: 3, Missing: "attachments"},
	} {
		p.Last, p.Good = &st, good
		if got := passwordTroubles(&snap); len(got) != 1 || !strings.Contains(got[0].Title, want) {
			t.Errorf("%s: %+v", want, got)
		}
	}
	p.Last = good
	if got := passwordTroubles(&snap); len(got) != 0 {
		t.Errorf("%+v", got)
	}
	snap.TakenAt = now.Add(4 * 24 * time.Hour)
	if got := passwordTroubles(&snap); len(got) != 1 || !strings.Contains(got[0].Title, "3 days") {
		t.Errorf("%+v", got)
	}
}
