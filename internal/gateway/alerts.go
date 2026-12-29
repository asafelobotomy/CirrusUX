package gateway

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"cirrusux/internal/disks"
	"cirrusux/internal/snapshot"
)

// Alerts turn what a report says is wrong with the server into notices
// (docs/NOTICES.md). A problem is told once, when it has lasted long enough
// not to be an app restarting, and again only if it went away for a day.

const (
	// alertAfter is how long an app must be down before it is told.
	alertAfter = 4 * time.Minute
	// alertAgain is how long a problem must have been gone to be told anew.
	alertAgain = 24 * time.Hour
	// silentAfter is how long the server may be out of reach while it
	// should be up. A restart, updates included, takes less.
	silentAfter = 15 * time.Minute
	// backupLate is how long after its time a backup counts as missed.
	backupLate = 2 * time.Hour
	fullDisk   = 0.9
)

// trouble is something wrong now. Key says which one it is over time.
type trouble struct {
	Key, Kind, Title, Text, Link string
	// Wait holds it back until it has lasted alertAfter.
	Wait bool
}

// alertState is what the notice file remembers between reports.
type alertState struct {
	// Seen is each problem by its key, kept for alertAgain after it ended.
	Seen map[string]seenTrouble `json:"seen,omitempty"`
	// Up are the containers seen running and not stopped since from the
	// panel: only those are missed.
	Up []string `json:"up,omitempty"`
}

type seenTrouble struct {
	Since time.Time `json:"since"`
	Last  time.Time `json:"last"`
	Told  bool      `json:"told,omitempty"`
}

// pick notes the problems of one report and returns those to tell now.
func (a *alertState) pick(now time.Time, list []trouble) []trouble {
	if a.Seen == nil {
		a.Seen = map[string]seenTrouble{}
	}
	maps.DeleteFunc(a.Seen, func(_ string, p seenTrouble) bool { return now.Sub(p.Last) > alertAgain })
	var tell []trouble
	for _, p := range list {
		was, ok := a.Seen[p.Key]
		if !ok {
			was.Since = now
		}
		was.Last = now
		if !was.Told && (!p.Wait || now.Sub(was.Since) >= alertAfter) {
			was.Told = true
			tell = append(tell, p)
		}
		a.Seen[p.Key] = was
	}
	// One not told yet that went away was a restart: start over next time.
	maps.DeleteFunc(a.Seen, func(k string, p seenTrouble) bool {
		return !p.Told && !slices.ContainsFunc(list, func(x trouble) bool { return x.Key == k })
	})
	return tell
}

// alertsFrom tells what a new report says is wrong.
func (s *Server) alertsFrom(snap *snapshot.Snapshot) {
	st := s.notices
	if st == nil {
		return
	}
	st.mu.Lock()
	list := append(s.serverTroubles(snap), appTroubles(snap, &st.f.Alerts)...)
	tell := st.f.Alerts.pick(snap.TakenAt, list)
	st.save()
	st.mu.Unlock()
	for _, p := range tell {
		s.notice(p.Kind, "", p.Title, p.Text, p.Link)
	}
}

// serverTroubles is everything a report shows, apps aside.
func (s *Server) serverTroubles(snap *snapshot.Snapshot) []trouble {
	var out []trouble
	add := func(key, kind, title, text, link string) {
		out = append(out, trouble{Key: key, Kind: kind, Title: title, Text: text, Link: link})
	}
	name := s.serverName()
	if r := snap.Backups.LastRun; r != nil && !r.OK {
		// Each failed run is news, so its time is in the key.
		add("backup:"+r.End.UTC().Format(time.RFC3339), NoticeBackup, "The backup of "+name+" failed", "It ended "+stampIn(s.zone, r.End)+". "+r.Summary, "#/backups")
	}
	if c := snap.Backups.Copy; c != nil && c.Last != nil && !c.Last.OK {
		add("offsite:"+c.Last.End.UTC().Format(time.RFC3339), NoticeBackup, "Copying the backups to "+c.Where+" failed", "The backups on "+name+" itself are fine. "+c.Last.Error, "#/backups")
	}
	out = append(out, passwordTroubles(snap)...)
	if sec := snap.Security; sec != nil {
		if c := sec.ClamAV; c != nil && c.Infected > 0 {
			add("infected:"+c.At.UTC().Format(time.RFC3339), NoticeSecurity, "The virus scan of "+name+" found "+count(c.Infected, "infected file", "infected files"),
				infectedText(c)+"Scanned "+stampIn(s.zone, c.At)+".", "#/security")
		}
		for _, chain := range sec.FirewallFailing() {
			add("firewall:"+chain, NoticeSecurity, "A firewall rule is missing on "+name, chain+" changed since setup.", "#/security")
		}
	}
	return append(append(out, fullDisks(snap)...), ailingDisks(snap)...)
}

