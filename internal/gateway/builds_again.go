package gateway

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"cirrusux/internal/build"
	"cirrusux/internal/githost"
)

// buildAgain runs a finished build once more: the same commit under the
// same pipeline, whatever its branch has moved on to. A person started
// it, so it is a build by hand: it gets the secrets its steps ask for.
func (s *Server) buildAgain(w http.ResponseWriter, r *http.Request) {
	old, ok := s.builds.get(r.PathValue("id"))
	switch {
	case !ok:
		gitError(w, noBuild())
		return
	case !build.Finished(old.State):
		http.Error(w, "that build hasn't ended yet", http.StatusConflict)
		return
	}
	if msg, code := s.canBuild("build_run", s.store.Snapshot()); msg != "" {
		http.Error(w, msg, code)
		return
	}
	c, p, _, err := s.prepareBuild(r.Context(), old.Repo, old.Commit, old.File)
	if err != nil {
		var bp *buildProblem
		errors.As(err, &bp)
		http.Error(w, bp.msg, bp.code)
		return
	}
	if _, err := s.secretsFor(old.Repo, p, false); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	run := newRun(old.Repo, old.Ref, c, p, userOf(r))
	run.File, run.Tag = old.File, old.Tag
	if err := s.builds.add(run); err != nil {
		http.Error(w, "saving the build failed", http.StatusInternalServerError)
		return
	}
	s.queueBuild(run, via(r.Context()))
	writeJSONStatus(w, http.StatusAccepted, run.view())
}

// starterGet is a first pipeline for a repository without one, going by
// the files on its default branch. Nothing is written: a person adds it.
// A repository that has pipelines gets their names instead.
func (s *Server) starterGet(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := githost.ValidName(name); err != nil {
		gitError(w, err)
		return
	}
	tree, err := s.git.Tree(r.Context(), name, "", "")
	if err != nil {
		gitError(w, err)
		return
	}
	var files []string
	for _, e := range tree.Entries {
		files = append(files, e.Name)
	}
	if have := s.pipelineNames(r.Context(), name); len(have) > 0 {
		writeJSON(w, map[string]any{"pipelines": have})
		return
	}
	writeJSON(w, build.StarterFor(files))
}

// pipelineNames is the pipelines on a repository's default branch: build
// first, when it is there, then the others.
func (s *Server) pipelineNames(ctx context.Context, repo string) []string {
	tree, err := s.git.Tree(ctx, repo, "", ".cirrus")
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range tree.Entries {
		name, ok := strings.CutSuffix(e.Name, ".yml")
		if file, err := build.FileFor(name); !ok || e.Type != "file" || err != nil || file != ".cirrus/"+e.Name {
			continue
		}
		if name == "build" {
			names = append([]string{name}, names...)
		} else {
			names = append(names, name)
		}
	}
	return names
}
