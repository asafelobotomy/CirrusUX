package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"cirrusux/internal/githost"
	"cirrusux/internal/people"
)

// Pull requests away from the panel (docs/GIT.md): notes, the addresses
// scripts use with an access token, and what a push says and can ask for.
//
//	GET  /git/<repo>/pulls              the list
//	POST /git/<repo>/pulls              open one
//	GET  /git/<repo>/pulls/<n>
//	PUT  /git/<repo>/pulls/<n>          edit, close or reopen it
//	POST /git/<repo>/pulls/<n>/notes    add a note
//
// Merging isn't among them: that is confirmed by a person, in the panel.

func (s *Server) noteAdd(w http.ResponseWriter, r *http.Request, name string, n int, who string) {
	var req struct{ Body string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		gitError(w, errBadBody())
		return
	}
	p, err := s.git.AddNote(r.Context(), name, n, who, req.Body)
	if err != nil {
		gitError(w, err)
		return
	}
	s.record(AuditEntry{Who: who, Area: people.Code, What: "Added a note to " + pullLabel(name, p) + via(r.Context())})
	s.pullReply(w, r, name, p, http.StatusCreated)
}

func (s *Server) noteDelete(w http.ResponseWriter, r *http.Request) {
	name, n := r.PathValue("name"), pullNumber(r)
	id, _ := strconv.Atoi(r.PathValue("id"))
	p, err := s.git.DeleteNote(r.Context(), name, n, id)
	if err != nil {
		gitError(w, err)
		return
	}
	s.record(AuditEntry{Who: userOf(r), Area: people.Code, What: "Deleted a note from " + pullLabel(name, p) + via(r.Context())})
	s.pullReply(w, r, name, p, http.StatusOK)
}

// pullAddress splits a path after /git/ that is about pull requests.
func pullAddress(rest string) (repo, what string, ok bool) {
	repo, tail, _ := strings.Cut(rest, "/")
	repo = strings.TrimSuffix(repo, ".git")
	what, ok = strings.CutPrefix(tail+"/", "pulls/")
	return repo, strings.TrimSuffix(what, "/"), ok && githost.ValidName(repo) == nil
}

func (s *Server) gitPulls(w http.ResponseWriter, r *http.Request, caller gitCaller, repo, what string) {
	if !s.git.Exists(repo) || caller.Repo != "" && caller.Repo != repo {
		gitError(w, errNoRepo(repo))
		return
	}
	if !s.gitMayWrite(w, r, caller, caller.CanPush && s.mayWrite(caller.Access, repo), "pull request") {
		return
	}
	num, tail, _ := strings.Cut(what, "/")
	n, err := strconv.Atoi(num)
	if what != "" && (err != nil || n < 1 || strconv.Itoa(n) != num) {
		gitError(w, githost.Errf(githost.CodeNoPull, "There's no pull request %q in %s", num, repo))
		return
	}
	reads := r.Method == http.MethodGet || r.Method == http.MethodHead
	switch {
	case what == "" && reads:
		s.pullListOf(w, r, repo)
	case what == "" && r.Method == http.MethodPost:
		s.pullOpenAs(w, r, repo, caller.Label)
	case tail == "" && reads:
		s.pullGetOf(w, r, repo, n)
	case tail == "" && r.Method == http.MethodPut:
		s.pullChangeAs(w, r, repo, n, caller.Label)
	case tail == "notes" && r.Method == http.MethodPost:
		s.noteAdd(w, r, repo, n, caller.Label)
	default:
		w.Header().Set("Allow", "GET, HEAD, POST, PUT")
		http.Error(w, "not something to do with this address", http.StatusMethodNotAllowed)
	}
}

const (
	// A push sent with `-o pr` opens a pull request for each branch it
	// pushed; pr.title= and pr.base= say more.
	pullOption      = "pr"
	pullTitleOption = "pr.title="
	pullBaseOption  = "pr.base="
	maxPushPulls    = 5
)

// pushPullLines is what a push is told about pull requests: the address
// of the one each pushed branch has, of the one it just opened because
// the push asked, or of the page that opens one for a new branch.
func (s *Server) pushPullLines(ctx context.Context, r *http.Request, repo, who string, head githost.PushHead, refused map[string]githost.Code) []string {
	var title, base string
	asked := head.HasOption(pullOption)
	for _, o := range head.Options {
		if v, ok := strings.CutPrefix(o, pullTitleOption); ok {
			title, asked = v, true
		} else if v, ok := strings.CutPrefix(o, pullBaseOption); ok {
			base, asked = v, true
		}
	}
	def, err := s.git.DefaultBranch(ctx, repo)
	if err != nil {
		return nil
	}
	s.syncPullsOnly(ctx, repo, who)
	pulls, err := s.git.Pulls(ctx, repo)
	if err != nil {
		return nil
	}
	at := s.cloneBase(r) + "/#/git/" + repo
	var out []string
	done := 0
	for _, c := range head.Commands {
		branch, ok := strings.CutPrefix(c.Ref, headsPrefix)
		if _, no := refused[c.Ref]; !ok || no || c.Deletes() || branch == def || branch == base || done == maxPushPulls {
			continue
		}
		done++
		var open *githost.Pull
		for i := range pulls {
			if pulls[i].State == githost.PullOpen && pulls[i].Head == branch {
				open = &pulls[i]
			}
		}
		switch {
		case open != nil:
			out = append(out, "", "Pull request #"+strconv.Itoa(open.Number)+" for "+branch+" ("+open.Title+"):", "  "+at+"/pull/"+strconv.Itoa(open.Number))
		case asked:
			t := title
			if t == "" {
				if commits, err := s.git.Commits(ctx, repo, c.New, "", 1); err == nil && len(commits) > 0 {
					t = commits[0].Subject
				}
			}
			p, err := s.git.OpenPull(ctx, repo, githost.PullInput{Title: t, Base: base, Head: branch, Who: who})
			if err != nil {
				e := gitCoded(err)
				out = append(out, "", "No pull request was opened for "+branch+": "+e.Msg+" ("+string(e.Code)+")")
				continue
			}
			s.record(AuditEntry{Who: who, Area: people.Code, What: "Opened " + pullLabel(repo, p) + " with a push, to bring " + p.Head + " into " + p.Base})
			out = append(out, "", "Opened pull request #"+strconv.Itoa(p.Number)+" for "+branch+" ("+p.Title+"):", "  "+at+"/pull/"+strconv.Itoa(p.Number))
		case c.Creates():
			out = append(out, "", "Open a pull request for "+branch+":", "  "+at+"/pulls/new/"+url.PathEscape(branch))
		}
	}
	if len(out) > 0 {
		out = append(out, "")
	}
	return out
}
