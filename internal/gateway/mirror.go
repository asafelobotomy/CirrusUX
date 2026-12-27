package gateway

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/githost"
	"cirrusux/internal/seal"
)

// Copies to GitHub or another Git server (docs/GIT.md). A repository that
// names its address there is pushed to it by the gateway, with a token
// kept here, when its way of copying says so. Off until a person sets it, and that is
// confirmed and logged like any change. Nothing on GitHub is overwritten
// or deleted: a branch that moved on there is reported, not forced.

// The ways of copying.
const (
	MirrorOff = "off"
	// MirrorTimer copies every so many hours what has changed and passed.
	MirrorTimer = "timer"
	// MirrorGreen copies a change once its builds have passed.
	MirrorGreen = "green"
	// MirrorAlways copies every change, whatever its builds say.
	MirrorAlways = "always"

	mirrorMaxHours = 720
	// mirrorRetry is how long a copy that failed waits before it is tried
	// again with nothing new to send.
	mirrorRetry = 15 * time.Minute
)

// MirrorRule is a way of copying: the server's own, or one repository's.
type MirrorRule struct {
	Mode  string `json:"mode"`
	Hours int    `json:"hours,omitempty"` // for MirrorTimer
}

// MirrorRepo is one repository's copy. An empty Mode follows the server's.
type MirrorRepo struct {
	URL string `json:"url"`
	MirrorRule
	// Pull is how many hours pass between bring-ins from URL; 0 brings
	// in only when a person asks (mirror_pull.go).
	Pull int `json:"pull,omitempty"`
	// PullMinutes is the same in minutes, for less than an hour.
	PullMinutes int `json:"pullMinutes,omitempty"`
	// Report sends how builds end to GitHub (mirror_report.go).
	Report bool `json:"report,omitempty"`
}

// ownSign is one repository's own way of signing in at its address, used
// before the server's GitHub token (mirror_sign.go).
type ownSign struct {
	User  string    `json:"user,omitempty"`
	Token string    `json:"token"`
	Set   time.Time `json:"set"`
}

type mirrorState struct {
	// Pushed is what GitHub was last given, by full ref name.
	Pushed   map[string]string `json:"pushed,omitempty"`
	LastCopy *time.Time        `json:"lastCopy,omitempty"`
	LastTry  time.Time         `json:"lastTry"`
	// Tried is what the last attempt was asked to send, and Error how it
	// went wrong.
	Tried string `json:"tried,omitempty"`
	Error string `json:"error,omitempty"`
	// LastPull is the last bring-in by the clock, and PullError how it
	// went wrong.
	LastPull  *time.Time `json:"lastPull,omitempty"`
	PullError string     `json:"pullError,omitempty"`
	// There is what the last bring-in found at the other place.
	There map[string]string `json:"there,omitempty"`
	// Reported is what GitHub was last told of each build, by commit and
	// name, and ReportError how telling it last went wrong.
	Reported    map[string]string `json:"reported,omitempty"`
	ReportError string            `json:"reportError,omitempty"`
}

type mirrorFile struct {
	Token    string                  `json:"token,omitempty"`
	TokenSet *time.Time              `json:"tokenSet,omitempty"`
	Default  MirrorRule              `json:"default"`
	Repos    map[string]MirrorRepo   `json:"repos,omitempty"`
	Own      map[string]ownSign      `json:"own,omitempty"`
	State    map[string]*mirrorState `json:"state,omitempty"`
}

func (f *mirrorFile) each(do eachSecret) {
	do("git/token", &f.Token)
	for repo, o := range f.Own {
		do("git/own/"+repo, &o.Token)
		f.Own[repo] = o
	}
}

type mirrorStore struct {
	path string
	box  *seal.Box
	mu   sync.Mutex
	f    mirrorFile
	// run lets one copy go at a time.
	run sync.Mutex
	// sched belongs to builds at set times (builds_schedule.go).
	sched scheduleCache
	// gitHub and buildKey serve releases and build records
	// (builds_release.go, builds_record.go).
	gitHub   *gitHub
	buildKey buildKey
	// releasing lets one release go to GitHub at a time, so two builds of
	// a tag add to one release there.
	releasing sync.Mutex
	// reporting is held while GitHub is told of builds (mirror_report.go),
	// and guards the two after it: when to try a repository again after a
	// failure, and a commit GitHub didn't have.
	reporting  sync.Mutex
	reportWait map[string]time.Time
	reportMiss map[string]time.Time
}

