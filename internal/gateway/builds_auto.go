package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/githost"
	"cirrusux/internal/snapshot"
)

// Builds on push (docs/BUILDS.md). Off for every repository until its
// owner turns it on, and then only for branches the pipeline names (all
// of them if it names none). A push makes a build per branch it moved;
// the build waits on the gateway until the server is awake, and the
// repository can also ask for the server to be woken.

// BuildSettings are one repository's choices.
type BuildSettings struct {
	OnPush bool `json:"onPush"`
	// Wake: a push wakes a sleeping server to run its build, rather than
	// waiting for it to wake by itself.
	Wake bool `json:"wake"`
	// OnSchedule: pipelines that list times (schedule:) build at them, on
	// the default branch.
	OnSchedule bool `json:"onSchedule,omitempty"`
	// TagFrom names the file that holds the version; a push that changes
	// it on the default branch tags the commit (builds_tag.go).
	TagFrom string `json:"tagFrom,omitempty"`
	// Require: the default branch only takes commits whose builds passed
	// (git_required.go).
	Require bool `json:"require,omitempty"`
}

type buildSettingsStore struct {
	path string
	mu   sync.Mutex
	m    map[string]BuildSettings
}

func openBuildSettings(path string) *buildSettingsStore {
	st := &buildSettingsStore{path: path, m: map[string]BuildSettings{}}
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &st.m); err != nil {
			slog.Warn("build settings: starting empty", "err", err)
			st.m = map[string]BuildSettings{}
		}
	}
	return st
}

func (st *buildSettingsStore) get(repo string) BuildSettings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.m[repo]
}

// set stores a repository's settings and returns the ones it had.
func (st *buildSettingsStore) set(repo string, v BuildSettings) (BuildSettings, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	old := st.m[repo]
	if v == (BuildSettings{}) {
		delete(st.m, repo)
	} else {
		st.m[repo] = v
	}
	return old, st.save()
}

