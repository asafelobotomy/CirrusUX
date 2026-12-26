package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMountedIn(t *testing.T) {
	const fstab = `# a comment /mnt/comment ext4
UUID=1 / ext4 defaults 0 1
UUID=2 /mnt/pool ext4 defaults 0 2
UUID=3 /mnt/pool/inner ext4 defaults 0 2
UUID=4 /mnt/with\040space ext4 defaults 0 2
UUID=5 none swap sw 0 0
`
	const mounts = `22 1 8:1 / / rw - ext4 /dev/sda1 rw
30 22 8:2 / /mnt/pool rw - ext4 /dev/sdb1 rw
31 22 8:4 / /mnt/with\040space rw - ext4 /dev/sdd1 rw`
	for p, ok := range map[string]bool{
		"/srv/media": true, "/mnt/pool": true, "/mnt/pool/Music": true, "/mnt/pool2": true, "/mnt/comment/x": true,
		"/mnt/with space/x": true, "/mnt/pool/inner": false, "/mnt/pool/inner/x": false,
	} {
		if err := mountedIn(p, fstab, mounts); (err == nil) != ok {
			t.Errorf("%s: %v", p, err)
		}
	}
	if err := mountedIn("/mnt/pool/Music", fstab, "22 1 8:1 / / rw - ext4 /dev/sda1 rw"); err == nil || !strings.Contains(err.Error(), "/mnt/pool in /etc/fstab") {
		t.Errorf("a disk that's gone: %v", err)
	}
}

func TestRootAlone(t *testing.T) {
	if err := rootAlone("/usr/bin"); err != nil {
		t.Error(err)
	}
	// Anyone can put things in /tmp, so nothing below it will do.
	if rootAlone(t.TempDir()) == nil {
		t.Error("a folder under /tmp passed")
	}
	if rootAlone("/nowhere/at/all") == nil {
		t.Error("a folder that isn't there passed")
	}
}

func TestAppPlaces(t *testing.T) {
	dir := t.TempDir()
	open := filepath.Join(dir, "open") // below /tmp, which anyone can change
	os.Mkdir(open, 0o755)
	c := conf{AppsDir: dir, AppsPlaces: []string{filepath.Join(dir, "gone"), open}}
	got := c.appPlaces()
	if len(got) != 3 || got[0].Problem != "" || got[0].Free == 0 || !strings.Contains(got[1].Problem, "doesn't exist") || got[2].Problem == "" {
		t.Errorf("places = %+v", got)
	}
}

func TestPlacesSetting(t *testing.T) {
	c, err := loadConf(writeConf(t, "APPS_PLACES=/mnt/big/apps /mnt/ssd/apps\n"))
	if err != nil || len(c.AppsPlaces) != 2 {
		t.Errorf("%+v %v", c.AppsPlaces, err)
	}
	for _, bad := range []string{"relative", "/mnt/../etc"} {
		if _, err := loadConf(writeConf(t, "APPS_PLACES="+bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if os.Getuid() != 0 {
		return
	}
	d, _ := os.MkdirTemp("/var/lib", "cirrusux-test-")
	defer os.RemoveAll(d)
	if appsCanUse(65534, 65534)(d, false) || !appsCanUse(65534, 65534)("/usr", false) || appsCanUse(65534, 65534)("/usr", true) {
		t.Error("the apps' user isn't asked about what it can do")
	}
}
