package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"cirrusux/internal/githost"
)

// Builds away from the panel (docs/BUILDS.md "Start a build with a
// token"): a script with a read and write token starts one and asks how
// it went.
//
//	POST /git/<repo>/builds         {"ref": "main", "pipeline": "check"}
//	GET  /git/<repo>/builds/<id>

// buildAddress splits a path after /git/ that is about builds.
func buildAddress(rest string) (repo, what string, ok bool) {
	repo, tail, _ := strings.Cut(rest, "/")
	repo = strings.TrimSuffix(repo, ".git")
	what, ok = strings.CutPrefix(tail+"/", "builds/")
	return repo, strings.TrimSuffix(what, "/"), ok && githost.ValidName(repo) == nil
}

func (s *Server) gitBuilds(w http.ResponseWriter, r *http.Request, caller gitCaller, repo, id string) {
	if !s.git.Exists(repo) || caller.Repo != "" && caller.Repo != repo {
		gitError(w, errNoRepo(repo))
		return
	}
	if s.builds == nil {
		http.Error(w, "Builds aren't set up on this server (docs/BUILDS.md)", http.StatusConflict)
		return
	}
	reads := r.Method == http.MethodGet || r.Method == http.MethodHead
	switch {
	case id != "" && reads:
		// A build of another repository doesn't exist to this address.
		if b, ok := s.builds.get(id); ok && b.Repo == repo {
			writeJSON(w, b.view())
			return
		}
		http.Error(w, "no such build", http.StatusNotFound)
	case id == "" && r.Method == http.MethodPost:
		if !s.gitMayWrite(w, r, caller, caller.CanPush && s.mayWrite(caller.Access, repo), "build") {
			return
		}
		var body struct {
			Ref      string `json:"ref"`
			Pipeline string `json:"pipeline"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
			gitError(w, errBadBody())
			return
		}
		run, msg, code := s.startBuild(r.Context(), repo, body.Ref, body.Pipeline, caller.Label, "", true)
		if msg != "" {
			http.Error(w, msg, code)
			return
		}
		writeJSONStatus(w, http.StatusAccepted, run.view())
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(w, "not something to do with this address", http.StatusMethodNotAllowed)
	}
}

// startBuild queues a build of ref for who, or says why it can't, with
// the HTTP status to answer. note goes after what Activity says. A build
// a token starts gets no secrets, as one from a push gets none: whoever
// holds the token decides what the steps run.
func (s *Server) startBuild(ctx context.Context, name, ref, pipeline, who, note string, byToken bool) (*BuildRun, string, int) {
	if msg, code := s.canBuild("build_run", s.store.Snapshot()); msg != "" {
		return nil, msg, code
	}
	c, p, shown, err := s.prepareBuild(ctx, name, ref, pipeline)
	if err != nil {
		var bp *buildProblem
		errors.As(err, &bp)
		return nil, bp.msg, bp.code
	}
	if names := p.SecretNames(); byToken && len(names) > 0 {
		return nil, "Steps of this pipeline use secrets (" + strings.Join(names, ", ") + "), which a build started with a token never gets. Press Run build in the panel", http.StatusBadRequest
	}
	if _, err := s.secretsFor(name, p, false); err != nil {
		return nil, err.Error(), http.StatusBadRequest
	}
	run := newRun(name, shown, c, p, who)
	if pipeline != "" && pipeline != "build" {
		run.File = pipeline
	}
	if refs, err := s.git.Refs(ctx, name); err == nil {
		_, run.Tag = refs[tagsPrefix+ref] // as git reads a name that is both: the tag
	}
	if err := s.builds.add(run); err != nil {
		return nil, "saving the build failed", http.StatusInternalServerError
	}
	s.queueBuild(run, note)
	return run, "", 0
}