// scheduled names the repositories whose scheduled builds are on.
func (st *buildSettingsStore) scheduled() []string {
	st.mu.Lock()
	defer st.mu.Unlock()
	var out []string
	for name, v := range st.m {
		if v.OnSchedule {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// rename moves a repository's settings with it.
func (st *buildSettingsStore) rename(from, to string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if v, ok := st.m[from]; ok {
		delete(st.m, from)
		st.m[to] = v
		_ = st.save()
	}
}

func (st *buildSettingsStore) save() error {
	return fsutil.WriteJSON(st.path, st.m, 0o600)
}

func (s *Server) buildSettingsGet(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := githost.ValidName(name); err != nil {
		gitError(w, err)
		return
	}
	writeJSON(w, s.buildSettings.get(name))
}

// buildSettingsAction is the git_build_settings action: confirmed and
// logged like any change, with the old settings as its undo.
func buildSettingsAction(s *Server, _ context.Context, a gitArgs) (*ActionReq, []string, error) {
	if !s.git.Exists(a["name"]) {
		return nil, nil, errNoRepo(a["name"])
	}
	// A request that doesn't say keeps what is set: a panel left open from
	// before an upgrade must not switch it off.
	require := a["require"] == "yes" || a["require"] == "" && s.buildSettings.get(a["name"]).Require
	old, err := s.buildSettings.set(a["name"], BuildSettings{OnPush: a["on_push"] == "yes", Wake: a["wake"] == "yes", OnSchedule: a["on_schedule"] == "yes", TagFrom: a["tag_from"], Require: require})
	undo := gitArgs{"name": a["name"], "on_push": yesNo(old.OnPush), "wake": yesNo(old.Wake), "on_schedule": yesNo(old.OnSchedule), "tag_from": old.TagFrom}
	if a["require"] != "" {
		undo["require"] = yesNo(old.Require)
	}
	return gitUndo("git_build_settings", undo), nil, err
}

func checkBuildSettings(a gitArgs, snap *snapshot.Snapshot) error {
	for _, k := range []string{"on_push", "wake"} {
		if a[k] != "yes" && a[k] != "no" {
			return fmt.Errorf("%s: yes or no", k)
		}
	}
	if v := a["require"]; v != "" && v != "yes" && v != "no" {
		return errors.New("require: yes or no")
	}
	if v := a["on_schedule"]; v != "" && v != "yes" && v != "no" {
		return errors.New("on_schedule: yes or no")
	}
	if err := checkTagFrom(a["tag_from"]); err != nil {
		return err
	}
	if a["wake"] == "yes" && a["on_push"] != "yes" && a["on_schedule"] != "yes" {
		return errors.New("waking the server only means something when builds run on push or at set times")
	}
	return checkGitName(a, snap)
}

func buildSettingsLabel(a gitArgs) string {
	var when []string
	if a["on_push"] == "yes" {
		when = append(when, "on push")
	}
	if a["on_schedule"] == "yes" {
		when = append(when, "at the times its pipelines list")
	}
	tags := ""
	if f := a["tag_from"]; f != "" {
		tags = "; tag a release when a push changes the version in " + f
	}
	switch a["require"] {
	case "yes":
		tags += "; the default branch only takes commits that passed"
	case "no":
		tags += "; the default branch takes any commit"
	}
	switch {
	case len(when) == 0 && tags != "":
		return "For " + a["name"] + ": no builds by themselves" + tags
	case len(when) == 0:
		return "Stopped running builds of " + a["name"] + " by themselves"
	case a["wake"] == "yes":
		return "Run builds of " + a["name"] + " " + strings.Join(when, " and ") + ", waking the server if it sleeps" + tags
	}
	return "Run builds of " + a["name"] + " " + strings.Join(when, " and ") + ", once the server is awake" + tags
}

func init() {
	actionSpecs["git_build_settings"] = actionSpec{label: buildSettingsLabel, check: checkBuildSettings, local: buildSettingsAction}
}

// waiting lists the builds a push made that the server hasn't been told
// about, oldest first.
func (b *buildStore) waiting() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var ids []*BuildRun
	for _, r := range b.runs {
		if r.State == build.Queued && r.Auto && r.DispatchedAt == nil && !b.hidden(r) {
			ids = append(ids, r)
		}
	}
	slices.SortFunc(ids, func(x, y *BuildRun) int { return x.Created.Compare(y.Created) })
	out := make([]string, len(ids))
	for i, r := range ids {
		out[i] = r.ID
	}
	return out
}

// dispatchBuilds hands waiting builds to the server once it is awake and
// can build. The agent's reports call it, so a server that wakes by
// itself, or is woken for a build, gets its work as soon as it reports.
func (s *Server) dispatchBuilds() {
	if s.builds == nil {
		return
	}
	for _, id := range s.builds.waiting() {
		snap := s.store.Snapshot()
		if msg, _ := s.canBuild("build_run", snap); msg != "" {
			if s.serverAwake(snap) {
				// Awake, and it still can't: that won't change by waiting.
				s.failWaiting(id, msg)
				continue
			}
			return
		}
		var run *BuildRun
		_, _ = s.builds.update(id, func(r *BuildRun) error {
			if r.State != build.Queued || r.DispatchedAt != nil {
				return errors.New("not waiting")
			}
			now := time.Now()
			r.DispatchedAt, r.Updated = &now, now
			cp := *r
			run = &cp
			return nil
		})
		if run != nil {
			s.queueBuild(run, "")
		}
	}
}

func (s *Server) failWaiting(id, msg string) {
	_, _ = s.builds.update(id, func(r *BuildRun) error {
		if r.State == build.Queued && r.DispatchedAt == nil {
			now := time.Now()
			r.State, r.Error, r.Finished = build.Failed, msg, &now
			for i := range r.Steps {
				r.Steps[i].State = build.Skipped
			}
		}
		return nil
	})
}

func (s *Server) serverAwake(snap *snapshot.Snapshot) bool {
	return s.power.View(time.Now(), snap).State == "awake"
}

// wakeForBuilds wakes a sleeping server if the repository asks for that.
func (s *Server) wakeForBuilds(repo, who string) {
	if !s.buildSettings.get(repo).Wake || !s.power.CanWake() || s.serverAwake(s.store.Snapshot()) {
		return
	}
	failed := func(err error) {
		s.record(AuditEntry{Who: who, What: "Wake of " + s.serverName() + " for a build of " + repo + " (failed)", Result: err.Error()})
	}
	if s.power.Wake(failed) {
		s.record(AuditEntry{Who: who, What: "Sent a wake to " + s.serverName() + " for a build of " + repo})
	}
}
