package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

func TestSendPartOfAFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := files.Rules{Places: []files.Place{{Path: dir}}}
	for _, x := range []struct {
		from, length int64
		want         string
	}{
		{0, 0, "10 10\n0123456789"}, {0, 4, "4 10\n0123"}, {7, 4, "3 10\n789"}, {8, 0, "2 10\n89"},
		{-3, 0, "3 10\n789"}, {-3, 2, "2 10\n78"}, {-99, 0, "10 10\n0123456789"}, {10, 5, "0 10\n"}, {99, 0, "0 10\n"},
	} {
		var out bytes.Buffer
		if err := sendFile(r, files.Request{Op: files.OpPart, Path: dir + "/a", From: x.from, Length: x.length}, &out); err != nil || out.String() != x.want {
			t.Errorf("%d, %d: %q %v", x.from, x.length, out.String(), err)
		}
	}
	var out bytes.Buffer
	if err := sendFile(r, files.Request{Op: files.OpSizes, Path: dir}, &out); err != nil || !strings.Contains(out.String(), `"total":{"size":10,"files":1}`) {
		t.Errorf("sizes: %q %v", out.String(), err)
	}
}

type closedPipe struct{ lines int }

func (c *closedPipe) Write(b []byte) (int, error) {
	if c.lines--; c.lines < 0 {
		return 0, os.ErrClosed
	}
	return len(b), nil
}

func TestCopyFilesSaysHowFar(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := files.Rules{Places: []files.Place{{Path: dir}}}
	q := files.Request{Op: files.OpCopy, Path: dir + "/a", To: dir + "/b", Job: "0123456789abcdef"}
	if err := sendFile(r, q, &closedPipe{}); err == nil {
		t.Error("it went on with nobody reading")
	}
	if l, _ := os.ReadDir(dir); len(l) != 1 {
		t.Errorf("left behind: %v", l)
	}
	var out bytes.Buffer
	if err := sendFile(r, q, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if last := lines[len(lines)-1]; last != `{"done":5,"size":5,"ended":true}` {
		t.Errorf("the last line is %q", last)
	}
}