func openMirror(path string, box *seal.Box) *mirrorStore {
	st := &mirrorStore{path: path, box: box, gitHub: newGitHub(), reportWait: map[string]time.Time{}, reportMiss: map[string]time.Time{}}
	st.buildKey.path, st.buildKey.box = filepath.Join(filepath.Dir(path), "build-signing-key"), box
	if err := readSealed(box, path, &st.f, (*mirrorFile).each); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Error("copies to GitHub: settings not readable, starting empty; the file is left as it is", "err", err)
		st.f = mirrorFile{}
	}
	if st.f.Default.Mode == "" {
		st.f.Default.Mode = MirrorOff
	}
	return st
}

func (st *mirrorStore) save() error {
	return writeSealed(st.box, st.path, st.f, (*mirrorFile).each)
}

// rule is how a repository is copied: its own way, or the server's.
func (st *mirrorStore) rule(repo string) (MirrorRepo, MirrorRule) {
	r := st.f.Repos[repo]
	if r.Mode == "" {
		return r, st.f.Default
	}
	return r, r.MirrorRule
}

func (st *mirrorStore) rename(from, to string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if v, ok := st.f.Repos[from]; ok {
		delete(st.f.Repos, from)
		st.f.Repos[to] = v
		if s, ok := st.f.State[from]; ok {
			delete(st.f.State, from)
			st.f.State[to] = s
		}
		if o, ok := st.f.Own[from]; ok {
			delete(st.f.Own, from)
			st.f.Own[to] = o
		}
		_ = st.save()
	}
}

func checkMirrorRule(mode string, hours int, allowDefault bool) error {
	switch mode {
	case MirrorOff, MirrorGreen, MirrorAlways:
		return nil
	case MirrorTimer:
		if hours < 1 || hours > mirrorMaxHours {
			return githost.Errf(githost.CodeCopyRule, "hours: a whole number from 1 to %d", mirrorMaxHours)
		}
		return nil
	case "":
		if allowDefault {
			return nil
		}
	}
	return githost.Errf(githost.CodeCopyRule, "mode: off, timer, green or always")
}

// green reports whether the builds of ref at sha let it be copied: none
// waiting or running, and the newest under each pipeline passed. A commit
// nothing built counts as passed, since nothing asked for a build.
//
// A tag goes by the builds of the commit it names on its branches, not by
// the builds the tag itself started: those are usually the release, which
// needs the tag on GitHub before it can finish.
func (s *Server) green(ctx context.Context, repo, ref, sha string) bool {
	name, isBranch := strings.CutPrefix(ref, headsPrefix)
	if !isBranch {
		// An annotated tag names a tag object; the builds name the commit.
		c, err := s.git.Commits(ctx, repo, sha, "", 1)
		if err != nil || len(c) == 0 {
			return false
		}
		sha = c[0].SHA
	}
	seen := map[string]bool{}
	for _, b := range s.builds.list(repo) { // newest first
		key := b.Ref + "\x00" + b.File
		if b.Commit != sha || b.Tag || isBranch && b.Ref != name || seen[key] {
			continue
		}
		seen[key] = true
		if b.State != build.Passed {
			return false
		}
	}
	return true
}

// mirrorDue copies every repository whose time has come.
func (s *Server) mirrorDue(ctx context.Context, now time.Time) {
	if s.mirror == nil {
		return
	}
	s.mirror.mu.Lock()
	names := slices.Sorted(maps.Keys(s.mirror.f.Repos))
	s.mirror.mu.Unlock()
	for _, repo := range names {
		s.pullDue(ctx, repo, now)
		s.mirrorRepo(ctx, repo, now, false)
		s.reportBuilds(ctx, repo, now)
	}
}

