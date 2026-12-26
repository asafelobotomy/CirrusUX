package gateway

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/githost"
)

// The Builds page: every repository's builds and pipelines together.

// all is every build of every repository, newest first.
func (b *buildStore) all() []BuildRun {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	out := make([]BuildRun, 0, len(b.runs))
	for _, r := range b.runs {
		if expire(r, now) {
			_ = b.save(r)
		}
		out = append(out, r.brief())
	}
	slices.SortFunc(out, func(x, y BuildRun) int { return y.Created.Compare(x.Created) })
	return out
}

func (s *Server) buildsAll(w http.ResponseWriter, r *http.Request) {
	list := s.builds.all()
	// A deleted repository's builds come back if it is restored; until
	// then they lead nowhere.
	list = slices.DeleteFunc(list, func(b BuildRun) bool { return !s.git.Exists(b.Repo) })
	writeJSON(w, list)
}

// PipelineInfo is one pipeline file on a repository's default branch.
type PipelineInfo struct {
	Repo   string `json:"repo"`
	Branch string `json:"branch"`
	Name   string `json:"name"` // "build" for .cirrus/build.yml
	// Error is why the file can't be used; the rest is empty then.
	Error    string        `json:"error,omitempty"`
	Steps    []string      `json:"steps"`
	Branches []string      `json:"branches,omitempty"`
	Tags     []string      `json:"tags,omitempty"`
	Schedule []string      `json:"schedule,omitempty"`
	Next     *time.Time    `json:"next,omitempty"`
	Release  bool          `json:"release,omitempty"`
	Settings BuildSettings `json:"settings"`
}

// AllPipelines is what the Builds page shows beside the builds.
type AllPipelines struct {
	Pipelines []PipelineInfo `json:"pipelines"`
	// Secrets counts the values each repository has to give to steps.
	Secrets map[string][]string `json:"secrets"`
}

func (s *Server) pipelinesAll(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	repos, err := s.git.List(ctx)
	if err != nil {
		gitError(w, err)
		return
	}
	out := AllPipelines{Pipelines: []PipelineInfo{}, Secrets: map[string][]string{}}
	for _, repo := range repos {
		for _, sec := range s.secrets.list(repo.Name) {
			out.Secrets[repo.Name] = append(out.Secrets[repo.Name], sec.Name)
		}
		if !repo.Empty {
			out.Pipelines = append(out.Pipelines, s.pipelinesOf(ctx, repo)...)
		}
	}
	writeJSON(w, out)
}

func (s *Server) pipelinesOf(ctx context.Context, repo githost.Summary) []PipelineInfo {
	var out []PipelineInfo
	set, now := s.buildSettings.get(repo.Name), time.Now().In(s.zone)
	for _, name := range s.pushPipelines(ctx, repo.Name, "") {
		_, p, _, err := s.prepareBuild(ctx, repo.Name, "", name)
		info := PipelineInfo{Repo: repo.Name, Branch: repo.DefaultBranch, Name: cmp.Or(name, "build"), Settings: set, Steps: []string{}}
		if bp, ok := err.(*buildProblem); ok {
			if bp.noPipeline {
				continue
			}
			info.Error = bp.msg
		} else {
			info.fill(p, now)
		}
		out = append(out, info)
	}
	return out
}

func (i *PipelineInfo) fill(p build.Pipeline, now time.Time) {
	for _, st := range p.Steps {
		i.Steps = append(i.Steps, st.Name)
	}
	i.Branches, i.Tags, i.Schedule, i.Release = p.Branches, p.Tags, p.Schedule, p.Release != nil
	if t, ok := p.Next(now); ok && i.Settings.OnSchedule {
		i.Next = &t
	}
}
