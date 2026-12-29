package gateway

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/githost"
	"cirrusux/internal/snapshot"
)

// Git hosting's changes are actions like the others (confirmed, logged,
// undoable), but the gateway runs them itself, so they work while the
// server sleeps.

type gitArgs = map[string]string

func gitUndo(action string, args gitArgs) *ActionReq { return &ActionReq{Action: action, Args: args} }

func checkGitName(a gitArgs, _ *snapshot.Snapshot) error { return githost.ValidName(a["name"]) }

func checkGitRef(key string) func(gitArgs, *snapshot.Snapshot) error {
	return func(a gitArgs, _ *snapshot.Snapshot) error {
		if err := githost.ValidName(a["name"]); err != nil {
			return err
		}
		if v := a[key]; v == "" || strings.HasPrefix(v, "-") {
			return githost.Errf(githost.CodeRefName, "Pick a %s", key)
		}
		return nil
	}
}

func checkGitTrash(a gitArgs, _ *snapshot.Snapshot) error {
	if githost.TrashName(a["trash"]) == "" {
		return githost.Errf(githost.CodeNoTrash, "Pick a deleted repository")
	}
	return nil
}

// cleanURL is an address without a user name, password, query string or
// fragment: any of them can hold a token.
func cleanURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "an address"
	}
	u.User, u.RawQuery, u.Fragment, u.ForceQuery = nil, "", "", false
	return u.String()
}

func shortRef(ref string) string {
	return strings.TrimPrefix(strings.TrimPrefix(ref, "refs/heads/"), "refs/tags/")
}

