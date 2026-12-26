package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"cirrusux/internal/appjob"
	"cirrusux/internal/helperapi"
)

// What an install asks about the server's folders: is the disk there, can
// anyone but root change it, and can apps use it.

// diskMounted fails when p belongs on a disk that isn't mounted now: the
// deepest folder in fstab that p is under isn't among the mounts. Files
// would go to the system disk instead, and vanish once the disk is back.
func diskMounted(p string) error {
	fstab, _ := os.ReadFile(rootFile("etc/fstab"))
	mounts, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil
	}
	return mountedIn(p, string(fstab), string(mounts))
}

func mountedIn(p, fstab, mountinfo string) error {
	unescape := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\134`, `\`)
	want := ""
	for _, l := range strings.Split(fstab, "\n") {
		f := strings.Fields(l)
		if len(f) < 3 || strings.HasPrefix(f[0], "#") || !strings.HasPrefix(f[1], "/") {
			continue
		}
		at := filepath.Clean(unescape.Replace(f[1]))
		if at != "/" && (p == at || strings.HasPrefix(p, at+"/")) && len(at) > len(want) {
			want = at
		}
	}
	if want == "" {
		return nil
	}
	for _, l := range strings.Split(mountinfo, "\n") {
		if f := strings.Fields(l); len(f) > 4 && unescape.Replace(f[4]) == want {
			return nil
		}
	}
	return fmt.Errorf("the disk for %s isn't mounted now (%s in /etc/fstab)", p, want)
}

// rootAlone fails when anyone but root could change p or a folder above it:
// root makes and hands over folders there, so a link planted in one could
// lead it elsewhere.
func rootAlone(p string) error {
	for at := p; ; at = filepath.Dir(at) {
		fi, err := os.Lstat(at)
		if err != nil {
			return err
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !fi.IsDir() || !ok || st.Uid != 0 || fi.Mode().Perm()&0o022 != 0 {
			return fmt.Errorf("%s can't hold apps' files: %s must be a folder of root's that nobody else can change", p, at)
		}
		if at == "/" {
			return nil
		}
	}
}

// appsCanUse asks as the apps' own user, so every kind of permission
// counts, access lists too.
func appsCanUse(uid, gid int) func(string, bool) bool {
	return func(p string, write bool) bool {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		args := []string{"-r", p, "-a", "-x", p}
		if write {
			args = append(args, "-a", "-w", p)
		}
		cmd := exec.CommandContext(ctx, "test", args...)
		cmd.Dir = "/"
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}}
		return cmd.Run() == nil
	}
}

// backedUp reports whether the nightly backup takes p.
func (c conf) backedUp(p string) bool {
	b, err := os.ReadFile(rootFile("etc/cirrusux/backup.env"))
	if err != nil {
		return false
	}
	for _, l := range strings.Split(string(b), "\n") {
		v, ok := strings.CutPrefix(l, "BACKUP_PATHS=")
		if !ok {
			continue
		}
		for _, f := range strings.Fields(strings.Trim(v, `"`)) {
			if p == f || strings.HasPrefix(p, strings.TrimSuffix(f, "/")+"/") {
				return true
			}
		}
	}
	return false
}

// appPlaces is where apps' data and cache may go, AppsDir first. Asking for
// the room on a disk doesn't wake it.
func (c conf) appPlaces() []helperapi.Place {
	var out []helperapi.Place
	for _, p := range append([]string{c.AppsDir}, c.AppsPlaces...) {
		pl := helperapi.Place{Path: p, BackedUp: c.backedUp(p)}
		if err := diskMounted(p); err != nil {
			pl.Problem = err.Error()
		} else if _, err := os.Stat(p); err != nil {
			pl.Problem = p + " doesn't exist on the server"
		} else if err := rootAlone(p); err != nil && p != c.AppsDir {
			pl.Problem = err.Error()
		} else {
			pl.Free, _ = appjob.DiskFree(p)
		}
		out = append(out, pl)
	}
	return out
}