// infectedText names the first infected file, and says what the scan
// did about it: nothing.
func infectedText(c *snapshot.ClamAV) string {
	if len(c.Found) == 0 {
		return "Nothing was deleted. "
	}
	first := cut(strings.Join(strings.Fields(c.Found[0]), " "), 200)
	if more := c.Infected - 1; more > 0 {
		return first + " and " + count(more, "other", "others") + ". Nothing was deleted. "
	}
	return first + ". Nothing was deleted. "
}

// passwordsStale is how long without a good copy is worth telling.
const passwordsStale = 3 * 24 * time.Hour

// passwordTroubles is what went wrong with the password manager's copies.
// Their texts hold counts, never the name of a vault or an item.
func passwordTroubles(snap *snapshot.Snapshot) []trouble {
	p := snap.Backups.Passwords
	if p == nil || !p.On {
		return nil
	}
	tell := func(key, title, text string) []trouble {
		return []trouble{{Key: "passwords:" + key, Kind: NoticeBackup, Title: title, Text: text, Link: "#/backups"}}
	}
	if l := p.Last; l != nil {
		at := l.End.UTC().Format(time.RFC3339)
		switch {
		case !l.OK:
			return tell(at, "Copying Proton Pass failed", l.Error+". The copies made before are still there.")
		case l.Before > 0:
			return tell(at, "Proton Pass has far fewer items than before", fmt.Sprintf("It had %d and now has %d. The copy from before is kept.", l.Before, l.Items))
		case l.Shrunk > 0:
			return tell(at, "A vault in Proton Pass has far fewer items than before", fmt.Sprintf("Vaults affected: %d. Look in Proton Pass. The copy from before is kept.", l.Shrunk))
		case l.Missing != "":
			// The same every night, so told once.
			return tell("missing", "The copy of Proton Pass is missing something", l.Missing)
		}
	}
	since := p.Since
	if p.Good != nil {
		since = p.Good.End
	}
	if snap.TakenAt.Sub(since) > passwordsStale {
		return tell("stale:"+since.UTC().Format(time.RFC3339), "Proton Pass hasn't been copied for 3 days", "It is copied before each system backup. Check that those still run.")
	}
	return nil
}

// ailingDisks is each disk whose own health check found something.
func ailingDisks(snap *snapshot.Snapshot) []trouble {
	var out []trouble
	for _, d := range snap.Disks {
		if d.Health != disks.Warn && d.Health != disks.Failing {
			continue
		}
		name := cmp.Or(d.Model, d.Device)
		if d.Serial != "" {
			name += " (" + d.Serial + ")"
		}
		// A count that grows is the same trouble; a new kind of it is not.
		key, texts := "smart:"+d.Device+d.Serial+":"+d.Health, []string{}
		for _, p := range d.Problems {
			key, texts = key+","+p.Kind, append(texts, p.Text)
		}
		title, text := "A disk needs watching: "+name, strings.Join(texts, ". ")
		if d.Health == disks.Failing {
			title, text = "A disk is failing: "+name, strings.TrimSpace("It expects to fail soon. Back up what is on it and replace it. "+text)
		}
		out = append(out, trouble{Key: key, Kind: NoticeDisk, Title: title, Text: text, Link: "#/storage"})
	}
	return out
}

// fullDisks is each disk with less than a tenth free, once, however many
// measured folders it holds.
func fullDisks(snap *snapshot.Snapshot) []trouble {
	var out []trouble
	full := func(key, what string, free, size uint64) {
		if size > 0 && 1-float64(free)/float64(size) > fullDisk {
			out = append(out, trouble{Key: "full:" + key, Kind: NoticeDisk, Title: "The disk holding " + what + " is almost full",
				Text: fmt.Sprintf("%.0f GB free of %.0f GB.", float64(free)/1e9, float64(size)/1e9), Link: "#/storage"})
		}
	}
	var sizes []uint64
	if snap.Storage != nil {
		for _, r := range snap.Storage.Roots {
			if size := r.DiskSize; !slices.Contains(sizes, size) {
				sizes = append(sizes, size)
				full(r.Path, r.Label, r.DiskFree, size)
			}
		}
	}
	// The measurement is made only when asked for; this one is in each report.
	if d := snap.Disk; d != nil && !slices.Contains(sizes, d.TotalBytes) {
		full(d.Mount, d.Mount, d.FreeBytes, d.TotalBytes)
	}
	return out
}

