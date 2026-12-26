package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/snapshot"
)

func TestContainerUsage(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "docker.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	cpu, in := uint64(0), uint64(0)
	mux := http.NewServeMux()
	mux.HandleFunc("/containers/json", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `[{"Id":"bbbbbbbbbbbbbbbb","Names":["/web"],"State":"running","Status":"Up"},{"Id":"aaaaaaaaaaaaaaaa","Names":["/db"],"State":"exited","Status":"Exited (0)"},
			{"Id":"cccccccccccccccc","Names":["/app"],"State":"paused","Status":"Up (Paused)"}]`)
	})
	mux.HandleFunc("/containers/{id}/json", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{}`) })
	mux.HandleFunc("/containers/{id}/stats", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != "bbbbbbbbbbbbbbbb" || r.URL.Query().Get("stream") != "false" {
			t.Errorf("asked for %s", r.URL)
		}
		fmt.Fprintf(w, `{"cpu_stats":{"cpu_usage":{"total_usage":%d}},"memory_stats":{"usage":1000,"stats":{"inactive_file":400}},"networks":{"eth0":{"rx_bytes":%d,"tx_bytes":0}}}`, cpu, in)
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Close()

	c := &Collector{DockerSocket: socket}
	find := func() snapshot.Container {
		t.Helper()
		cs, err := c.containers(context.Background(), true)
		if err != nil || len(cs) != 3 || cs[0].Name != "app" || cs[0].Health != "paused" || cs[1].Name != "db" {
			t.Fatalf("%+v %v", cs, err)
		}
		return cs[2]
	}
	if w := find(); w.MemBytes != 600 || w.CPU != nil {
		t.Errorf("a first reading has memory and no rate: %+v", w)
	}
	time.Sleep(20 * time.Millisecond)
	cpu, in = 1e6, 5000
	if w := find(); w.CPU == nil || *w.CPU <= 0 || w.NetIn == nil || *w.NetIn <= 0 || *w.NetOut != 0 {
		t.Errorf("a second reading has rates: %+v", w)
	}
	cpu = 0 // restarted
	if w := find(); w.CPU != nil {
		t.Errorf("a restart has no rate yet: %+v", w)
	}
	// A command's own look at the list doesn't ask, or reset the totals.
	before := len(c.used.containers)
	if cs, _ := c.containers(context.Background(), false); cs[2].MemBytes != 0 || len(c.used.containers) != before {
		t.Errorf("%+v", cs[2])
	}
}

func TestHostUsage(t *testing.T) {
	proc, sys := t.TempDir(), t.TempDir()
	write := func(name, text string) {
		p := filepath.Join(proc, name)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.MkdirAll(filepath.Join(sys, "class/net/eth0/device"), 0o755)
	c := &Collector{ProcPath: proc, SysPath: sys}
	if c.hostUsage() != nil {
		t.Error("nothing to read is nothing to say")
	}
	write("meminfo", "MemTotal: 100 kB\nMemAvailable: 25 kB\n")
	write("stat", "cpu 10 0 0 90 0 0 0 0\n")
	write("net/dev", "eth0: 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0\n")
	if u := c.hostUsage(); u.CPU != nil || u.MemUsed != 75*1024 {
		t.Errorf("%+v", u)
	}
	time.Sleep(5 * time.Millisecond)
	write("stat", "cpu 60 0 0 140 0 0 0 0\n")
	u := c.hostUsage()
	if u.CPU == nil || *u.CPU != 50 || u.NetIn == nil {
		t.Errorf("%+v", u)
	}
	b, _ := json.Marshal(u)
	if !strings.Contains(string(b), `"cpu":50`) {
		t.Errorf("%s", b)
	}
}
