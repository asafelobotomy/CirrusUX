package gateway

import (
	"bufio"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/fsutil"
	"cirrusux/internal/snapshot"
)

// The server's processor, memory and network use over the last week, one
// sample per report. It is kept here, so it can be read while the server
// sleeps; the time asleep is a gap.

const (
	usageKept = 7 * 24 * time.Hour
	// usageEvery thins out the extra reports sent while a job runs.
	usageEvery = 4 * time.Minute
	// usageMax bounds the list whatever the clock does.
	usageMax = int(usageKept / usageEvery)
)

// usageSample is short-named: a week of them goes to the browser.
type usageSample struct {
	At   int64    `json:"t"` // unix seconds
	CPU  *float64 `json:"c,omitempty"`
	Mem  uint64   `json:"m"`
	In   *float64 `json:"i,omitempty"`
	Out  *float64 `json:"o,omitempty"`
	Temp *float64 `json:"h,omitempty"`
}

type usageHistory struct {
	path string
	mu   sync.Mutex
	list []usageSample
	// lines is how many the file holds: samples are appended, and the file
	// is written anew once it holds twice what is kept.
	lines int
}

func openUsage(path string) *usageHistory {
	h := &usageHistory{path: path}
	b, err := os.ReadFile(path)
	if err != nil {
		return h
	}
	for sc := bufio.NewScanner(strings.NewReader(string(b))); sc.Scan(); {
		var s usageSample
		if json.Unmarshal(sc.Bytes(), &s) == nil && s.At > 0 {
			h.list = append(h.list, s)
		}
		h.lines++
	}
	return h
}

// add notes one report's use.
func (h *usageHistory) add(snap *snapshot.Snapshot) {
	u := snap.Usage
	if u == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	at := snap.TakenAt.Unix()
	if n := len(h.list); n > 0 && at-h.list[n-1].At < int64(usageEvery/time.Second) {
		return
	}
	s := usageSample{At: at, CPU: rounded(u.CPU, 10), Mem: u.MemUsed, In: rounded(u.NetIn, 1), Out: rounded(u.NetOut, 1)}
	if n := len(snap.Temps); n > 0 {
		s.Temp = rounded(&snap.Temps[n-1], 10)
	}
	h.list = append(h.list, s)
	old := at - int64(usageKept/time.Second)
	for len(h.list) > usageMax || h.list[0].At < old {
		h.list = h.list[1:]
	}
	if err := h.write(s); err != nil {
		slog.Error("usage history", "err", err)
	}
}

func rounded(v *float64, per float64) *float64 {
	if v == nil {
		return nil
	}
	r := float64(int64(*v*per+0.5)) / per
	return &r
}

func (h *usageHistory) write(s usageSample) error {
	line, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if h.lines++; h.lines > 2*usageMax {
		var b strings.Builder
		for _, x := range h.list {
			l, err := json.Marshal(x)
			if err != nil {
				return err
			}
			b.Write(append(l, '\n'))
		}
		h.lines = len(h.list)
		return fsutil.WriteFile(h.path, []byte(b.String()), 0o600)
	}
	f, err := os.OpenFile(h.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (h *usageHistory) all() []usageSample {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]usageSample{}, h.list...)
}

func (s *Server) getUsage(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]any{"samples": s.usage.all()})
}
