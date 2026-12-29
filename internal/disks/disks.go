// Package disks reads what each disk says about its own health (SMART),
// through smartctl. Root's helper runs it; the agent reports the result.
//
// A disk that has spun down is left asleep: its last reading stands until
// it is awake at a time it is due.
package disks

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/fsutil"
)

// ReadEvery is how long a reading stands. Asking resets some disks' own
// sleep timers, so it isn't done with every report.
const ReadEvery = 6 * time.Hour

// How a disk is doing.
const (
	OK      = "ok"
	Warn    = "warn"    // worn or damaged in places: plan to replace it
	Failing = "failing" // it expects to fail, by its own measure
	Unknown = "unknown" // it doesn't say
)

// Disk is one disk and its last reading.
type Disk struct {
	Device string `json:"device"` // sda, nvme0n1
	Model  string `json:"model,omitempty"`
	// Serial is the end of its serial number, to tell two alike apart.
	Serial string `json:"serial,omitempty"`
	Kind   string `json:"kind"` // hdd, ssd, nvme, virtual or card
	Bytes  int64  `json:"bytes"`
	Health string `json:"health"`
	// Problems say what is wrong, a sentence each.
	Problems []Problem `json:"problems,omitempty"`
	TempC    int       `json:"tempC,omitempty"`
	Hours    int       `json:"hours,omitempty"` // powered on
	// Worn is how much of a flash disk's rated life is used, in percent;
	// nil when it doesn't say.
	Worn *int `json:"worn,omitempty"`
	// Note is why there is no reading.
	Note   string     `json:"note,omitempty"`
	ReadAt *time.Time `json:"readAt,omitempty"`
	Asleep bool       `json:"asleep,omitempty"`
	// Unused says nothing on the disk is mounted or part of another disk:
	// a new disk, or one that was never set up (unused.go).
	Unused bool `json:"unused,omitempty"`
}

// Problem is one thing wrong. Kind stays the same while a count grows.
type Problem struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// Report is what the helper prints and keeps.
type Report struct {
	Disks []Disk `json:"disks"`
}

// Reader finds and reads the disks; tests replace its parts.
type Reader struct {
	Sys  string // /sys/block
	File string // where the last report is kept
	// Proc is /proc and Btrfs is /sys/fs/btrfs, to find the disks nothing
	// uses. With Proc empty no disk is called unused.
	Proc, Btrfs string
	// Smartctl runs smartctl and returns what it printed. Its exit code
	// is in the JSON, so an exit that isn't 0 is not an error here.
	Smartctl func(ctx context.Context, args ...string) ([]byte, error)
}

var deviceRe = regexp.MustCompile(`^(sd[a-z]{1,3}|nvme[0-9]{1,3}n[0-9]{1,3}|x?vd[a-z]{1,3}|mmcblk[0-9]{1,3})$`)

// silent is why a kind of disk is never asked: it has no health to report.
var silent = map[string]string{
	"virtual": "A virtual disk: it doesn't report its health",
	"card":    "A memory card: it doesn't report its health",
}

// Read reports every disk, asking only those whose reading is due.
func (r Reader) Read(ctx context.Context, now time.Time) (Report, error) {
	entries, err := os.ReadDir(r.Sys)
	if err != nil {
		return Report{}, err
	}
	was := Report{}
	if b, err := os.ReadFile(r.File); err == nil {
		_ = json.Unmarshal(b, &was)
	}
	out := Report{Disks: []Disk{}}
	used := r.inUse()
	for _, e := range entries {
		dev := e.Name()
		if !deviceRe.MatchString(dev) || r.sys(dev, "size") == "0" { // 0: an empty card reader
			continue
		}
		d := Disk{Device: dev, Kind: r.kind(dev), Health: Unknown}
		if n, err := strconv.ParseInt(r.sys(dev, "size"), 10, 64); err == nil {
			d.Bytes = n * 512 // sysfs counts 512-byte sectors whatever the disk's own
		}
		unused := used != nil && r.unused(dev, used)
		if note, ok := silent[d.Kind]; ok {
			d.Note, d.Unused = note, unused
			out.Disks = append(out.Disks, d)
			continue
		}
		i := slices.IndexFunc(was.Disks, func(o Disk) bool { return o.Device == dev && o.Bytes == d.Bytes })
		if i >= 0 && was.Disks[i].ReadAt != nil && now.Sub(*was.Disks[i].ReadAt) < ReadEvery && now.After(*was.Disks[i].ReadAt) {
			d = was.Disks[i]
		} else {
			asleep := r.ask(ctx, &d, now)
			if asleep && i >= 0 && was.Disks[i].ReadAt != nil {
				d = was.Disks[i]
			}
			d.Asleep = asleep
		}
		d.Unused = unused
		out.Disks = append(out.Disks, d)
	}
	return out, fsutil.WriteJSON(r.File, out, 0o600)
}

func (r Reader) sys(dev, name string) string {
	b, _ := os.ReadFile(filepath.Join(r.Sys, dev, name))
	return strings.TrimSpace(string(b))
}

