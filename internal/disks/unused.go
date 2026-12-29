package disks

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// inUse is every block device something uses now: mounted, or swap. The
// keys are device numbers ("8:1") and names ("sda1"). It is nil when Proc
// isn't set or can't be read, and then no disk is called unused.
func (r Reader) inUse() map[string]bool {
	if r.Proc == "" {
		return nil
	}
	f, err := os.Open(filepath.Join(r.Proc, "self/mountinfo"))
	if err != nil {
		return nil
	}
	defer f.Close()
	used := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		// 36 35 98:0 /mnt1 /mnt2 rw,noatime shared:1 - ext3 /dev/root rw
		before, after, ok := strings.Cut(sc.Text(), " - ")
		if f := strings.Fields(before); len(f) > 2 {
			used[f[2]] = true
		}
		// Btrfs mounts have a made-up device number: go by the name too.
		if f := strings.Fields(after); ok && len(f) > 1 {
			used[filepath.Base(f[1])] = true
		}
	}
	if b, err := os.ReadFile(filepath.Join(r.Proc, "swaps")); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if f := strings.Fields(line); len(f) > 0 && strings.HasPrefix(f[0], "/dev/") {
				used[filepath.Base(f[0])] = true
			}
		}
	}
	return used
}

// unused says nothing uses the disk or any part of it: not mounted, not
// swap, and not a piece of an encrypted, LVM, RAID or btrfs volume.
func (r Reader) unused(dev string, used map[string]bool) bool {
	parts := []string{dev}
	entries, _ := os.ReadDir(filepath.Join(r.Sys, dev))
	for _, e := range entries {
		if _, err := os.Stat(filepath.Join(r.Sys, dev, e.Name(), "partition")); err == nil {
			parts = append(parts, filepath.Join(dev, e.Name()))
		}
	}
	for _, p := range parts {
		name := filepath.Base(p)
		if used[name] || used[r.sys(p, "dev")] {
			return false
		}
		if holders, _ := os.ReadDir(filepath.Join(r.Sys, p, "holders")); len(holders) > 0 {
			return false
		}
		if r.Btrfs != "" {
			if m, _ := filepath.Glob(filepath.Join(r.Btrfs, "*", "devices", name)); len(m) > 0 {
				return false
			}
		}
	}
	return true
}
