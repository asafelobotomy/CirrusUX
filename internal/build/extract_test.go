package build

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

type entry struct {
	name, link, body string
	typ              byte
	mode             int64
}

func tarGz(t *testing.T, entries ...entry) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Linkname: e.link, Typeflag: e.typ, Mode: e.mode, Size: int64(len(e.body))}
		if e.typ != tar.TypeReg {
			h.Size = 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if e.typ == tar.TypeReg {
			tw.Write([]byte(e.body))
		}
	}
	tw.Close()
	zw.Close()
	return &buf
}

func TestExtract(t *testing.T) {
	dir := t.TempDir()
	src := tarGz(t,
		entry{name: "pax_global_header", typ: tar.TypeXGlobalHeader},
		entry{name: "src/", typ: tar.TypeDir, mode: 0o755},
		entry{name: "src/main.go", typ: tar.TypeReg, mode: 0o644, body: "package main"},
		entry{name: "run.sh", typ: tar.TypeReg, mode: 0o4755, body: "#!/bin/sh"},
		entry{name: "deep/er/file", typ: tar.TypeReg, mode: 0o644, body: "x"},
		entry{name: "link", typ: tar.TypeSymlink, link: "/etc/passwd"},
	)
	if err := Extract(src, dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "src/main.go")); string(b) != "package main" {
		t.Fatalf("main.go: %q", b)
	}
	if fi, _ := os.Stat(filepath.Join(dir, "run.sh")); fi.Mode().Perm() != 0o755 || fi.Mode()&os.ModeSetuid != 0 {
		t.Fatalf("run.sh mode %v", fi.Mode())
	}
	if l, _ := os.Readlink(filepath.Join(dir, "link")); l != "/etc/passwd" {
		t.Fatalf("link %q", l)
	}
}

func TestExtractRefuses(t *testing.T) {
	outside := t.TempDir()
	for name, entries := range map[string][]entry{
		"dotdot":   {{name: "../x", typ: tar.TypeReg, body: "x"}},
		"absolute": {{name: "/tmp/x", typ: tar.TypeReg, body: "x"}},
		"through a link": {
			{name: "out", typ: tar.TypeSymlink, link: outside},
			{name: "out/pwned", typ: tar.TypeReg, body: "x"},
		},
		"over a link": {
			{name: "f", typ: tar.TypeSymlink, link: filepath.Join(outside, "f")},
			{name: "f", typ: tar.TypeReg, body: "x"},
		},
	} {
		dir := t.TempDir()
		if err := Extract(tarGz(t, entries...), dir); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if ents, _ := os.ReadDir(outside); len(ents) != 0 {
		t.Fatalf("wrote outside: %v", ents)
	}
}

// ChownTree changes links themselves, never what they point at, and never
// anything outside the tree.
func TestChownTreeStaysInside(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "a", "b"), 0o755)
	os.WriteFile(filepath.Join(dir, "a", "b", "f"), nil, 0o644)
	os.Symlink(outside, filepath.Join(dir, "a", "link"))
	os.Symlink(filepath.Dir(outside), filepath.Join(dir, "a", "dirlink"))
	uid, gid := os.Getuid(), os.Getgid()
	if uid == 0 {
		uid, gid = 4242, 4242 // only root can give files away
	}
	if err := ChownTree(dir, uid, gid); err != nil {
		t.Fatal(err)
	}
	owner := func(p string) int {
		fi, err := os.Lstat(p)
		if err != nil {
			t.Fatal(err)
		}
		return int(fi.Sys().(*syscall.Stat_t).Uid)
	}
	for _, p := range []string{dir, filepath.Join(dir, "a", "b", "f"), filepath.Join(dir, "a", "link"), filepath.Join(dir, "a", "dirlink")} {
		if owner(p) != uid {
			t.Errorf("%s wasn't handed over", p)
		}
	}
	if os.Getuid() == 0 && owner(outside) != 0 {
		t.Error("a file outside the tree changed owner through a link")
	}
	if err := ChownTree(filepath.Join(dir, "missing"), uid, gid); err == nil {
		t.Error("a missing folder isn't an error")
	}
}