func (r Reader) kind(dev string) string {
	switch {
	case strings.HasPrefix(dev, "nvme"):
		return "nvme"
	case strings.HasPrefix(dev, "vd"), strings.HasPrefix(dev, "xvd"):
		return "virtual"
	case strings.HasPrefix(dev, "mmcblk"):
		return "card"
	case r.sys(dev, "queue/rotational") == "0":
		return "ssd"
	}
	return "hdd"
}

// ask reads one disk into d, or says it is asleep.
func (r Reader) ask(ctx context.Context, d *Disk, now time.Time) (asleep bool) {
	args := []string{"--json", "--all", "--nocheck=standby"}
	raw, err := r.Smartctl(ctx, append(args, "/dev/"+d.Device)...)
	if err == nil && strings.Contains(string(raw), "Unknown USB bridge") {
		// Most USB cases pass SATA commands on, known to smartctl or not.
		raw, err = r.Smartctl(ctx, append(args, "--device=sat", "/dev/"+d.Device)...)
	}
	if err != nil {
		d.Note = "smartctl didn't answer"
		return false
	}
	return parse(raw, d, now)
}

// answer is the part of smartctl's JSON used here.
type answer struct {
	Smartctl struct {
		Exit     int `json:"exit_status"`
		Messages []struct {
			Text     string `json:"string"`
			Severity string `json:"severity"`
		} `json:"messages"`
	} `json:"smartctl"`
	Model  string `json:"model_name"`
	Serial string `json:"serial_number"`
	Status *struct {
		Passed bool `json:"passed"`
	} `json:"smart_status"`
	Temp struct {
		Current int `json:"current"`
	} `json:"temperature"`
	Hours struct {
		Hours int `json:"hours"`
	} `json:"power_on_time"`
	Endurance *struct {
		Used int `json:"current_percent"`
	} `json:"endurance_used"`
	ATA struct {
		Table []struct {
			ID  int `json:"id"`
			Raw struct {
				Value int64 `json:"value"`
			} `json:"raw"`
		} `json:"table"`
	} `json:"ata_smart_attributes"`
	NVMe *struct {
		Critical    int   `json:"critical_warning"`
		Spare       int   `json:"available_spare"`
		SpareMin    int   `json:"available_spare_threshold"`
		Used        int   `json:"percentage_used"`
		MediaErrors int64 `json:"media_errors"`
	} `json:"nvme_smart_health_information_log"`
}

const (
	exitNotOpened = 1 << 1 // not opened, or left asleep
	wornOut       = 90
	maxProblems   = 8
)

func parse(raw []byte, d *Disk, now time.Time) (asleep bool) {
	var a answer
	if json.Unmarshal(raw, &a) != nil {
		d.Note = "smartctl's answer couldn't be read"
		return false
	}
	if a.Status == nil && a.Smartctl.Exit&exitNotOpened != 0 {
		failed := ""
		for _, m := range a.Smartctl.Messages {
			if strings.Contains(m.Text, "STANDBY") || strings.Contains(m.Text, "SLEEP") {
				return true
			}
			if m.Severity == "error" {
				failed = m.Text
			}
		}
		if failed == "" {
			return true // it says so in plain text only
		}
	}
	d.ReadAt = &now
	d.Model, d.TempC, d.Hours = a.Model, a.Temp.Current, a.Hours.Hours
	if n := len(a.Serial); n > 0 {
		d.Serial = a.Serial[max(0, n-4):]
	}
	add := func(kind, format string, v ...any) {
		if len(d.Problems) < maxProblems {
			d.Problems = append(d.Problems, Problem{kind, fmt.Sprintf(format, v...)})
		}
	}
	if a.Endurance != nil {
		d.Worn = &a.Endurance.Used
	}
	if n := a.NVMe; n != nil {
		d.Worn = &n.Used
		if n.MediaErrors > 0 {
			add("media", "%s it couldn't read or write", count(n.MediaErrors, "time", "times"))
		}
		if n.SpareMin > 0 && n.Spare < n.SpareMin {
			add("spare", "Its spare space is down to %d%%", n.Spare)
		}
	}
	for _, x := range a.ATA.Table {
		if x.Raw.Value <= 0 {
			continue
		}
		switch x.ID {
		case 5:
			add("reallocated", "%s replaced with spares", count(x.Raw.Value, "damaged sector", "damaged sectors"))
		case 197:
			add("pending", "%s it can't read", count(x.Raw.Value, "sector", "sectors"))
		case 198:
			add("uncorrectable", "%s found damaged by its own test", count(x.Raw.Value, "sector", "sectors"))
		}
	}
	if d.Worn != nil && *d.Worn >= wornOut {
		add("worn", "%d%% of its rated life is used", *d.Worn)
	}
	switch {
	case a.Status != nil && !a.Status.Passed || a.NVMe != nil && a.NVMe.Critical != 0:
		d.Health = Failing
	case len(d.Problems) > 0:
		d.Health = Warn
	case a.Status != nil:
		d.Health = OK
	default:
		d.Note = "This disk doesn't report its health"
	}
	return false
}

func count(n int64, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.FormatInt(n, 10) + " " + many
}