var gitActionSpecs = map[string]actionSpec{
	"git_create": {
		label: func(a gitArgs) string { return "Created repository " + a["name"] },
		check: checkGitName,
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			err := s.git.Create(ctx, a["name"], a["description"])
			if err == nil {
				s.gitTokens.dropRepo(a["name"]) // tokens of an earlier repository of this name
				s.buildsNew(a["name"])
			}
			return gitUndo("git_delete", gitArgs{"name": a["name"]}), nil, err
		},
	},
	"git_import": {
		label: func(a gitArgs) string { return "Imported " + cleanURL(a["url"]) + " as repository " + a["name"] },
		check: func(a gitArgs, snap *snapshot.Snapshot) error {
			if a["url"] == "" {
				return githost.Errf(githost.CodeImportAddress, "Give the address to import from")
			}
			return checkGitName(a, snap)
		},
		localTimeout: 30 * time.Minute,
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			err := s.git.Import(ctx, a["name"], a["url"])
			if err == nil {
				s.gitTokens.dropRepo(a["name"])
				s.buildsNew(a["name"])
			}
			return gitUndo("git_delete", gitArgs{"name": a["name"]}), nil, err
		},
	},
	"git_rename": {
		label: func(a gitArgs) string { return "Renamed repository " + a["name"] + " to " + a["to"] },
		check: func(a gitArgs, snap *snapshot.Snapshot) error {
			if err := githost.ValidName(a["to"]); err != nil {
				return err
			}
			return checkGitName(a, snap)
		},
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			err := s.git.Rename(ctx, a["name"], a["to"])
			if err == nil && s.buildSettings != nil {
				s.buildSettings.rename(a["name"], a["to"])
				s.tagWaits.rename(a["name"], a["to"])
				s.secrets.rename(a["name"], a["to"])
				s.mirror.rename(a["name"], a["to"])
			}
			if err == nil {
				s.webhooks.rename(a["name"], a["to"])
				s.deps.move(a["name"], a["to"])
				s.gitTokens.renameRepo(a["name"], a["to"])
				s.buildsMoved(a["name"], a["to"])
			}
			return gitUndo("git_rename", gitArgs{"name": a["to"], "to": a["name"]}), nil, err
		},
	},
	"git_delete": {
		label: func(a gitArgs) string { return "Deleted repository " + a["name"] + " (kept in Deleted repositories)" },
		check: checkGitName,
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			id, err := s.git.Delete(ctx, a["name"])
			if err == nil {
				// Its builds wait with it, out of a new repository's way.
				s.buildsMoved(a["name"], trashBuilds(id))
			}
			return gitUndo("git_restore", gitArgs{"trash": id}), nil, err
		},
	},
	"git_restore": {
		label: func(a gitArgs) string { return "Restored repository " + githost.TrashName(a["trash"]) },
		check: checkGitTrash,
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			name, err := s.git.Restore(ctx, a["trash"])
			if err == nil {
				s.buildsMoved(trashBuilds(a["trash"]), name)
			}
			return gitUndo("git_delete", gitArgs{"name": name}), nil, err
		},
	},
	// The only real deletion: the name typed again, and no undo.
	"git_purge": {
		label: func(a gitArgs) string { return "Deleted " + githost.TrashName(a["trash"]) + " for good" },
		check: checkGitTrash,
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			err := s.git.Purge(ctx, a["trash"], a["confirm"])
			if err == nil {
				s.buildsPurged(a["trash"])
			}
			if err == nil && s.secrets != nil && !s.git.Exists(githost.TrashName(a["trash"])) {
				// Gone for good: so are its secrets, unless a new
				// repository has taken the name since.
				s.secrets.drop(githost.TrashName(a["trash"]))
			}
			if err == nil && s.webhooks != nil && !s.git.Exists(githost.TrashName(a["trash"])) {
				s.webhooks.drop(githost.TrashName(a["trash"]))
				s.deps.move(githost.TrashName(a["trash"]), "")
			}
			return nil, nil, err
		},
	},
	"git_describe": {
		label: func(a gitArgs) string { return "Changed the description of " + a["name"] },
		check: checkGitName,
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			old, err := s.git.SetDescription(ctx, a["name"], a["description"])
			return gitUndo("git_describe", gitArgs{"name": a["name"], "description": old}), nil, err
		},
	},
	"git_default_branch": {
		label: func(a gitArgs) string { return "Made " + a["branch"] + " the default branch of " + a["name"] },
		check: checkGitRef("branch"),
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			old, err := s.git.SetDefaultBranch(ctx, a["name"], a["branch"])
			return gitUndo("git_default_branch", gitArgs{"name": a["name"], "branch": old}), nil, err
		},
	},
	"git_protect": {
		label: func(a gitArgs) string {
			return "Protection in " + a["name"] + ": " + protectionWords(a["mode"], a["tags"])
		},
		check: func(a gitArgs, _ *snapshot.Snapshot) error {
			if err := githost.ValidName(a["name"]); err != nil {
				return err
			}
			if a["tags"] != "" {
				if err := githost.ValidProtectTags(a["tags"]); err != nil {
					return err
				}
			}
			return githost.ValidProtect(a["mode"])
		},
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			undo := gitArgs{"name": a["name"]}
			var err error
			if undo["mode"], err = s.git.SetProtect(ctx, a["name"], a["mode"]); err == nil && a["tags"] != "" {
				undo["tags"], err = s.git.SetProtectTags(ctx, a["name"], a["tags"])
			}
			return gitUndo("git_protect", undo), nil, err
		},
	},
	"git_push_rules": {
		label: func(a gitArgs) string { return "Push rules in " + a["name"] + ": " + rulesWords(rulesOf(a)) },
		check: func(a gitArgs, _ *snapshot.Snapshot) error {
			if err := githost.ValidName(a["name"]); err != nil {
				return err
			}
			if _, err := strconv.Atoi(a["max_file"]); a["max_file"] != "" && err != nil || a["secrets"] != "on" && a["secrets"] != "off" {
				return githost.Errf(githost.CodeSetting, "secrets is on or off, and max_file a whole number of MiB")
			}
			return githost.ValidPushRules(rulesOf(a))
		},
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			old, err := s.git.SetPushRules(ctx, a["name"], rulesOf(a))
			secrets := "on"
			if !old.Secrets {
				secrets = "off"
			}
			return gitUndo("git_push_rules", gitArgs{"name": a["name"], "secrets": secrets, "max_file": strconv.Itoa(old.MaxFileMB), "blocked": strings.Join(old.Blocked, " ")}), nil, err
		},
	},
	"git_links": {
		label: func(a gitArgs) string {
			if n := len(githost.ParseLinks(a["links"])); n > 0 {
				return "Set " + strconv.Itoa(n) + " link rules in " + a["name"]
			}
			return "Removed the link rules of " + a["name"]
		},
		check: func(a gitArgs, _ *snapshot.Snapshot) error {
			if err := githost.ValidName(a["name"]); err != nil {
				return err
			}
			return githost.ValidLinks(githost.ParseLinks(a["links"]))
		},
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			old, err := s.git.SetLinks(ctx, a["name"], githost.ParseLinks(a["links"]))
			return gitUndo("git_links", gitArgs{"name": a["name"], "links": githost.FormatLinks(old)}), nil, err
		},
	},
	"git_branch_delete": {
		label: func(a gitArgs) string { return "Deleted branch " + a["branch"] + " from " + a["name"] },
		check: checkGitRef("branch"),
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			return deleteRef(s, ctx, a["name"], "refs/heads/"+a["branch"])
		},
	},
	"git_tag_delete": {
		label: func(a gitArgs) string { return "Deleted tag " + a["tag"] + " from " + a["name"] },
		check: checkGitRef("tag"),
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			return deleteRef(s, ctx, a["name"], "refs/tags/"+a["tag"])
		},
	},
	"git_ref_restore": {
		label: func(a gitArgs) string { return "Restored " + shortRef(a["ref"]) + " in " + a["name"] },
		check: checkGitRef("ref"),
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			undo := gitUndo("git_branch_delete", gitArgs{"name": a["name"], "branch": shortRef(a["ref"])})
			if strings.HasPrefix(a["ref"], "refs/tags/") {
				undo = gitUndo("git_tag_delete", gitArgs{"name": a["name"], "tag": shortRef(a["ref"])})
			}
			return undo, nil, s.git.RestoreRef(ctx, a["name"], a["ref"], a["sha"])
		},
	},
}

