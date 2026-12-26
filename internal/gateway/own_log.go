package gateway

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"cirrusux/internal/redact"
)

// The gateway's own log, for the Logs page. The system journal has it too,
// but the gateway's account may not read that. So a copy goes to a file of
// its own, with secrets masked, and the file before it is kept.

const ownLogMax = 1 << 20

// OwnLog is that copy. It is written to like any log output.
type OwnLog struct {
	mu   sync.Mutex
	path string
	max  int64
}

func OpenOwnLog(dir string) *OwnLog {
	return &OwnLog{path: filepath.Join(dir, "gateway.log"), max: ownLogMax}
}

// Write never fails: a full disk mustn't stop the log it is a copy of.
func (l *OwnLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if st, err := os.Stat(l.path); err == nil && st.Size() >= l.max {
		_ = os.Rename(l.path, l.path+".old")
	}
	if f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		_, _ = f.WriteString(redact.Secrets(string(p)))
		_ = f.Close()
	}
	return len(p), nil
}

// last is its newest n lines, oldest first.
func (l *OwnLog) last(n int) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	old, _ := os.ReadFile(l.path + ".old")
	now, _ := os.ReadFile(l.path)
	all := strings.ToValidUTF8(string(bytes.TrimRight(append(old, now...), "\n")), "�")
	if all == "" {
		return []string{}
	}
	lines := strings.Split(all, "\n")
	return lines[max(0, len(lines)-n):]
}

func (s *Server) getOwnLog(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.URL.Query().Get("lines"))
	if err != nil || n < 1 || n > 1000 {
		n = 200
	}
	lines := []string{}
	if s.OwnLog != nil {
		lines = s.OwnLog.last(n)
	}
	writeJSON(w, lines)
}
