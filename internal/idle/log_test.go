package idle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLogStaysSmall(t *testing.T) {
	c := &Checker{Log: filepath.Join(t.TempDir(), "idle.log")}
	if err := os.WriteFile(c.Log, []byte(strings.Repeat("an old line\n", logMax/12)), 0o644); err != nil {
		t.Fatal(err)
	}
	c.logLine(time.Now(), "RESUMED one")
	c.logLine(time.Now(), "RESUMED two")
	b, _ := os.ReadFile(c.Log)
	if len(b) > logKeep+100 || !strings.HasPrefix(string(b), "an old line\n") || strings.Count(string(b), "RESUMED") != 2 {
		t.Errorf("%d bytes, starting %.20q", len(b), b)
	}
}
