package disks

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A virtual disk is listed without being asked, and the disks nothing uses
// are marked: no mount, no swap, no volume made of them.
func TestReadVirtualAndUnusedDisks(t *testing.T) {
	sys := block(t, "vda", "vdb", "vdc", "vdd", "vde", "mmcblk0", "mmcblk0boot0", "sda")
	put(t, filepath.Join(sys, "vda/vda1/partition"), "1\n")
	put(t, filepath.Join(sys, "vda/vda1/dev"), "254:1\n")
	put(t, filepath.Join(sys, "vdb/dev"), "254:16\n")
	put(t, filepath.Join(sys, "vdc/vdc1/partition"), "1\n") // swap
	put(t, filepath.Join(sys, "vdd/holders/dm-0/dev"), "253:0\n")
	put(t, filepath.Join(sys, "mmcblk0/mmcblk0p2/partition"), "2\n")
	proc, btrfs := t.TempDir(), t.TempDir()
	put(t, filepath.Join(proc, "self/mountinfo"), "22 1 254:1 / / rw,relatime shared:1 - ext4 /dev/vda1 rw\n"+
		"30 22 0:27 / /srv/pool rw - btrfs /dev/mmcblk0p2 rw\n31 22 0:5 / /proc rw - proc proc rw\n")
	put(t, filepath.Join(proc, "swaps"), "Filename\tType\tSize\tUsed\tPriority\n/dev/vdc1 partition 100 0 -2\n")
	if err := os.MkdirAll(filepath.Join(btrfs, "0000-aaaa", "devices", "vde"), 0o755); err != nil {
		t.Fatal(err)
	}
	asked := 0
	r := Reader{Sys: sys, File: filepath.Join(t.TempDir(), "disks.json"), Proc: proc, Btrfs: btrfs,
		Smartctl: func(_ context.Context, args ...string) ([]byte, error) {
			asked++
			if args[len(args)-1] != "/dev/sda" {
				t.Errorf("asked %v", args)
			}
			return []byte(hddOK), nil
		}}
	rep, err := r.Read(context.Background(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"vda": false, "vdb": true, "vdc": false, "vdd": false, "vde": false, "mmcblk0": false, "sda": true}
	if len(rep.Disks) != len(want) {
		t.Fatalf("%d disks: %+v", len(rep.Disks), rep.Disks)
	}
	for _, d := range rep.Disks {
		if unused, ok := want[d.Device]; !ok || d.Unused != unused {
			t.Errorf("%s: unused %v, want %v", d.Device, d.Unused, unused)
		}
		if d.Device != "sda" && (d.Health != Unknown || d.Note == "" || d.ReadAt != nil) {
			t.Errorf("%s has no health to report: %+v", d.Device, d)
		}
	}
	if rep.Disks[0].Kind != "card" || rep.Disks[2].Kind != "virtual" {
		t.Errorf("kinds: %+v", rep.Disks)
	}
	// A reading that still stands is not asked for again, but whether the
	// disk is in use is looked at each time.
	put(t, filepath.Join(proc, "self/mountinfo"), "40 22 8:0 / /mnt rw - ext4 /dev/sda rw\n")
	rep, err = r.Read(context.Background(), time.Now())
	if i := 1; err != nil || asked != 1 || rep.Disks[i].Device != "sda" || rep.Disks[i].Unused || rep.Disks[i].Health != OK {
		t.Errorf("asked %d: %+v, %v", asked, rep.Disks, err)
	}
	r.Proc = ""
	if rep, _ = r.Read(context.Background(), time.Now()); rep.Disks[3].Unused {
		t.Error("without /proc no disk is called unused")
	}
}
