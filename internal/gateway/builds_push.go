package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"cirrusux/internal/build"
)

// What a push builds (docs/BUILDS.md). A branch builds under
// .cirrus/build.yml unless that file names other branches. Tags, and the
// repository's other pipelines, build only where the pipeline asks:
// tags: for tags, and branches: in a pipeline that isn't build.yml.

const (
	// maxPushBuilds caps the builds one push can start, so pushing every
	// branch of a big repository at once doesn't queue them all.
	maxPushBuilds = 5
	// maxPushPipelines is how many of a commit's pipeline files a push
	// looks at.
	maxPushPipelines = 10

	headsPrefix = "refs/heads/"
	tagsPrefix  = "refs/tags/"
)

// pushRefs is a repository's branches and tags before a push, if its
// builds run on push, its releases are tagged for it or it has
// webhooks; nil otherwise.
func (s *Server) pushRefs(ctx context.Context, repo string) map[string]string {
	if set := s.buildSettings.get(repo); s.builds == nil || !set.OnPush && set.TagFrom == "" && !s.webhooks.has(repo) {
		return nil
	}
	refs, err := s.git.Refs(ctx, repo)
	if err != nil {
		slog.Warn("builds on push: reading branches", "repo", repo, "err", err)
		return nil
	}
	return refs
}

// afterPush starts builds for the branches and tags a push moved, unless
// the push asked for none (git push -o ci.skip).
func (s *Server) afterPush(repo, who string, before map[string]string, skip bool) {
	if before == nil {
		return
	}
	ctx, cancel := context.WithTimeout(s.baseContext(), 2*time.Minute)
	defer cancel()
	after, err := s.git.Refs(ctx, repo)
	if err != nil {
		slog.Warn("builds on push: reading branches", "repo", repo, "err", err)
		return
	}
	s.hookPushed(repo, who, before, after)
	// The tag of a new version waits for the builds made here.
	defer s.tagRelease(ctx, repo, who, before, after, skip)
	if !s.buildSettings.get(repo).OnPush {
		return
	}
	if skip {
		s.record(AuditEntry{Who: who, What: "Started no builds of " + repo + " for a push, as the push asked (ci.skip)"})
		return
	}
	var moved []string
	for ref, sha := range after {
		if before[ref] != sha {
			moved = append(moved, ref)
		}
	}
	slices.Sort(moved) // branches, then tags
	started, dropped := 0, 0
	for _, ref := range moved {
		// A branch whose newest commit says [skip ci] builds nothing. A
		// tag still builds: that is usually the release.
		if name, ok := strings.CutPrefix(ref, headsPrefix); ok && s.git.AsksNoBuilds(ctx, repo, after[ref]) {
			s.record(AuditEntry{Who: who, What: "Started no builds of " + repo + " for " + name + ", as its newest commit asks ([skip ci])"})
			continue
		}
		for _, pipeline := range s.pushPipelines(ctx, repo, after[ref]) {
			switch {
			case started < maxPushBuilds:
				if s.pushBuild(ctx, repo, ref, after[ref], pipeline, who, false) {
					started++
				}
			case s.pushBuild(ctx, repo, ref, after[ref], pipeline, who, true):
				dropped++
			}
		}
	}
	if dropped > 0 {
		s.record(AuditEntry{Who: who, What: fmt.Sprintf("Didn't start %d more builds of %s after a push (up to %d at once)", dropped, repo, maxPushBuilds)})
	}
	s.dispatchBuilds()
	if len(s.builds.waiting()) > 0 {
		s.wakeForBuilds(repo, who)
	}
}

// pushPipelines names the pipelines a commit holds: "" for build.yml,
// always first, then the others in .cirrus.
func (s *Server) pushPipelines(ctx context.Context, repo, sha string) []string {
	names := []string{""}
	tree, err := s.git.Tree(ctx, repo, sha, ".cirrus")
	if err != nil {
		return names
	}
	for _, e := range tree.Entries {
		name, ok := strings.CutSuffix(e.Name, ".yml")
		if !ok || e.Type != "file" || name == "build" || len(names) == maxPushPipelines {
			continue
		}
		if file, err := build.FileFor(name); err == nil && file == ".cirrus/"+e.Name {
			names = append(names, name)
		}
	}
	return names
}

// pushBuild makes a waiting build of ref (a branch's or tag's full name)
// at sha under a pipeline, unless the pipeline there doesn't ask for one.
// It reports whether a build was made; with dry set it makes none and
// reports whether it would have.
func (s *Server) pushBuild(ctx context.Context, repo, ref, sha, pipeline, who string, dry bool) bool {
	return s.autoBuild(ctx, repo, ref, sha, pipeline, who, dry, true)
}

// autoBuild is pushBuild; replace says whether it stands in for the
// builds of the same branch that still wait. A build of what a pull
// request would merge (pulls_wait.go) is of a commit the branch doesn't
// have yet, and replaces none.
func (s *Server) autoBuild(ctx context.Context, repo, ref, sha, pipeline, who string, dry, replace bool) bool {
	name, isBranch := strings.CutPrefix(ref, headsPrefix)
	if !isBranch {
		name = strings.TrimPrefix(ref, tagsPrefix)
	}
	// Built by its ID, so a tag and a branch of one name can't be mixed up.
	c, p, _, err := s.prepareBuild(ctx, repo, sha, pipeline)
	var bp *buildProblem
	switch {
	case errors.As(err, &bp) && bp.noPipeline:
		return false
	case err == nil && isBranch && (!p.BuildsOnPush(name) || pipeline != "" && len(p.Branches) == 0):
		return false // not a branch this pipeline builds
	case err == nil && !isBranch && !p.BuildsOnTag(name):
		return false
	case err != nil && (!errors.As(err, &bp) || bp.code != http.StatusBadRequest || !isBranch || pipeline != ""):
		// Only build.yml on a branch is known to want a build when it
		// can't be read.
		slog.Warn("builds on push", "repo", repo, "ref", ref, "pipeline", pipeline, "err", err)
		return false
	}
	if dry {
		return true
	}
	if err == nil {
		// Steps that use secrets can't run from a push, so the push says so
		// instead of leaving a build that would fail on the server.
		if _, serr := s.secretsFor(repo, p, true); serr != nil {
			err, bp = serr, &buildProblem{code: http.StatusBadRequest, msg: serr.Error()}
		}
	}
	run := newRun(repo, name, c, p, who)
	run.Auto, run.File, run.Tag = true, pipeline, !isBranch
	if err != nil {
		// A pipeline file that doesn't parse shows as a failed build, so
		// the push that broke it is noticed.
		now := time.Now()
		run.State, run.Error, run.Finished, run.Pipeline = build.Failed, bp.msg, &now, nil
		run.Steps = nil
		if run.Commit == "" {
			run.Commit = sha
		}
	}
	// A newer push to the branch replaces builds still waiting for the server.
	if replace {
		s.builds.supersede(repo, name, pipeline)
	}
	if err := s.builds.add(run); err != nil {
		slog.Error("builds on push", "err", err)
		return false
	}
	return true
}

// supersede cancels the waiting, not yet started builds a push made for
// a branch or tag of repo under one pipeline.
func (b *buildStore) supersede(repo, ref, pipeline string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	for _, r := range b.runs {
		if r.Repo == repo && r.Ref == ref && r.File == pipeline && r.Auto && r.State == build.Queued && r.DispatchedAt == nil {
			r.State, r.Error, r.Finished = build.Cancelled, "Replaced by a newer push", &now
			for i := range r.Steps {
				r.Steps[i].State = build.Skipped
			}
			_ = b.save(r)
		}
	}
}