// mirrorRepo copies one repository if its rule says to now; with force
// set (a person pressed Copy now) the rule and the builds aren't asked.
// It returns what it did, for that person.
func (s *Server) mirrorRepo(ctx context.Context, repo string, now time.Time, force bool) (string, error) {
	st := s.mirror
	st.run.Lock()
	defer st.run.Unlock()
	st.mu.Lock()
	cfg, rule := st.rule(repo)
	user, token := st.sign(repo, cfg.URL)
	state := mirrorState{}
	if p := st.f.State[repo]; p != nil {
		state = *p
		state.Pushed = maps.Clone(p.Pushed)
	}
	st.mu.Unlock()
	switch {
	case cfg.URL == "":
		return "", githost.Errf(githost.CodeCopyAddress, "%s has no address to copy to", repo)
	case token == "":
		return "", errNoSign(cfg.URL)
	case !force && rule.Mode == MirrorOff:
		return "", nil
	case !force && rule.Mode == MirrorTimer && now.Sub(state.LastTry) < time.Duration(rule.Hours)*time.Hour:
		return "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	place := githost.Place(cfg.URL)
	refs, err := s.git.Refs(ctx, repo)
	if err != nil {
		return "", err
	}
	var send []string
	for _, ref := range slices.Sorted(maps.Keys(refs)) {
		if state.Pushed[ref] == refs[ref] {
			continue
		}
		if force || rule.Mode == MirrorAlways || s.green(ctx, repo, ref, refs[ref]) {
			send = append(send, ref)
		}
	}
	if len(send) == 0 {
		if rule.Mode == MirrorTimer && !force {
			s.mirrorSave(repo, func(m *mirrorState) { m.LastTry = now })
		}
		return place + " already has everything that can be copied", nil
	}
	tried := triedKey(send, refs)
	if !force && state.Error != "" && state.Tried == tried && now.Sub(state.LastTry) < mirrorRetry {
		return "", nil // the same copy just failed; not yet again
	}
	err = s.git.PushOut(ctx, repo, cfg.URL, user, token, send)
	s.mirrorSave(repo, func(m *mirrorState) {
		m.LastTry, m.Tried, m.Error = now, tried, ""
		if err != nil {
			m.Error = err.Error()
			return
		}
		if m.Pushed == nil {
			m.Pushed = map[string]string{}
		}
		for _, ref := range send {
			m.Pushed[ref] = refs[ref]
		}
		m.LastCopy = &now
	})
	who := "Copies to " + place
	if err != nil {
		e := gitCoded(err)
		slog.Info("copy failed", "to", place, "repo", repo, "code", e.Code, "msg", e.Msg)
		if state.Error != err.Error() || force { // said once, not every try
			s.record(AuditEntry{Who: who, What: "Copy of " + repo + " to " + place + " (failed)", Result: err.Error()})
			if !force {
				s.notice(NoticeCopy, repo, "The copy of "+repo+" to "+place+" stopped", err.Error(), repoLink(repo, "settings"))
			}
		}
		return "", err
	}
	done := fmt.Sprintf("Copied %s of %s to %s", refCount(send), repo, place)
	s.record(AuditEntry{Who: who, What: done})
	return done, nil
}

func (s *Server) mirrorSave(repo string, change func(*mirrorState)) {
	st := s.mirror
	st.mu.Lock()
	defer st.mu.Unlock()
	if _, ok := st.f.Repos[repo]; !ok {
		return
	}
	if st.f.State == nil {
		st.f.State = map[string]*mirrorState{}
	}
	if st.f.State[repo] == nil {
		st.f.State[repo] = &mirrorState{}
	}
	change(st.f.State[repo])
	if err := st.save(); err != nil {
		slog.Error("copies to GitHub: saving", "err", err)
	}
}

func triedKey(send []string, refs map[string]string) string {
	var b strings.Builder
	for _, r := range send {
		b.WriteString(r + "=" + refs[r] + "\n")
	}
	return b.String()
}

func refCount(refs []string) string {
	branches, tags := 0, 0
	for _, r := range refs {
		if strings.HasPrefix(r, headsPrefix) {
			branches++
		} else {
			tags++
		}
	}
	plural := func(n int, one string) string {
		if n == 1 {
			return "1 " + one
		}
		if one == "branch" {
			return fmt.Sprintf("%d branches", n)
		}
		return fmt.Sprintf("%d %ss", n, one)
	}
	switch {
	case tags == 0:
		return plural(branches, "branch")
	case branches == 0:
		return plural(tags, "tag")
	}
	return plural(branches, "branch") + " and " + plural(tags, "tag")
}

// pushed is the commit GitHub was last given for a branch or tag of a
// repository, by its full name; "" if it was never copied.
func (st *mirrorStore) pushed(repo, ref string) string {
	st.mu.Lock()
	defer st.mu.Unlock()
	if m := st.f.State[repo]; m != nil {
		return m.Pushed[ref]
	}
	return ""
}
