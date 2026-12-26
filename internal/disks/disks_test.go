package disks

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	hddOK = `{"smartctl":{"exit_status":0},"model_name":"Example HDD 4TB","serial_number":"WX12D345678","smart_status":{"passed":true},
"temperature":{"current":34},"power_on_time":{"hours":20123},"ata_smart_attributes":{"table":[{"id":5,"raw":{"value":0}},{"id":197,"raw":{"value":0}}]}}`
	hddWorn = `{"smartctl":{"exit_status":64},"model_name":"Example HDD 4TB","serial_number":"WX12D345678","smart_status":{"passed":true},
"ata_smart_attributes":{"table":[{"id":5,"raw":{"value":8}},{"id":197,"raw":{"value":1}},{"id":198,"raw":{"value":0}}]}}`
	hddFailing = `{"smartctl":{"exit_status":8},"smart_status":{"passed":false}}`
	hddAsleep  = `{"smartctl":{"exit_status":2,"messages":[{"string":"Device is in STANDBY mode, exit(2)","severity":"information"}]}}`
	nvme       = `{"smartctl":{"exit_status":0},"model_name":"Example NVMe","serial_number":"AB","smart_status":{"passed":true},
"nvme_smart_health_information_log":{"critical_warning":0,"available_spare":100,"available_spare_threshold":10,"percentage_used":93,"media_errors":0}}`
	bridge   = `{"smartctl":{"exit_status":1,"messages":[{"string":"/dev/sdb: Unknown USB bridge [0x1234:0x5678]","severity":"error"}]}}`
	noAccess = `{"smartctl":{"exit_status":2,"messages":[{"string":"Smartctl open device: /dev/sda failed: Permission denied","severity":"error"}]}}`
)

func one(t *testing.T, raw string) (Disk, bool) {
	t.Helper()
	d := Disk{Device: "sda", Health: Unknown}
	asleep := parse([]byte(raw), &d, time.Now())
	return d, asleep
}

func kinds(d Disk) []string {
	var k []string
	for _, p := range d.Problems {
		k = append(k, p.Kind)
	}
	return k
}

func TestParse(t *testing.T) {
	if d, _ := one(t, hddOK); d.Health != OK || d.Serial != "5678" || d.TempC != 34 || d.Hours != 20123 || d.ReadAt == nil {
		t.Errorf("healthy: %+v", d)
	}
	if d, _ := one(t, hddWorn); d.Health != Warn || !slices.Equal(kinds(d), []string{"reallocated", "pending"}) || d.Problems[1].Text != "1 sector it can't read" {
		t.Errorf("worn: %+v", d)
	}
	if d, _ := one(t, hddFailing); d.Health != Failing {
		t.Errorf("failing: %+v", d)
	}
	if d, _ := one(t, nvme); d.Health != Warn || d.Worn == nil || *d.Worn != 93 || d.Serial != "AB" {
		t.Errorf("nvme: %+v", d)
	}
	if _, asleep := one(t, hddAsleep); !asleep {
		t.Error("a disk in standby is asleep")
	}
	if d, asleep := one(t, noAccess); asleep || d.Health != Unknown || d.Note == "" {
		t.Errorf("no access isn't sleep: %+v", d)
	}
	if d, _ := one(t, "not json"); d.Health != Unknown || d.Note == "" {
		t.Errorf("nonsense: %+v", d)
	}
}

// block makes a fake /sys/block with the given disks.
func block(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.MkdirAll(filepath.Join(dir, n, "queue"), 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(dir, n, "size"), []byte("2000\n"), 0o644)
		_ = os.WriteFile(filepath.Join(dir, n, "queue", "rotational"), []byte("1\n"), 0o644)
	}
	return dir
}

func TestReadAsksSeldomAndLeavesSleepersBe(t *testing.T) {
	say, asked := hddOK, 0
	r := Reader{Sys: block(t, "sda", "loop0", "zram0", "dm-0", "sr0"), File: filepath.Join(t.TempDir(), "disks.json"),
		Smartctl: func(_ context.Context, args ...string) ([]byte, error) {
			asked++
			if !slices.Contains(args, "--nocheck=standby") || args[len(args)-1] != "/dev/sda" {
				t.Errorf("asked %v", args)
			}
			return []byte(say), nil
		}}
	read := func(at time.Time) Disk {
		t.Helper()
		rep, err := r.Read(context.Background(), at)
		if err != nil || len(rep.Disks) != 1 {
			t.Fatalf("%+v, %v", rep, err)
		}
		return rep.Disks[0]
	}
	now := time.Now()
	if d := read(now); d.Kind != "hdd" || d.Bytes != 2000*512 || d.Health != OK {
		t.Errorf("%+v", d)
	}
	read(now.Add(time.Hour))
	if asked != 1 {
		t.Errorf("asked %d times within the hour", asked)
	}
	say = hddAsleep
	d := read(now.Add(ReadEvery + time.Minute))
	if asked != 2 || !d.Asleep || d.Health != OK || !d.ReadAt.Equal(now) {
		t.Errorf("asleep, its last reading stands: %+v (asked %d)", d, asked)
	}
	say = hddFailing
	if d := read(now.Add(ReadEvery + 6*time.Minute)); d.Health != Failing || d.Asleep {
		t.Errorf("awake again, it is due: %+v", d)
	}
}

func TestReadUSBBridge(t *testing.T) {
	r := Reader{Sys: block(t, "sdb"), File: filepath.Join(t.TempDir(), "disks.json"),
		Smartctl: func(_ context.Context, args ...string) ([]byte, error) {
			if strings.Contains(strings.Join(args, " "), "--device=sat") {
				return []byte(hddOK), nil
			}
			return []byte(bridge), nil
		}}
	if rep, err := r.Read(context.Background(), time.Now()); err != nil || rep.Disks[0].Health != OK {
		t.Errorf("%+v, %v", rep, err)
	}
}
