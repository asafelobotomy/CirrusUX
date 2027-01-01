package appjob

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"cirrusux/internal/catalogue"
)

func TestInstallWritesStartingFilesOnce(t *testing.T) {
	e, _, media := testEnv(t)
	for i := range e.Catalogue {
		if e.Catalogue[i].ID == "navidrome" {
			e.Catalogue[i].Files = []catalogue.File{{Volume: "data", Path: "conf/app.ini", Lines: []string{"zone={{tz}}"}}, {Volume: "data", Path: "mine", Lines: []string{"theirs"}}}
		}
	}
	data := filepath.Join(e.Host.AppsDir, "navidrome", "data")
	os.MkdirAll(data, 0o750)
	put(t, filepath.Join(data, "mine"), "mine")
	if err := e.Run(context.Background(), navidrome(media)); err != nil {
		t.Fatal(err)
	}
	if got := text(filepath.Join(data, "conf", "app.ini")); got != "zone=UTC\n" {
		t.Errorf("starting file: %q", got)
	}
	if fi, err := os.Stat(filepath.Join(data, "conf", "app.ini")); err != nil || fi.Mode().Perm()&0o007 != 0 {
		t.Errorf("others can read it: %v %v", fi, err)
	}
	if got := text(filepath.Join(data, "mine")); got != "mine" {
		t.Errorf("replaced a file that was there: %q", got)
	}
}

func TestStartingFileStaysInItsFolder(t *testing.T) {
	e, _, _ := testEnv(t)
	dir, outside := t.TempDir(), t.TempDir()
	os.Symlink(outside, filepath.Join(dir, "conf"))
	os.Symlink(filepath.Join(outside, "b"), filepath.Join(dir, "b"))
	if err := e.writeSeed(catalogue.SeedFile{Dir: dir, Path: "conf/a", Text: "x"}); err == nil {
		t.Error("written through a link to a folder")
	}
	_ = e.writeSeed(catalogue.SeedFile{Dir: dir, Path: "b", Text: "x"})
	if l, _ := os.ReadDir(outside); len(l) != 0 {
		t.Errorf("something was made outside the folder: %v", l)
	}
}