// whoKey holds who asked for a local action, for one that needs to know.
type whoKey struct{}

func whoAsked(ctx context.Context) string {
	who, _ := ctx.Value(whoKey{}).(string)
	return who
}

func deleteRef(s *Server, ctx context.Context, name, ref string) (*ActionReq, []string, error) {
	sha, err := s.git.DeleteRef(ctx, name, ref)
	return gitUndo("git_ref_restore", gitArgs{"name": name, "ref": ref, "sha": sha}), nil, err
}

func init() {
	for k, v := range gitActionSpecs {
		actionSpecs[k] = v
	}
}

// postLocal starts a local action and answers as postAction does.
func (s *Server) postLocal(w http.ResponseWriter, r *http.Request, req ActionReq, spec actionSpec) {
	if s.git == nil && strings.HasPrefix(req.Action, "git_") {
		gitError(w, errGitOff())
		return
	}
	// The stored command (shown by /api/actions) never holds a password
	// from an import address; the runner gets the address as given.
	shown := ActionReq{Action: req.Action, Args: map[string]string{}}
	for k, v := range req.Args {
		if k == "url" {
			v = cleanURL(v)
		}
		shown.Args[k] = v
	}
	c := &Command{ActionReq: shown, Label: s.label(spec, req.Args) + via(r.Context()), Who: userOf(r), ReadOnly: spec.readOnly}
	if strings.HasPrefix(req.Action, "git_pull_") || req.Action == "git_revert" || req.Action == "git_rebase" || req.Action == "git_branch_create" {
		// Who merges is never taken from the panel: Validate drops "by".
		if req.Args == nil {
			req.Args = map[string]string{}
		}
		req.Args["by"] = userOf(r)
	}
	s.queue.AddLocal(c)
	go s.runLocal(*c, req.Args, spec)
	writeJSONStatus(w, http.StatusAccepted, map[string]string{"id": c.ID})
}

// runLocal runs a local action and records its result. c is the command as
// it was queued; it may have dropped out of the queue by the time the
// action ends, so the result is recorded from this copy.
func (s *Server) runLocal(c Command, args gitArgs, spec actionSpec) {
	limit := spec.localTimeout
	if limit == 0 {
		limit = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(s.baseContext(), limit)
	defer cancel()
	undo, out, err := spec.local(s, context.WithValue(ctx, whoKey{}, c.Who), args)
	msg := ""
	if err != nil {
		undo = nil
		var le localErr
		if errors.As(err, &le) {
			msg = string(le)
		} else {
			e := gitCoded(err)
			msg = e.Error()
			slog.Info("git action failed", "action", c.Action, "code", e.Code, "msg", e.Msg)
		}
	}
	c.Output, c.Error, c.Undo, c.State = out, msg, undo, "done"
	if err != nil {
		c.State = "failed"
	} else {
		s.keepRepoOwner(c.Who, c.Action, args)
	}
	// Written down first: whoever is told it's done finds it in Activity.
	s.recordCommand(c)
	s.queue.CompleteLocal(c.ID, err == nil, out, msg, undo)
}

// keepRepoOwner notes who made a repository, for people who may only
// change their own.
func (s *Server) keepRepoOwner(who, action string, args gitArgs) {
	var err error
	switch action {
	case "git_create", "git_import", "git_import_github":
		err = s.people.MadeRepo(who, args["name"])
	case "git_rename":
		err = s.people.RenamedRepo(args["name"], args["to"])
	}
	if err != nil {
		slog.Warn("who made a repository wasn't saved", "err", err)
	}
}
