package agent

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/snapshot"
)

// parseBackupJournal finds the last run of the backup unit in
// `journalctl -o short-iso` output that ended, and when one started that
// hasn't: it still runs, or the server went down under it.
func parseBackupJournal(lines []string, unit string, now time.Time) (last *snapshot.BackupRun, since time.Time) {
	base := strings.TrimSuffix(unit, ".service")
	var run *snapshot.BackupRun
	for _, line := range lines {
		at, rest, ok := splitTS(line, now)
		if !ok {
			continue
		}
		switch {
		case strings.Contains(rest, "Starting "+base):
			if run != nil && !run.End.IsZero() {
				last = run
			}
			run = &snapshot.BackupRun{Start: at}
		case run == nil:
			continue
		case strings.Contains(rest, "Failed with result") || strings.Contains(rest, "Failed to start "+base):
			run.End, run.OK = at, false
		case strings.Contains(rest, "Finished "+base) || strings.Contains(rest, "Deactivated successfully"):
			if run.End.IsZero() {
				run.End, run.OK = at, true
			}
		default:
			// The backup script's last line: "OK <size> <archive>", logged
			// as "host script[pid]: OK 2.0G name". Nothing else matches, so
			// a tar warning that happens to say "OK" is not taken for it.
			if m := backupOKLine.FindStringSubmatch(rest); m != nil {
				run.Summary = m[1]
			}
		}
	}
	if run != nil && run.End.IsZero() {
		return last, run.Start
	}
	return run, time.Time{}
}

// backupOKLine matches the script's success line after the "[pid]: " the
// journal puts in front of it.
var backupOKLine = regexp.MustCompile(`\]: (OK \S+ \S+)$`)

var (
	avScanned  = regexp.MustCompile(`Scanned files:\s*(\d+)`)
	avInfected = regexp.MustCompile(`Infected files:\s*(\d+)`)
	avEnd      = regexp.MustCompile(`End Date:\s*(\d{4}:\d{2}:\d{2} \d{2}:\d{2}:\d{2})`)
	// "/srv/media/a file.zip: Win.Test.EICAR_HDB-1 FOUND": the path is
	// kept, the signature's name isn't.
	avFound = regexp.MustCompile(`^(/.*): \S+ FOUND$`)
)

// parseClamAV reads the last clamscan summary block, and the infected files
// the scan listed before it.
func parseClamAV(lines []string) *snapshot.ClamAV {
	var res *snapshot.ClamAV
	var cur snapshot.ClamAV
	for _, line := range lines {
		if m := avFound.FindStringSubmatch(line); m != nil && len(cur.Found) < snapshot.MaxFound && len(m[1]) <= 4096 {
			cur.Found = append(cur.Found, m[1])
		}
		if m := avScanned.FindStringSubmatch(line); m != nil {
			cur.Files, _ = strconv.Atoi(m[1])
		}
		if m := avInfected.FindStringSubmatch(line); m != nil {
			cur.Infected, _ = strconv.Atoi(m[1])
		}
		if m := avEnd.FindStringSubmatch(line); m != nil {
			if t, err := time.ParseInLocation("2006:01:02 15:04:05", m[1], logZone); err == nil {
				cur.At = t
				c := cur
				res = &c
				cur = snapshot.ClamAV{}
			}
		}
	}
	return res
}
