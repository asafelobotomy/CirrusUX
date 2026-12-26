package gateway

import (
	"net/http"
	"slices"

	"cirrusux/internal/build"
)

// Test results and coverage (reports: in a pipeline, docs/BUILDS.md): what
// earlier builds say about a build's, so a person sees which failures are
// new.

// compareBuilds is how many earlier builds a build is compared with.
const compareBuilds = 10

// Comparison sets a build's results beside earlier builds of the same
// pipeline.
type Comparison struct {
	// Builds is how many earlier builds with test results there were, and
	// FailedBefore in how many of them each failed test failed too, in
	// the order of the summary's failures.
	Builds       int   `json:"builds"`
	FailedBefore []int `json:"failedBefore,omitempty"`
	// Coverage is the newest earlier passed build of CoverageRef's, in
	// percent, to say whether this one covers more or less.
	Coverage    *float64 `json:"coverage,omitempty"`
	CoverageRef string   `json:"coverageRef,omitempty"`
}

type testKey struct{ suite, name string }

// compare looks at the builds before r. base is the default branch, whose
// coverage is what counts for work on any other.
func (b *buildStore) compare(r BuildRun, base string) *Comparison {
	if r.Reports == nil {
		return nil
	}
	out := &Comparison{}
	var fails []build.TestCase
	if t := r.Reports.Tests; t != nil {
		fails = t.Failures
		out.FailedBefore = make([]int, len(fails))
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	var earlier []*BuildRun
	for _, x := range b.runs {
		if x.Repo == r.Repo && x.File == r.File && x.Reports != nil && build.Finished(x.State) && x.ID != r.ID && x.Created.Before(r.Created) {
			earlier = append(earlier, x)
		}
	}
	slices.SortFunc(earlier, func(x, y *BuildRun) int { return y.Created.Compare(x.Created) })
	for _, x := range earlier {
		if c := x.Reports.Coverage; c != nil && c.Total > 0 && out.Coverage == nil && x.Ref == base && !x.Tag && x.State == build.Passed {
			p := c.Percent()
			out.Coverage, out.CoverageRef = &p, base
		}
		if x.Reports.Tests == nil || out.Builds == compareBuilds {
			continue
		}
		out.Builds++
		failed := map[testKey]bool{}
		for _, f := range x.Reports.Tests.Failures {
			failed[testKey{f.Suite, f.Name}] = true
		}
		for i, f := range fails {
			if failed[testKey{f.Suite, f.Name}] {
				out.FailedBefore[i]++
			}
		}
	}
	return out
}

// brief is a view of a build for a list: the counts, not the tests.
func (r BuildRun) brief() BuildRun {
	r = r.view()
	if r.Reports != nil && r.Reports.Tests != nil {
		rep, tests := *r.Reports, *r.Reports.Tests
		tests.Failures, tests.Slowest = nil, nil
		rep.Tests = &tests
		r.Reports = &rep
	}
	return r
}

func (s *Server) buildGet(w http.ResponseWriter, r *http.Request) {
	b, ok := s.builds.get(r.PathValue("id"))
	if !ok {
		http.Error(w, "no such build", http.StatusNotFound)
		return
	}
	base, _ := s.git.DefaultBranch(r.Context(), b.Repo)
	writeJSON(w, struct {
		BuildRun
		Compared *Comparison `json:"compared,omitempty"`
	}{b.view(), s.builds.compare(b, base)})
}
