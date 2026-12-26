package gateway

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/githost"
	"cirrusux/internal/people"
)

// Pull requests (docs/GIT.md): reading them, comparing two branches, and
// opening, editing, closing and reopening one. The records and the rules
// are githost's; this is who may, and what Activity says.

func (s *Server) pullRoutes(api routes, on func(http.HandlerFunc) http.HandlerFunc) {
	api.HandleFunc("GET /api/git/repos/{name}/compare", on(s.gitCompare))
	api.HandleFunc("GET /api/git/repos/{name}/pulls", on(s.pullList))
	api.HandleFunc("POST /api/git/repos/{name}/pulls", on(s.pullOpen))
	api.HandleFunc("GET /api/git/repos/{name}/pulls/{number}", on(s.pullGet))
	api.HandleFunc("PUT /api/git/repos/{name}/pulls/{number}", on(s.pullChange))
	api.HandleFunc("POST /api/git/repos/{name}/pulls/{number}/notes", on(func(w http.ResponseWriter, r *http.Request) {
		s.noteAdd(w, r, r.PathValue("name"), pullNumber(r), userOf(r))
	}))
	api.HandleFunc("DELETE /api/git/repos/{name}/pulls/{number}/notes/{id}", on(s.noteDelete))
}

func (s *Server) gitCompare(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c, err := s.git.Compare(r.Context(), r.PathValue("name"), q.Get("base"), q.Get("head"))
	gitReply(w, c, err)
}

func (s *Server) pullList(w http.ResponseWriter, r *http.Request) {
	s.pullListOf(w, r, r.PathValue("name"))
}

func (s *Server) pullListOf(w http.ResponseWriter, r *http.Request, name string) {
	s.syncPulls(r.Context(), name, "")
	list, err := s.git.Pulls(r.Context(), name)
	if list == nil {
		list = []githost.Pull{}
	}
	gitReply(w, list, err)
}

// pullView is a pull request with what it brings.
type pullView struct {
	githost.Pull
	Changes githost.Comparison `json:"changes"`
	// Merge says whether an open one can be merged, and how.
	Merge *githost.MergeCheck `json:"merge,omitempty"`
	// CanWait: it can be set to merge once its builds pass. MustWait: its
	// target only takes commits that passed, so a new commit has to.
	CanWait  bool `json:"canWait,omitempty"`
	MustWait bool `json:"mustWait,omitempty"`
}

func pullNumber(r *http.Request) int {
	n, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || n < 1 || n > 1<<30 {
		return 0 // no pull request has it
	}
	return n
}

func (s *Server) pullGet(w http.ResponseWriter, r *http.Request) {
	s.pullGetOf(w, r, r.PathValue("name"), pullNumber(r))
}

func (s *Server) pullGetOf(w http.ResponseWriter, r *http.Request, name string, n int) {
	s.syncPulls(r.Context(), name, "")
	p, err := s.git.Pull(r.Context(), name, n)
	if err != nil {
		gitError(w, err)
		return
	}
	s.pullReply(w, r, name, p, http.StatusOK)
}

func (s *Server) pullReply(w http.ResponseWriter, r *http.Request, name string, p githost.Pull, status int) {
	c, err := s.git.PullChanges(r.Context(), name, p)
	if err != nil {
		gitError(w, err)
		return
	}
	v := pullView{Pull: p, Changes: c}
	if p.State == githost.PullOpen {
		m, err := s.git.CheckMerge(r.Context(), name, p)
		if err != nil {
			gitError(w, err)
			return
		}
		v.Merge = &m
		v.CanWait = s.builds != nil
		v.MustWait = s.mergeNeedsBuilds(r.Context(), name, p, githost.MergeCommit) != ""
	}
	writeJSONStatus(w, status, v)
}

func pullLabel(repo string, p githost.Pull) string {
	return "pull request " + strconv.Itoa(p.Number) + " of " + repo + " (" + p.Title + ")"
}

func (s *Server) pullOpen(w http.ResponseWriter, r *http.Request) {
	s.pullOpenAs(w, r, r.PathValue("name"), userOf(r))
}

