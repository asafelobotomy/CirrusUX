package agent

import (
	"context"
	"os"
	"strings"
	"testing"

	"cirrusux/internal/offsite"
	"cirrusux/internal/passwords"
	"cirrusux/internal/restore"
)

// The key goes to the helper in the request file only.
func TestBackupSecretsStayOffTheCommandLine(t *testing.T) {
	helper, dir := fileHelper(t, `echo '{"output":["ok"]}'`)
	a := New(Config{Token: "t"}, &Collector{Helper: helper})
	key := "AGE-SECRET-KEY-1" + strings.Repeat("Q", 58)
	file := "homeserver-system-2026-12-20_033000.tar.zst.age"

	res := a.run(context.Background(), command{ID: fileJob, Action: "app_restore", Args: map[string]string{"app": "immich", "file": file}, Secret: key})
	if !res.OK {
		t.Fatal(res.Error)
	}
	if got := read(t, dir+"/calls"); got != "backup-open "+fileJob+"\n" {
		t.Errorf("the helper was run as %q", got)
	}
	if q, err := restore.Parse([]byte(read(t, dir+"/request")), fileJob); err != nil || q.Action != restore.App || q.App != "immich" || q.File != file || q.Key != key {
		t.Errorf("request: %v", err)
	}

	res = a.run(context.Background(), command{ID: fileJob, Action: "backup_copy_set", Secret: "hush-hush",
		Args: map[string]string{"mode": "s3", "url": "https://s3.example.com", "bucket": "home-backups", "key": "AK0001", "keep": "7"}})
	if !res.OK {
		t.Fatal(res.Error)
	}
	if q, err := offsite.ParseRequest([]byte(read(t, dir+"/request"))); err != nil || q.Bucket != "home-backups" || q.Keep != 7 || q.Secret != "hush-hush" {
		t.Errorf("request: %+v %v", q.Settings, err)
	}
	res = a.run(context.Background(), command{ID: fileJob, Action: "passwords_set", Secret: "pst_hush-hush-0123456789"})
	if !res.OK {
		t.Fatal(res.Error)
	}
	if q, err := passwords.ParseRequest([]byte(read(t, dir+"/request"))); err != nil || q.Token != "pst_hush-hush-0123456789" {
		t.Errorf("request: %v", err)
	}
	if got := read(t, dir+"/calls"); strings.Contains(got, "hush") || strings.Contains(got, "QQ") {
		t.Errorf("a secret on the command line: %q", got)
	}
	if left, _ := os.ReadDir(requestsDir); len(left) != 0 {
		t.Errorf("the request stayed: %v", left)
	}
	if res := a.run(context.Background(), command{ID: fileJob, Action: "backup_copy_set", Args: map[string]string{"mode": "sftp", "name": "-x", "keep": "7"}}); res.OK {
		t.Error("a bad address was accepted")
	}
}
