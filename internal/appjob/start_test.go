package appjob

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// swapForLink does what another app with the same media folder could: it
// puts a link in the folder's place.
func swapForLink(t *testing.T, folder, target string) {
	t.Helper()
	if err := os.Rename(folder, folder+".was"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, folder); err != nil {
		t.Fatal(err)
	}
}

// A folder swapped for a link after the install stops the next start.
func TestCheckStart(t *testing.T) {
	e, _, media := testEnv(t)
	if err := e.Run(context.Background(), navidrome(media)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"navidrome", "navidrome.db", "somebody-elses", "Odd_Name"} {
		if err := e.CheckStart(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	music, outside := filepath.Join(media, "music"), t.TempDir()
	swapForLink(t, music, outside)
	if err := e.CheckStart("navidrome"); err == nil || !strings.Contains(err.Error(), "leads out of the media folders, to "+outside) {
		t.Errorf("a link out: %v", err)
	}
	if err := e.CheckStart("somebody-elses"); err != nil {
		t.Errorf("a container that isn't an app's: %v", err)
	}
	// The definition is gone: the folder the owner picked still counts.
	e.Catalogue = nil
	if e.CheckStart("navidrome") == nil {
		t.Error("a link out passes without a definition")
	}
	os.Remove(music)
	if err := os.Symlink(music+".was", music); err != nil {
		t.Fatal(err)
	}
	if err := e.CheckStart("navidrome"); err != nil {
		t.Errorf("a link that stays inside: %v", err)
	}
}

// A job that starts an app looks again too: restoring one from a backup
// checked nothing before.
func TestRestoreRefusesALinkOut(t *testing.T) {
	e, rt, media := testEnv(t)
	if err := e.Run(context.Background(), navidrome(media)); err != nil {
		t.Fatal(err)
	}
	swapForLink(t, filepath.Join(media, "music"), t.TempDir())
	rt.calls = nil
	unpack := func(_ context.Context, _, into string) (string, error) {
		dir := filepath.Join(into, "navidrome")
		return dir, os.MkdirAll(filepath.Join(dir, "data"), 0o755)
	}
	err := e.Restore(context.Background(), "bbbb2222", "navidrome", "backup", unpack)
	if err == nil || !strings.Contains(err.Error(), "leads out of the media folders") || strings.Contains(strings.Join(rt.calls, ","), "up ") {
		t.Errorf("restored onto a link out: %v, calls %v", err, rt.calls)
	}
}

func TestMediaStays(t *testing.T) {
	root := t.TempDir()
	outside, taken := t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(taken, "link")); err != nil {
		t.Fatal(err)
	}
	// A folder no longer among the media folders is fine as it is, and as a link not.
	if err := MediaStays([]string{root}, taken); err != nil {
		t.Errorf("a media folder taken off the list: %v", err)
	}
	if MediaStays([]string{root}, filepath.Join(taken, "link")) == nil {
		t.Error("a link in a folder taken off the list passes")
	}
	if err := MediaStays([]string{root}, filepath.Join(root, "gone")); err != nil {
		t.Errorf("a folder that isn't there: %v", err)
	}
}
