package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"cirrusux/internal/githost"
	"cirrusux/internal/people"
)

// Releases and tags made by hand (docs/GIT.md): in the panel under
// /api/git/, and by a script with an access token (releases_git.go).
// Deleting and putting back are actions, with an undo.

// maxReleaseBody holds a release's notes, escaped as JSON.
const maxReleaseBody = 1 << 20

func (s *Server) releaseRoutes(api routes, on func(http.HandlerFunc) http.HandlerFunc) {
	api.HandleFunc("GET /api/git/repos/{name}/releases", on(s.releaseList))
	api.HandleFunc("GET /api/git/repos/{name}/release-notes", on(s.releaseNotes))
	api.HandleFunc("POST /api/git/repos/{name}/releases", on(s.releaseCreate))
	api.HandleFunc("PUT /api/git/repos/{name}/releases/{id}", on(s.releaseEdit))
	api.HandleFunc("POST /api/git/repos/{name}/releases/{id}/github", on(s.releaseGitHubNow))
	api.HandleFunc("GET /api/git/repos/{name}/releases/{id}/files/{file}", on(s.releaseFileGet))
	api.HandleFunc("PUT /api/git/repos/{name}/releases/{id}/files/{file}", on(s.releaseFilePut))
}

// releaseView is a release as the panel and scripts see it.
type releaseView struct {
	githost.Release
	// Latest: the one the latest link means.
	Latest bool `json:"latest"`
	// TagGone: the tag was deleted since; TagMoved: it names another commit now.
	TagGone  bool `json:"tagGone,omitempty"`
	TagMoved bool `json:"tagMoved,omitempty"`
}

// releases is a repository's releases, newest first; drafts are for those
// who may change the repository.
func (s *Server) releases(ctx context.Context, repo string, drafts bool) ([]releaseView, error) {
	list, err := s.git.Releases(repo)
	if err != nil {
		return nil, err
	}
	tags, err := s.git.TagCommits(ctx, repo)
	if err != nil {
		return nil, err
	}
	latest, _ := githost.LatestRelease(list)
	out := []releaseView{}
	for _, r := range list {
		if r.Draft && !drafts {
			continue
		}
		v := releaseView{Release: r, Latest: r.ID == latest.ID}
		if sha, ok := tags[r.Tag]; !r.Draft {
			v.TagGone, v.TagMoved = !ok, ok && sha != r.Commit
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Server) releaseList(w http.ResponseWriter, r *http.Request) {
	repo := r.PathValue("name")
	list, err := s.releases(r.Context(), repo, s.mayWrite(accessOf(r), repo))
	gitReply(w, list, err)
}

// releaseNotes writes the notes a release would get, for the form.
func (s *Server) releaseNotes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repo, tag, target := r.PathValue("name"), q.Get("tag"), q.Get("target")
	if err := githost.ValidTag(tag, ""); err != nil {
		gitError(w, err)
		return
	}
	if sha, err := s.git.Commit(r.Context(), repo, tagsPrefix+tag); err == nil {
		target = sha
	}
	text, err := s.git.Notes(r.Context(), repo, target, tag)
	gitReply(w, map[string]string{"notes": text}, err)
}

// releaseAsk is what someone asks a release to be. Left out, a field
// keeps its value, or for a new release takes its usual one.
type releaseAsk struct {
	Tag string `json:"tag"`
	// Target and Message are for a tag that isn't there yet.
	Target     string  `json:"target"`
	Message    string  `json:"message"`
	Title      *string `json:"title"`
	Notes      *string `json:"notes"` // written from the commits if left out
	Draft      *bool   `json:"draft"`
	Prerelease *bool   `json:"prerelease"`
	GitHub     *bool   `json:"github"`
}

func readReleaseAsk(w http.ResponseWriter, r *http.Request) (releaseAsk, error) {
	var a releaseAsk
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxReleaseBody)).Decode(&a); err != nil {
		return a, errBadBody()
	}
	return a, nil
}

