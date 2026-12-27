package gateway

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"cirrusux/internal/build"
)

// Builds at set times (docs/BUILDS.md). A pipeline lists its times under
// schedule:, and they count only on a repository whose owner has turned
// scheduled builds on, which is confirmed and logged like any change.
// The pipelines read are the default branch's, and that is what builds.

// RunTimers does the gateway's once-a-minute work for Git hosting:
// scheduled builds, and copies to GitHub (mirror.go).
func (s *Server) RunTimers(ctx context.Context) {
	if s.git == nil || s.builds == nil {
		return
	}
	go s.resumeReleases()
	go s.pullWaitsDue(ctx, true)
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	prev := time.Now()
	var copying sync.Mutex
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.scheduledBuilds(ctx, prev, now)
			// By itself, so a slow answer from GitHub holds nothing up.
			if copying.TryLock() {
				go func() {
					defer copying.Unlock()
					s.mirrorDue(ctx, now)
				}()
			}
			s.noticeBuilds()
			s.hookBuilds()
			s.pullWaitsDue(ctx, false)
			s.tagWaitsDue(ctx)
			prev = now
		}
	}
}

// scheduleWho is who a scheduled build says started it.
const scheduleWho = "The schedule"

// scheduleCache remembers which of a commit's pipelines list times, so a
// quiet repository costs one look at its branches a minute.
type scheduleCache struct {
	mu sync.Mutex
	m  map[string]scheduleEntry
}

type scheduleEntry struct {
	sha       string
	pipelines map[string]build.Pipeline // by name; "" is build.yml
}

func (s *Server) schedules(ctx context.Context, repo, sha string) map[string]build.Pipeline {
	s.mirror.sched.mu.Lock()
	e, ok := s.mirror.sched.m[repo]
	s.mirror.sched.mu.Unlock()
	if ok && e.sha == sha {
		return e.pipelines
	}
	e = scheduleEntry{sha: sha, pipelines: map[string]build.Pipeline{}}
	for _, name := range s.pushPipelines(ctx, repo, sha) {
		if _, p, _, err := s.prepareBuild(ctx, repo, sha, name); err == nil && len(p.Schedule) > 0 {
			e.pipelines[name] = p
		}
	}
	s.mirror.sched.mu.Lock()
	if s.mirror.sched.m == nil {
		s.mirror.sched.m = map[string]scheduleEntry{}
	}
	s.mirror.sched.m[repo] = e
	s.mirror.sched.mu.Unlock()
	return e.pipelines
}

// scheduledBuilds starts the builds whose time came after prev and by now.
func (s *Server) scheduledBuilds(ctx context.Context, prev, now time.Time) {
	const who = scheduleWho
	for _, repo := range s.buildSettings.scheduled() {
		ctx, cancel := context.WithTimeout(ctx, time.Minute)
		info, err := s.git.Info(ctx, repo)
		if err != nil || info.Empty || len(info.Branches) == 0 {
			cancel()
			continue
		}
		branch, sha := info.DefaultBranch, ""
		for _, b := range info.Branches {
			if b.Name == branch {
				sha = b.Commit
			}
		}
		started := false
		for name, p := range s.schedules(ctx, repo, sha) {
			if sha == "" || !p.Due(prev, now) {
				continue
			}
			c, p, _, err := s.prepareBuild(ctx, repo, sha, name)
			if err != nil {
				continue
			}
			run := newRun(repo, branch, c, p, who)
			run.Auto, run.File = true, name
			if _, serr := s.secretsFor(repo, p, true); serr != nil {
				var bp *buildProblem
				if !errors.As(serr, &bp) {
					bp = &buildProblem{code: http.StatusBadRequest, msg: serr.Error()}
				}
				at := time.Now()
				run.State, run.Error, run.Finished, run.Pipeline, run.Steps = build.Failed, bp.msg, &at, nil, nil
			}
			s.builds.supersede(repo, branch, name)
			if err := s.builds.add(run); err != nil {
				slog.Error("scheduled builds", "err", err)
				continue
			}
			s.record(AuditEntry{Who: who, What: "Started a build of " + repo + " at its set time"})
			started = true
		}
		cancel()
		if started {
			s.dispatchBuilds()
			if len(s.builds.waiting()) > 0 {
				s.wakeForBuilds(repo, who)
			}
		}
	}
}
