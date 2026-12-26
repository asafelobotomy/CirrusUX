package gateway

import (
	"errors"
	"net/http"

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
		http.Error(w, "no such build", http.StatusNotFound)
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
func (s *Server) starterGet(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := githost.ValidName(name); err != nil {
		gitError(w, err)
		return
	}
	var files []string
	if tree, err := s.git.Tree(r.Context(), name, "", ""); err != nil {
		gitError(w, err)
		return
	} else {
		for _, e := range tree.Entries {
			files = append(files, e.Name)
		}
	}
	writeJSON(w, build.StarterFor(files))
}