func (s *Server) pullOpenAs(w http.ResponseWriter, r *http.Request, name, who string) {
	var req struct{ Title, Body, Base, Head string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&req); err != nil {
		gitError(w, errBadBody())
		return
	}
	p, err := s.git.OpenPull(r.Context(), name, githost.PullInput{Title: req.Title, Body: req.Body, Base: req.Base, Head: req.Head, Who: who})
	if err != nil {
		gitError(w, err)
		return
	}
	s.record(AuditEntry{Who: who, Area: people.Code, What: "Opened " + pullLabel(name, p) + ", to bring " + p.Head + " into " + p.Base + via(r.Context())})
	s.pullReply(w, r, name, p, http.StatusCreated)
}

// pullChange edits a pull request, or closes or reopens it (state).
func (s *Server) pullChange(w http.ResponseWriter, r *http.Request) {
	s.pullChangeAs(w, r, r.PathValue("name"), pullNumber(r), userOf(r))
}

func (s *Server) pullChangeAs(w http.ResponseWriter, r *http.Request, name string, n int, who string) {
	var req struct {
		Title, Body, Base *string
		State             string
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&req); err != nil {
		gitError(w, errBadBody())
		return
	}
	ctx := r.Context()
	s.syncPulls(ctx, name, "")
	var p githost.Pull
	var err error
	var did string
	switch req.State {
	case "":
		before, e := s.git.Pull(ctx, name, n)
		if e != nil {
			gitError(w, e)
			return
		}
		if p, err = s.git.EditPull(ctx, name, n, githost.PullEdit{Title: req.Title, Body: req.Body, Base: req.Base, Who: who}); err == nil {
			did = "Edited " + pullLabel(name, p)
			if p.Base != before.Base {
				did += ": it now goes into " + p.Base + " instead of " + before.Base
			}
			if len(p.Events) == len(before.Events) {
				did = "" // nothing changed
			}
		}
	case githost.PullClosed:
		if p, err = s.git.ClosePull(ctx, name, n, who); err == nil {
			did = "Closed " + pullLabel(name, p) + " without merging"
		}
	case githost.PullOpen:
		if p, err = s.git.ReopenPull(ctx, name, n, who); err == nil {
			did = "Reopened " + pullLabel(name, p)
		}
	default:
		err = githost.Errf(githost.CodePullState, "A pull request can be closed or reopened here, nothing else")
	}
	if err != nil {
		gitError(w, err)
		return
	}
	if did != "" {
		s.record(AuditEntry{Who: who, Area: people.Code, What: did + via(ctx)})
	}
	s.pullReply(w, r, name, p, http.StatusOK)
}

// syncPulls brings a repository's pull requests up to date with its
// branches and writes down the ones that ended: merged by a push, or
// closed because a branch went. who is whoever's push set it off.
func (s *Server) syncPulls(ctx context.Context, repo, who string) {
	s.syncPullsOnly(ctx, repo, who)
	s.pullWaits(ctx, repo)
}

// syncPullsOnly is syncPulls without moving waiting merges on.
func (s *Server) syncPullsOnly(ctx context.Context, repo, who string) {
	changes, err := s.git.SyncPulls(ctx, repo, who)
	if err != nil {
		if e := gitCoded(err); e.Kind != githost.Busy && e.Kind != githost.NotFound && e.Kind != githost.Invalid {
			slog.Warn("pull requests: bringing up to date", "repo", repo, "code", e.Code, "msg", e.Msg)
		}
	}
	for _, c := range changes {
		switch c.Kind {
		case "merged":
			s.record(AuditEntry{Who: who, Area: people.Code, What: "Merged " + pullLabel(repo, c.Pull) + ": " + c.Pull.Base + " now holds " + c.Pull.Head})
		case "closed":
			s.record(AuditEntry{Who: who, Area: people.Code, What: "Closed " + pullLabel(repo, c.Pull) + ": " + strings.TrimPrefix(c.Text, "Closed: ")})
		}
	}
}

// syncPullsAfter is syncPulls for what runs after a push has been answered.
func (s *Server) syncPullsAfter(repo, who string) {
	ctx, cancel := context.WithTimeout(s.baseContext(), time.Minute)
	defer cancel()
	s.syncPulls(ctx, repo, who)
}