// makeTag makes a tag as who, notes it in the Changelog and starts the
// builds that a push of it would.
func (s *Server) makeTag(ctx context.Context, repo, who, user, tag, target, message string) (string, error) {
	before := s.pushRefs(ctx, repo)
	me := s.gitPeople.get(user)
	by := githost.Tagger{Name: me.Name, Email: user}
	if by.Name == "" {
		by.Name = user
	}
	if len(me.Emails) > 0 {
		by.Email = me.Emails[0]
	}
	sha, err := s.git.CreateTag(ctx, repo, tag, target, message, by)
	if err == nil {
		go s.afterPush(repo, who, before, false)
	}
	return sha, err
}

// newReleaseBy makes a release someone asked for, and its tag if that
// isn't there. who is for the Changelog, user the person.
func (s *Server) newReleaseBy(ctx context.Context, repo, who, user string, a releaseAsk) (githost.Release, error) {
	if err := githost.ValidTag(a.Tag, a.Message); err != nil {
		return githost.Release{}, err
	}
	if _, err := s.git.ReleaseOf(repo, a.Tag); !isCode(err, githost.CodeNoRelease) {
		if err == nil {
			err = githost.Errf(githost.CodeReleaseExists, "%s already has a release for the tag %s", repo, a.Tag)
		}
		return githost.Release{}, err
	}
	if a.GitHub != nil && *a.GitHub && !s.copiesReleases(repo) {
		return githost.Release{}, githost.Errf(githost.CodeCopyOff, "Copies to GitHub are off for %s. Turn them on in its Settings, or release it only here", repo)
	}
	rel := githost.Release{Tag: a.Tag, Title: a.Tag, Who: user, Draft: a.Draft != nil && *a.Draft, Prerelease: githost.IsPrerelease(a.Tag),
		GitHub: &githost.ReleaseGitHub{Want: a.GitHub != nil && *a.GitHub}}
	var err error
	there := false
	if rel.Commit, err = s.git.Commit(ctx, repo, tagsPrefix+a.Tag); err == nil {
		there = true
	}
	if a.Target != "" || !there {
		sha, err := s.git.Commit(ctx, repo, a.Target)
		if err != nil {
			return githost.Release{}, err
		}
		if there && sha != rel.Commit {
			return githost.Release{}, githost.Errf(githost.CodeReleaseTagHere, "The tag %s is already there, on another commit (%s)", a.Tag, rel.Commit[:12])
		}
		rel.Commit = sha
	}
	if a.Notes == nil {
		if rel.Notes, err = s.git.Notes(ctx, repo, rel.Commit, a.Tag); err != nil {
			return githost.Release{}, err
		}
		rel.NotesWritten = true
	}
	a.onto(&rel)
	if !there && rel.Draft {
		// The commit, not the branch: what is published is what was looked at.
		rel.Target = rel.Commit
	}
	made, err := s.git.AddRelease(repo, rel)
	if err != nil {
		return githost.Release{}, err
	}
	if !there && !rel.Draft {
		// After the release, so that a build the tag starts adds to it.
		if _, err := s.makeTag(ctx, repo, who, user, a.Tag, rel.Commit, a.Message); err != nil {
			if derr := s.git.DeleteRelease(repo, made.ID); derr != nil {
				slog.Warn("a release without its tag wasn't taken back", "repo", repo, "tag", a.Tag, "err", derr)
			}
			return githost.Release{}, err
		}
	}
	what := "Released " + repo + " " + a.Tag
	if rel.Draft {
		what = "Made a draft release of " + repo + " " + a.Tag
	}
	s.recordRelease(who, what+via(ctx), "git_release_delete", gitArgs{"name": repo, "id": made.ID, "tag": a.Tag})
	s.toGitHubIfAsked(repo, made)
	return made, nil
}

// onto puts what was asked for on a release.
func (a releaseAsk) onto(r *githost.Release) {
	if a.Title != nil {
		if r.Title = strings.TrimSpace(*a.Title); r.Title == "" {
			r.Title = r.Tag
		}
	}
	if a.Notes != nil && *a.Notes != r.Notes {
		r.Notes, r.NotesWritten = *a.Notes, false
	}
	if a.Draft != nil {
		r.Draft = *a.Draft
	}
	if a.Prerelease != nil {
		r.Prerelease = *a.Prerelease
	}
	if a.GitHub != nil {
		g := githost.ReleaseGitHub{}
		if r.GitHub != nil {
			g = *r.GitHub
		}
		g.Want = *a.GitHub
		r.GitHub = &g
	}
}

