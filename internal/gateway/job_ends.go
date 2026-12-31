package gateway

import (
	"cmp"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"cirrusux/internal/snapshot"
)

// Some actions only start something: an install, a backup, a scan. Its end
// is in a later report of the server's, and goes in the same entry.

// startsJob are the actions whose end is waited for that way.
var startsJob = map[string]bool{
	"app_install": true, "app_configure": true, "app_password": true, "app_update": true, "app_remove": true, "app_restore": true, "backup_check": true, "os_upgrade": true, "archive_delete": true,
	"self_upgrade": true, "self_rollback": true, "setup_apply": true, "tailscale_signin": true,
	"backup_run": true, "backup_copy_now": true, "passwords_now": true, "passwords_set": true, "av_run": true,
}

const cameLate = "the answer came late"

// noteEnds adds how things ended, as far as a report says.
func (s *Server) noteEnds(snap *snapshot.Snapshot) {
	for _, e := range s.store.RecentAudit(auditKeep) {
		if e.Job == "" || e.Result != "" && e.Result != cameLate {
			continue
		}
		if how := endOf(e, snap); how != "" {
			s.endEntry(e.ID, e.Who, e.What, how)
		}
	}
}

func endOf(e AuditEntry, snap *snapshot.Snapshot) string {
	switch e.Job {
	case "backup_run":
		if r := snap.Backups.LastRun; r != nil && r.End.After(e.At) {
			if !r.OK {
				return "failed: " + cmp.Or(r.Summary, "see the backup's log")
			}
			return "finished"
		}
		return ""
	case "backup_copy_now":
		if c := snap.Backups.Copy; c != nil && !c.Running && c.Last != nil && c.Last.End.After(e.At) {
			if !c.Last.OK {
				return "failed: " + cmp.Or(c.Last.Error, "see the Backups page")
			}
			return "finished"
		}
		return ""
	case "passwords_now", "passwords_set":
		if p := snap.Backups.Passwords; p != nil && !p.Running && p.Last != nil && p.Last.End.After(e.At) {
			if !p.Last.OK {
				return "failed: " + cmp.Or(p.Last.Error, "see the Backups page")
			}
			return "finished, " + count(p.Last.Items, "item", "items") + " copied"
		}
		return ""
	case "av_run":
		if snap.Security == nil || snap.Security.ClamAV == nil || !snap.Security.ClamAV.At.After(e.At) {
			return ""
		}
		if n := snap.Security.ClamAV.Infected; n > 0 {
			return fmt.Sprintf("finished, %s found", count(n, "infected file", "infected files"))
		}
		return "finished, nothing found"
	}
	for _, j := range snap.Jobs {
		if j.ID == e.ID {
			switch j.State {
			case "done":
				return "finished"
			case "failed":
				return "failed: " + cmp.Or(j.Error, "it stopped before the end")
			}
		}
	}
	return ""
}

// endEntry adds how something ended to its entry.
func (s *Server) endEntry(id, who, what, how string) {
	how = strings.Join(strings.Fields(how), " ")
	if err := s.store.EndAudit(id, how); err != nil {
		slog.Error("audit", "err", err)
	}
	// That file only ever grows, so the end gets a line of its own there.
	s.appendChangelog(AuditEntry{At: time.Now(), Who: who, What: what + ": " + how})
}
