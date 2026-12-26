package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"cirrusux/internal/files"
	"cirrusux/internal/helperapi"
)

func TestFileRules(t *testing.T) {
	c := conf{AppsDir: "/srv/apps", BackupDir: "/srv/backups", MediaRoots: []string{"/srv/media"}, StorageRoots: []string{"/home"}}
	if slices.Contains(c.features().Modules, helperapi.ModFiles) {
		t.Error("the file manager is on without FILES")
	}
	c.Files = "read"
	if !slices.Contains(c.features().Modules, helperapi.ModFiles) || !c.fileRules().ReadOnly {
		t.Error("FILES=read should be on, and only look")
	}
	c.Files = "yes"
	r := c.fileRules()
	locked := map[string]bool{}
	for _, p := range r.Places {
		locked[p.Path] = p.Locked != ""
	}
	want := map[string]bool{"/srv/apps": true, "/srv/backups": true, "/srv/archive": true, "/srv/media": false, "/home": false}
	for p, l := range want {
		if got, ok := locked[p]; !ok || got != l {
			t.Errorf("%s: there %v, locked %v, want locked %v", p, ok, got, l)
		}
	}
	if r.ReadOnly || len(locked) != len(want) {
		t.Errorf("%+v", r)
	}
}

func TestSendFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := files.Rules{Places: []files.Place{{Path: dir}}}
	var out bytes.Buffer
	if err := sendFile(r, files.Request{Op: files.OpGet, Path: dir + "/a"}, &out); err != nil || out.String() != "5\nhello" {
		t.Errorf("%q %v", out.String(), err)
	}
	if err := sendFile(r, files.Request{Op: files.OpDelete, Path: dir + "/a"}, &out); err == nil {
		t.Error("another operation passed as a download")
	}
}
