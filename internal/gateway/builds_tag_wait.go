package gateway

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"os"
	"slices"
	"sync"

	"cirrusux/internal/build"
	"cirrusux/internal/fsutil"
)

// Release tags that wait (docs/BUILDS.md). A push that changes the version
// is tagged once the builds of its commit pass, so a release never goes
// out from a commit whose own checks fail. If they fail, the tag goes to
// the default branch's next commit that passes with the same version.

// tagWait is a tag to make once SHA's builds pass.
type tagWait struct {
	Tag  string `json:"tag"`
	SHA  string `json:"sha"`
	File string `json:"file"`
	Who  string `json:"who"`
	// Quiet: the push asked for no builds, so the tag starts none.
	Quiet bool `json:"quiet,omitempty"`
	// Told is the commit whose failed builds Activity has heard of.
	Told string `json:"told,omitempty"`
}

type tagWaitStore struct {
	path string
	mu   sync.Mutex
	m    map[string][]tagWait
	// run is held while a repository's waiting tags are moved on.
	run sync.Mutex
}

func openTagWaits(path string) *tagWaitStore {
	st := &tagWaitStore{path: path, m: map[string][]tagWait{}}
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &st.m); err != nil || st.m == nil {
			slog.Warn("waiting release tags: starting empty", "err", err)
			st.m = map[string][]tagWait{}
		}
	}
	return st
}

func (st *tagWaitStore) get(repo string) []tagWait {
	st.mu.Lock()
	defer st.mu.Unlock()
	return slices.Clone(st.m[repo])
}

func (st *tagWaitStore) set(repo string, list []tagWait) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if slices.Equal(st.m[repo], list) {
		return
	}
	if len(list) == 0 {
		delete(st.m, repo)
	} else {
		st.m[repo] = list
	}
	if err := fsutil.WriteJSON(st.path, st.m, 0o600); err != nil {
		slog.Error("waiting release tags: saving", "err", err)
	}
}

// put adds a wait, in the place of an earlier one for the same tag.
func (st *tagWaitStore) put(repo string, w tagWait) {
	list := slices.DeleteFunc(st.get(repo), func(x tagWait) bool { return x.Tag == w.Tag })
	st.set(repo, append(list, w))
}

func (st *tagWaitStore) repos() []string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return slices.Sorted(maps.Keys(st.m))
}

func (st *tagWaitStore) rename(from, to string) {
	st.run.Lock()
	defer st.run.Unlock()
	if list := st.get(from); len(list) > 0 {
		st.set(from, nil)
		st.set(to, list)
	}
}

// How a commit's builds stand.
const (
	commitUnbuilt = iota // nothing has built it
	commitBuilding
	commitFailed // or cancelled
	commitPassed
)

// commitBuilds is how the builds of a commit stand, going by the newest
// under each pipeline, and the one that decides. Builds of tags don't
// count: they are releases of what is already here.
func (s *Server) commitBuilds(repo, sha string) (BuildRun, int) {
	var by BuildRun
	state := commitUnbuilt
	seen := map[string]bool{}
	for _, b := range s.builds.list(repo) { // newest first
		if b.Commit != sha || b.Tag || seen[b.File] {
			continue
		}
		seen[b.File] = true
		switch {
		case !build.Finished(b.State):
			return b, commitBuilding
		case b.State != build.Passed:
			by, state = b, commitFailed
		case state == commitUnbuilt:
			by, state = b, commitPassed
		}
	}
	return by, state
}

// moveTagWaits makes the tags whose commits have passed, and moves those
// whose commits failed to the default branch's newest commit, if that
// still has the same version. The caller holds tagWaits.run.
func (s *Server) moveTagWaits(ctx context.Context, repo string) {
	list := s.tagWaits.get(repo)
	if len(list) == 0 {
		return
	}
	if !s.git.Exists(repo) || s.buildSettings.get(repo).TagFrom == "" {
		s.tagWaits.set(repo, nil)
		return
	}
	refs, err := s.git.Refs(ctx, repo)
	if err != nil {
		return
	}
	branch, err := s.git.DefaultBranch(ctx, repo)
	if err != nil {
		return
	}
	tip := refs[headsPrefix+branch]
	var keep []tagWait
	for _, w := range list {
		if _, taken := refs[tagsPrefix+w.Tag]; taken {
			continue
		}
		by, state := s.commitBuilds(repo, w.SHA)
		if state != commitBuilding && state != commitPassed && tip != w.SHA {
			if v := s.versionAt(ctx, repo, tip, w.File); "v"+v != w.Tag {
				s.record(AuditEntry{Who: w.Who, What: "Didn't tag " + w.Tag + " in " + repo + ": its builds didn't pass, and " + branch + " has another version now"})
				continue
			}
			w.SHA = tip
			by, state = s.commitBuilds(repo, tip)
		}
		if state == commitPassed {
			s.tagNow(ctx, repo, w)
			continue
		}
		if state == commitFailed && w.Told != w.SHA {
			w.Told = w.SHA
			s.record(AuditEntry{Who: w.Who, What: "Held back the tag " + w.Tag + " in " + repo + ": the build of " + w.SHA[:12] + " under " + pipelinePath(by.File) + " didn't pass"})
		}
		keep = append(keep, w)
	}
	s.tagWaits.set(repo, keep)
}

func pipelinePath(name string) string {
	if name == "" {
		return build.File
	}
	return ".cirrus/" + name + ".yml"
}

// tagWaitsSoon is moveTagWaits for after a build ended.
func (s *Server) tagWaitsSoon(ctx context.Context, repo string) {
	if s.builds == nil || s.git == nil || len(s.tagWaits.get(repo)) == 0 {
		return
	}
	s.tagWaits.run.Lock()
	defer s.tagWaits.run.Unlock()
	s.moveTagWaits(ctx, repo)
}

// tagWaitsDue looks at every waiting tag: a build that was cancelled or
// gave up tells nobody.
func (s *Server) tagWaitsDue(ctx context.Context) {
	for _, repo := range s.tagWaits.repos() {
		s.tagWaitsSoon(ctx, repo)
	}
}
