package agent

import (
	"cmp"
	"context"
	"runtime"
	"sync"
	"time"

	"cirrusux/internal/disks"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/snapshot"
	"cirrusux/internal/sysinfo"
)

// What the machine and each container use. The kernel and Docker keep
// running totals, so each report has the average since the one before, and
// nothing samples in between. A first report has no rates yet.

type containerTotals struct {
	at      time.Time
	cpu     uint64 // nanoseconds of processor time
	in, out uint64
}

// usage remembers the totals of the last report.
type usage struct {
	mu         sync.Mutex
	host       sysinfo.Counters
	containers map[string]containerTotals
}

func (c *Collector) hostUsage() *snapshot.Usage {
	proc, sys := cmp.Or(c.ProcPath, "/proc"), cmp.Or(c.SysPath, "/sys")
	now, mem := sysinfo.ReadCounters(proc, sys), sysinfo.ReadMemory(proc)
	if mem.Total == 0 {
		return nil // no /proc to read
	}
	c.used.mu.Lock()
	before := c.used.host
	c.used.host = now
	c.used.mu.Unlock()
	u := &snapshot.Usage{CPUs: runtime.NumCPU(), MemTotal: mem.Total, MemUsed: mem.Used, SwapTotal: mem.SwapTotal, SwapUsed: mem.SwapUsed}
	if p, ok := now.Percent(before); ok {
		u.CPU = &p
	}
	if in, out, ok := now.Rates(before); ok {
		u.NetIn, u.NetOut = &in, &out
	}
	return u
}

type dockerStats struct {
	CPU struct {
		Usage struct {
			Total uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
	} `json:"cpu_stats"`
	Memory struct {
		Usage uint64            `json:"usage"`
		Stats map[string]uint64 `json:"stats"`
	} `json:"memory_stats"`
	Networks map[string]struct {
		In  uint64 `json:"rx_bytes"`
		Out uint64 `json:"tx_bytes"`
	} `json:"networks"`
}

// statsAtOnce is how many containers are asked about at the same time: a
// Docker too old for one-shot takes a second or two over each.
const statsAtOnce = 8

// containerUsage fills in what each running container uses. ids are their
// IDs, in the same order. One that doesn't answer is left without.
func (c *Collector) containerUsage(ctx context.Context, list []snapshot.Container, ids []string) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	slots := make(chan struct{}, statsAtOnce)
	next, nextMu := map[string]containerTotals{}, sync.Mutex{}
	for i := range list {
		if list[i].State != "running" {
			continue
		}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			var st dockerStats
			if getJSON(ctx, c.docker(), "http://docker/containers/"+ids[i]+"/stats?stream=false&one-shot=true", &st) != nil {
				return
			}
			now := st.totals()
			nextMu.Lock()
			next[ids[i]] = now
			nextMu.Unlock()
			list[i].MemBytes = st.memory()
			c.used.mu.Lock()
			before := c.used.containers[ids[i]]
			c.used.mu.Unlock()
			now.since(before, &list[i])
		})
	}
	wg.Wait()
	c.used.mu.Lock()
	c.used.containers = next
	c.used.mu.Unlock()
}

func (st dockerStats) totals() containerTotals {
	t := containerTotals{at: time.Now(), cpu: st.CPU.Usage.Total}
	for _, n := range st.Networks {
		t.in, t.out = t.in+n.In, t.out+n.Out
	}
	return t
}

// memory leaves out files kept in memory that can be dropped at any time,
// as `docker stats` does. The name differs between cgroup versions.
func (st dockerStats) memory() uint64 {
	cache := cmp.Or(st.Memory.Stats["inactive_file"], st.Memory.Stats["total_inactive_file"])
	return st.Memory.Usage - min(cache, st.Memory.Usage)
}

// since fills in the rates between two readings. Totals that went back mean
// the container restarted, which has no rate yet.
func (t containerTotals) since(before containerTotals, ct *snapshot.Container) {
	secs := t.at.Sub(before.at).Seconds()
	if before.at.IsZero() || secs <= 0 || t.cpu < before.cpu || t.in < before.in || t.out < before.out {
		return
	}
	cpu := 100 * float64(t.cpu-before.cpu) / 1e9 / secs / float64(runtime.NumCPU())
	in, out := float64(t.in-before.in)/secs, float64(t.out-before.out)/secs
	ct.CPU, ct.NetIn, ct.NetOut = &cpu, &in, &out
}

// collectDisks reports each disk's health (the helper keeps the readings).
func (c *Collector) collectDisks(ctx context.Context, s *snapshot.Snapshot, errf func(string, ...any)) {
	var rep disks.Report
	if err := c.helper(ctx, helperapi.CmdDiskHealth, &rep); err != nil {
		errf("disk health: %v", err)
		return
	}
	s.Disks = rep.Disks
}
