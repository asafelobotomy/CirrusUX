package sysinfo

import (
	"testing"
	"time"
)

func TestParseCPU(t *testing.T) {
	busy, total := parseCPU("cpu  100 10 50 800 40 0 5 0 30 0\ncpu0 1 2 3\n")
	if busy != 165 || total != 1005 {
		t.Errorf("busy %d of %d; idle and disk waits aren't busy, and guest time counts once", busy, total)
	}
	if b, n := parseCPU("intr 5"); b != 0 || n != 0 {
		t.Errorf("no cpu line: %d %d", b, n)
	}
}

func TestParseNetDev(t *testing.T) {
	dev := `Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo: 999 1 0 0 0 0 0 0 999 1 0 0 0 0 0 0
enp1s0: 1000 1 0 0 0 0 0 0 200 1 0 0 0 0 0 0
veth12:5000 1 0 0 0 0 0 0 5000 1 0 0 0 0 0 0
 wlan0: 10 1 0 0 0 0 0 0 20 1 0 0 0 0 0 0
`
	in, out := parseNetDev(dev, func(n string) bool { return n == "enp1s0" || n == "wlan0" })
	if in != 1010 || out != 220 {
		t.Errorf("in %d out %d", in, out)
	}
}

func TestUseBetweenReadings(t *testing.T) {
	at := time.Now()
	a := Counters{At: at, CPUBusy: 100, CPUTotal: 1000, NetIn: 1000, NetOut: 500}
	b := Counters{At: at.Add(10 * time.Second), CPUBusy: 150, CPUTotal: 1200, NetIn: 3000, NetOut: 500}
	if p, ok := b.Percent(a); !ok || p != 25 {
		t.Errorf("percent %v %v", p, ok)
	}
	if in, out, ok := b.Rates(a); !ok || in != 200 || out != 0 {
		t.Errorf("rates %v %v %v", in, out, ok)
	}
	if _, ok := a.Percent(Counters{}); ok {
		t.Error("the first reading has nothing to compare with")
	}
	if _, _, ok := a.Rates(b); ok {
		t.Error("counters that went back say nothing")
	}
}

func TestParseMemory(t *testing.T) {
	m := parseMemory("MemTotal: 1000 kB\nMemFree: 10 kB\nMemAvailable: 600 kB\nSwapTotal: 100 kB\nSwapFree: 75 kB\n")
	if m.Total != 1024000 || m.Used != 400*1024 || m.SwapUsed != 25*1024 {
		t.Errorf("%+v", m)
	}
}