func (s *Server) recordRelease(who, what, undo string, args gitArgs) {
	e := AuditEntry{Who: who, Area: people.Code, What: what}
	if undo != "" {
		e.UndoAction = &ActionReq{Action: undo, Args: args}
		e.Undo = s.label(actionSpecs[undo], args)
	}
	s.record(e)
}

// toGitHubIfAsked publishes a release there without keeping anyone
// waiting; the release says how it went.
func (s *Server) toGitHubIfAsked(repo string, r githost.Release) {
	if r.Draft || r.GitHub == nil || !r.GitHub.Want || r.GitHub.URL != "" || !s.copiesReleases(repo) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(s.baseContext(), time.Hour)
		defer cancel()
		_, _, _ = s.releaseToGitHub(ctx, repo, r.ID)
	}()
}

func (s *Server) releaseCreate(w http.ResponseWriter, r *http.Request) {
	a, err := readReleaseAsk(w, r)
	var made githost.Release
	if err == nil {
		made, err = s.newReleaseBy(r.Context(), r.PathValue("name"), userOf(r), userOf(r), a)
	}
	if err != nil {
		gitError(w, err)
		return
	}
	writeJSONStatus(w, http.StatusCreated, made)
}

func (s *Server) releaseEdit(w http.ResponseWriter, r *http.Request) {
	a, err := readReleaseAsk(w, r)
	if err != nil {
		gitError(w, err)
		return
	}
	made, err := s.editRelease(r.Context(), r.PathValue("name"), r.PathValue("id"), userOf(r), a)
	gitReply(w, made, err)
}

// editRelease changes a release; publishing a draft makes its tag.
func (s *Server) editRelease(ctx context.Context, repo, id, who string, a releaseAsk) (githost.Release, error) {
	old, err := s.git.Release(repo, id)
	if err != nil {
		return old, err
	}
	publish := old.Draft && a.Draft != nil && !*a.Draft
	commit, madeTag := old.Commit, false
	if publish {
		// The text first: a tag isn't made for a release that is refused.
		if _, err := s.git.ChangeRelease(repo, id, func(r *githost.Release) error {
			b := a
			b.Draft = nil
			b.onto(r)
			return nil
		}); err != nil {
			return old, err
		}
		commit, err = s.git.Commit(ctx, repo, tagsPrefix+old.Tag)
		if isCode(err, githost.CodeNoRef) {
			target := old.Target
			if target == "" {
				target = old.Commit
			}
			commit, err = target, nil
			madeTag = true
		}
		if err != nil {
			return old, err
		}
	}
	made, err := s.git.ChangeRelease(repo, id, func(r *githost.Release) error {
		a.onto(r)
		if publish {
			r.Commit, r.Target = commit, ""
		}
		return nil
	})
	if err != nil {
		return old, err
	}
	if madeTag {
		if _, err := s.makeTag(ctx, repo, who, who, old.Tag, commit, a.Message); err != nil {
			_, _ = s.git.ChangeRelease(repo, id, func(r *githost.Release) error {
				r.Draft, r.Published, r.Target = true, old.Published, commit
				return nil
			})
			return old, err
		}
	}
	what := "Changed the release " + old.Tag + " of " + repo
	if publish {
		what = "Released " + repo + " " + old.Tag + ", which was a draft"
	} else if made.Draft && !old.Draft {
		what = "Took the release " + old.Tag + " of " + repo + " back to a draft"
	}
	s.recordRelease(who, what+via(ctx), "", nil)
	s.toGitHubIfAsked(repo, made)
	return made, nil
}

// releaseGitHubNow publishes a release on GitHub, or tries again.
func (s *Server) releaseGitHubNow(w http.ResponseWriter, r *http.Request) {
	repo, id := r.PathValue("name"), r.PathValue("id")
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Hour)
	defer cancel()
	if _, _, err := s.releaseToGitHub(ctx, repo, id); err != nil {
		var e *githost.Error
		if errors.As(err, &e) {
			gitError(w, err)
			return
		}
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	rel, err := s.git.Release(repo, id)
	gitReply(w, rel, err)
}
