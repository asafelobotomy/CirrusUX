package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sleepNow never suspends while a job or a backup runs, nor when it can't
// tell.
func TestSleepNowWaitsForJobs(t *testing.T) {
	for name, x := range map[string]struct {
		units string // what the pretend systemctl does
		sleep bool
	}{
		"nothing running": {"true", true},
		"a job":           {"echo cirrusux-job-1.service loaded active running", false},
		"can't tell":      {"exit 1", false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			log := filepath.Join(dir, "log")
			for tool, body := range map[string]string{"systemctl": x.units, "systemd-run": "true"} {
				script := "#!/bin/sh\necho \"" + tool + " $*\" >>'" + log + "'\n" + body + "\n"
				if err := os.WriteFile(filepath.Join(dir, tool), []byte(script), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", dir+":/usr/bin:/bin")
			_, err := sleepNow(context.Background(), conf{BackupUnit: "backup"})
			b, _ := os.ReadFile(log)
			if !strings.Contains(string(b), "backup.service") {
				t.Errorf("the backup isn't looked at: %s", b)
			}
			if slept := strings.Contains(string(b), "systemctl suspend"); slept != x.sleep || (err == nil) != x.sleep {
				t.Errorf("sleeps: %v, %v\n%s", slept, err, b)
			}
		})
	}
}
