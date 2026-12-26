package sysinfo

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Counters are the running totals the kernel keeps. The use between two
// readings is their difference.
type Counters struct {
	At       time.Time
	CPUBusy  uint64 // in ticks, over every processor
	CPUTotal uint64
	NetIn    uint64 // bytes, over the real network cards
	NetOut   uint64
}

// Memory is how much there is and how much programs hold, in bytes. What
// the kernel borrows as cache counts as free: it is given back on demand.
type Memory struct{ Total, Used, SwapTotal, SwapUsed uint64 }

// ReadCounters reads the totals from proc (/proc) and sys (/sys).
func ReadCounters(proc, sys string) Counters {
	c := Counters{At: time.Now()}
	stat, _ := os.ReadFile(filepath.Join(proc, "stat"))
	c.CPUBusy, c.CPUTotal = parseCPU(string(stat))
	dev, _ := os.ReadFile(filepath.Join(proc, "net/dev"))
	c.NetIn, c.NetOut = parseNetDev(string(dev), func(name string) bool {
		// A real card has a device behind it. Bridges, tunnels and each
		// container's own end don't, and would count the same bytes twice.
		_, err := os.Stat(filepath.Join(sys, "class/net", name, "device"))
		return err == nil
	})
	return c
}

// parseCPU reads the "cpu" line of /proc/stat. Waiting for a disk is idle.
func parseCPU(stat string) (busy, total uint64) {
	line, _, _ := strings.Cut(stat, "\n")
	f := strings.Fields(line)
	if len(f) < 6 || f[0] != "cpu" {
		return 0, 0
	}
	// user nice system idle iowait irq softirq steal; guest time, after
	// those, is already in user.
	for i, v := range f[1:min(len(f), 9)] {
		n, _ := strconv.ParseUint(v, 10, 64)
		total += n
		if i != 3 && i != 4 {
			busy += n
		}
	}
	return busy, total
}

func parseNetDev(dev string, real func(string) bool) (in, out uint64) {
	for _, line := range strings.Split(dev, "\n") {
		name, rest, ok := strings.Cut(line, ":")
		f := strings.Fields(rest)
		if name = strings.TrimSpace(name); !ok || len(f) < 9 || !real(name) {
			continue
		}
		rx, _ := strconv.ParseUint(f[0], 10, 64)
		tx, _ := strconv.ParseUint(f[8], 10, 64)
		in, out = in+rx, out+tx
	}
	return in, out
}

// Percent is the share of the processors in use between two readings, 0 to
// 100; false when it can't be told (the first reading, or a restart).
func (c Counters) Percent(before Counters) (float64, bool) {
	if before.CPUTotal == 0 || c.CPUTotal <= before.CPUTotal || c.CPUBusy < before.CPUBusy {
		return 0, false
	}
	return 100 * float64(c.CPUBusy-before.CPUBusy) / float64(c.CPUTotal-before.CPUTotal), true
}

// Rates is the network's bytes a second between two readings. Time asleep
// doesn't count: Go's monotonic clock stops with the machine.
func (c Counters) Rates(before Counters) (in, out float64, ok bool) {
	secs := c.At.Sub(before.At).Seconds()
	if before.At.IsZero() || secs <= 0 || c.NetIn < before.NetIn || c.NetOut < before.NetOut {
		return 0, 0, false
	}
	return float64(c.NetIn-before.NetIn) / secs, float64(c.NetOut-before.NetOut) / secs, true
}

// ReadMemory reads proc/meminfo.
func ReadMemory(proc string) Memory {
	b, _ := os.ReadFile(filepath.Join(proc, "meminfo"))
	return parseMemory(string(b))
}

func parseMemory(info string) Memory {
	v := map[string]uint64{}
	for _, line := range strings.Split(info, "\n") {
		k, rest, ok := strings.Cut(line, ":")
		if f := strings.Fields(rest); ok && len(f) > 0 {
			n, _ := strconv.ParseUint(f[0], 10, 64)
			v[k] = n * 1024
		}
	}
	m := Memory{Total: v["MemTotal"], SwapTotal: v["SwapTotal"]}
	m.Used = m.Total - min(v["MemAvailable"], m.Total)
	m.SwapUsed = m.SwapTotal - min(v["SwapFree"], m.SwapTotal)
	return m
}
