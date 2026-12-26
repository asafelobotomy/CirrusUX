package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"unicode/utf8"

	"cirrusux/internal/githost"
	"cirrusux/internal/people"
	"cirrusux/internal/snapshot"
)

// Changes made in the panel (docs/GIT.md "Changes in the panel"): a new
// branch, an edit of one file, a commit taken back, a branch replayed
// onto another. They are held to what a push is held to: a default
// branch that only takes commits whose builds passed isn't changed here,
// and a branch a push may not rewrite isn't rebased here. Afterwards
// they count as a push: builds start, pull requests follow, copies go.

func (s *Server) author(who string) githost.Author {
	in := s.mergeAs(who, "")
	return githost.Author{Name: in.Name, Email: in.Email}
}

// panelMay says whether the panel may add commits to a branch, or with
// rewrite set replace its commits.
func (s *Server) panelMay(ctx context.Context, repo, branch string, rewrite bool) error {
	def, err := s.git.DefaultBranch(ctx, repo)
	if err != nil {
		return err
	}
	if branch == def && s.builds != nil && s.buildSettings.get(repo).Require {
		return githost.Errf(githost.CodeBuildRequired, "%s only takes commits that passed their builds. Make the change on another branch and merge it with a pull request", branch)
	}
	if !rewrite {
		return nil
	}
	mode, err := s.git.Protect(ctx, repo)
	if err != nil {
		return err
	}
	if mode == githost.ProtectAll || mode == githost.ProtectDefault && branch == def {
		return githost.Errf(githost.CodeRewrite, "%s is protected, so its commits can't be replaced. Change the protection in Settings first", branch)
	}
	return nil
}

func short(sha string) string { return sha[:min(len(sha), 12)] }

// gitFilePut commits new contents for one text file. Its own route, not
// an action: the action queue keeps arguments, and a file is too much
// to keep.
func (s *Server) gitFilePut(w http.ResponseWriter, r *http.Request) {
	name, who := r.PathValue("name"), userOf(r)
	var req struct{ Branch, Path, Content, Message, Was string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req); err != nil || !utf8.ValidString(req.Content) {
		gitError(w, errBadBody())
		return
	}
	ctx := context.WithoutCancel(r.Context())
	if err := s.panelMay(ctx, name, req.Branch, false); err != nil {
		gitError(w, err)
		return
	}
	before := s.pushRefs(ctx, name)
	old, made, err := s.git.EditFile(ctx, name, req.Branch, req.Path, []byte(req.Content), req.Was, req.Message, s.author(who))
	if err != nil {
		gitError(w, err)
		return
	}
	s.record(AuditEntry{Who: who, Area: people.Code, What: "Changed " + req.Path + " on " + req.Branch + " of " + name + " in the panel",
		Result: "Commit " + short(made) + ". To take it back, use Revert on that commit. Before: " + short(old)})
	s.syncPulls(ctx, name, who)
	go s.afterPush(name, who, before, false)
	writeJSON(w, map[string]string{"commit": made})
}

func checkBranchArgs(a gitArgs, _ *snapshot.Snapshot) error {
	if err := githost.ValidName(a["name"]); err != nil {
		return err
	}
	if a["branch"] == "" {
		return githost.Errf(githost.CodeRefName, "Name the branch")
	}
	return nil
}

func init() {
	actionSpecs["git_branch_create"] = actionSpec{
		label: func(a gitArgs) string { return "Made branch " + a["branch"] + " in " + a["name"] + " from " + a["ref"] },
		check: checkBranchArgs,
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			ref := a["ref"]
			if ref == "" {
				var err error
				if ref, err = s.git.DefaultBranch(ctx, a["name"]); err != nil {
					return nil, nil, err
				}
			}
			before := s.pushRefs(ctx, a["name"])
			sha, err := s.git.CreateBranch(ctx, a["name"], a["branch"], ref)
			if err != nil {
				return nil, nil, err
			}
			go s.afterPush(a["name"], a["by"], before, true) // the same commit: nothing new to build
			return gitUndo("git_branch_delete", gitArgs{"name": a["name"], "branch": a["branch"]}), []string{a["branch"] + " is at " + short(sha)}, nil
		},
	}
	actionSpecs["git_revert"] = actionSpec{
		label: func(a gitArgs) string {
			return "Took back commit " + short(a["sha"]) + " on " + a["branch"] + " of " + a["name"]
		},
		check: checkBranchArgs,
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			repo := a["name"]
			if err := s.panelMay(ctx, repo, a["branch"], false); err != nil {
				return nil, nil, err
			}
			before := s.pushRefs(ctx, repo)
			_, made, err := s.git.Revert(ctx, repo, a["branch"], a["sha"], s.author(a["by"]))
			if err != nil {
				return nil, nil, err
			}
			s.syncPulls(ctx, repo, a["by"])
			go s.afterPush(repo, a["by"], before, false)
			// Undoing a revert is reverting it: nothing is ever lost.
			return gitUndo("git_revert", gitArgs{"name": repo, "branch": a["branch"], "sha": made}), []string{"The new commit is " + short(made)}, nil
		},
	}
	actionSpecs["git_rebase"] = actionSpec{
		label: func(a gitArgs) string {
			return "Rebased " + a["branch"] + " of " + a["name"] + " onto " + a["ref"]
		},
		check: func(a gitArgs, snap *snapshot.Snapshot) error {
			if a["ref"] == "" {
				return githost.Errf(githost.CodeRefName, "Name what to rebase onto")
			}
			return checkBranchArgs(a, snap)
		},
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			repo := a["name"]
			if err := s.panelMay(ctx, repo, a["branch"], true); err != nil {
				return nil, nil, err
			}
			before := s.pushRefs(ctx, repo)
			old, made, err := s.git.Rebase(ctx, repo, a["branch"], a["ref"], s.author(a["by"]))
			if err != nil {
				return nil, nil, err
			}
			s.syncPulls(ctx, repo, a["by"])
			go s.afterPush(repo, a["by"], before, false)
			return nil, []string{a["branch"] + " was at " + old + " and is at " + made, "To go back: git push --force origin " + old + ":refs/heads/" + a["branch"]}, nil
		},
	}
}