// endedRe is Docker's words for a container that ended by itself with
// nothing wrong (0), or was asked to stop (143).
var endedRe = regexp.MustCompile(`^Exited \((0|143)\)`)

// appTroubles is each container that ran and now doesn't, or that says it
// is unhealthy. One stopped from the panel, or that finished, isn't missed.
func appTroubles(snap *snapshot.Snapshot, a *alertState) []trouble {
	var out []trouble
	add := func(c, what string) {
		out = append(out, trouble{Key: "app:" + c, Kind: NoticeApp, Title: c + " " + what, Text: "On " + snap.Host + ". Its log may say why.", Link: "#/installed", Wait: true})
	}
	if slices.ContainsFunc(snap.Errors, func(e string) bool { return strings.HasPrefix(e, "containers:") }) {
		return nil // not read this time, so nothing is known
	}
	var up []string
	for _, c := range snap.Containers {
		missed := slices.Contains(a.Up, c.Name)
		switch {
		case c.Health == "unhealthy":
			add(c.Name, "isn't answering")
		case c.State == "running" || c.State == "paused":
		case c.State == "restarting":
			add(c.Name, "keeps restarting")
		case missed && !endedRe.MatchString(c.Status):
			add(c.Name, "has stopped")
		default:
			continue
		}
		up = append(up, c.Name)
	}
	// Under Podman a stopped app's container is gone, but its record stays.
	for _, x := range snap.Apps {
		names := []string{x.ID}
		for _, s := range x.Services {
			names = append(names, x.ID+"."+s)
		}
		for _, n := range names {
			if slices.Contains(a.Up, n) && !slices.ContainsFunc(snap.Containers, func(c snapshot.Container) bool { return c.Name == n }) {
				add(n, "has stopped")
				up = append(up, n)
			}
		}
	}
	a.Up = up
	return out
}

// stoppedOnPurpose forgets a container someone stopped from the panel, and
// the ones beside it: under Podman they stop with their app.
func (st *noticeStore) stoppedOnPurpose(name string) {
	if st == nil {
		return
	}
	st.mu.Lock()
	st.f.Alerts.Up = slices.DeleteFunc(st.f.Alerts.Up, func(n string) bool { return n == name || strings.HasPrefix(n, name+".") })
	st.save()
	st.mu.Unlock()
}

// RunAlerts looks each minute for what no report can say: that reports
// stopped, or that a backup's time passed without one.
func (s *Server) RunAlerts(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.alertSilence(time.Now())
		}
	}
}

func (s *Server) alertSilence(now time.Time) {
	snap, st := s.store.Snapshot(), s.notices
	// A gateway that just started has yet to hear from the server.
	if st == nil || snap == nil || now.Sub(s.started) < silentAfter {
		return
	}
	var list []trouble
	if s.power.View(now, snap).State != "unreachable" {
		s.downSince = time.Time{}
	} else if s.downSince.IsZero() {
		s.downSince = now
	} else if now.Sub(s.downSince) >= silentAfter {
		list = append(list, trouble{Key: "silent:" + s.downSince.UTC().Format(time.RFC3339), Kind: NoticeServer, Title: s.serverName() + " has stopped reporting",
			Text: "The last report came " + stampIn(s.zone, snap.TakenAt) + ". It may have crashed, lost its network, or its agent stopped.", Link: "#/home"})
	}
	if next := snap.Backups.NextRun; next != nil && now.Sub(*next) > backupLate {
		list = append(list, trouble{Key: "late:" + next.UTC().Format(time.RFC3339), Kind: NoticeBackup, Title: "The backup of " + s.serverName() + " didn't run",
			Text: "It was due " + stampIn(s.zone, *next) + ", and " + s.serverName() + " hasn't reported since.", Link: "#/backups"})
	}
	if len(list) == 0 {
		return
	}
	st.mu.Lock()
	var tell []trouble
	for _, p := range list {
		if _, told := st.f.Alerts.Seen[p.Key]; !told {
			if st.f.Alerts.Seen == nil {
				st.f.Alerts.Seen = map[string]seenTrouble{}
			}
			tell = append(tell, p)
		}
		st.f.Alerts.Seen[p.Key] = seenTrouble{Since: now, Last: now, Told: true}
	}
	if len(tell) > 0 {
		st.save()
	}
	st.mu.Unlock()
	for _, p := range tell {
		s.notice(p.Kind, "", p.Title, p.Text, p.Link)
	}
}
