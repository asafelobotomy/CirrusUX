package gateway

import (
	"context"

	"cirrusux/internal/githost"
	"cirrusux/internal/snapshot"
)

// Making a tag, and deleting and putting back releases and their files:
// the actions the panel confirms, each with an undo.

// checkReleaseArgs checks the arguments that name a release, or its file.
func checkReleaseArgs(file bool) func(gitArgs, *snapshot.Snapshot) error {
	return func(a gitArgs, _ *snapshot.Snapshot) error {
		if err := githost.ValidName(a["name"]); err != nil {
			return err
		}
		if a["id"] == "" || a["tag"] == "" {
			return githost.Errf(githost.CodeNoRelease, "Pick a release")
		}
		if file {
			return githost.ValidReleaseFile(a["file"])
		}
		return nil
	}
}

// releaseAction runs do on the release an action names. The tag is only
// for the action's words, so it has to be the release's own.
func releaseAction(undo string, find bool, do func(*githost.Host, gitArgs) error) func(*Server, context.Context, gitArgs) (*ActionReq, []string, error) {
	return func(s *Server, _ context.Context, a gitArgs) (*ActionReq, []string, error) {
		if find {
			if rel, err := s.git.Release(a["name"], a["id"]); err != nil {
				return nil, nil, err
			} else if rel.Tag != a["tag"] {
				return nil, nil, githost.Errf(githost.CodeNoRelease, "That release isn't of the tag %s", a["tag"])
			}
		}
		return gitUndo(undo, a), nil, do(s.git, a)
	}
}

func init() {
	of := func(a gitArgs) string { return "the release " + a["tag"] + " of " + a["name"] }
	for k, v := range map[string]actionSpec{
		"git_tag_create": {
			label: func(a gitArgs) string { return "Made the tag " + a["tag"] + " in " + a["name"] },
			check: func(a gitArgs, _ *snapshot.Snapshot) error {
				if err := githost.ValidName(a["name"]); err != nil {
					return err
				}
				return githost.ValidTag(a["tag"], a["message"])
			},
			local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
				who := whoAsked(ctx)
				_, err := s.makeTag(ctx, a["name"], who, who, a["tag"], a["ref"], a["message"])
				return gitUndo("git_tag_delete", gitArgs{"name": a["name"], "tag": a["tag"]}), nil, err
			},
		},
		"git_release_delete": {
			label: func(a gitArgs) string { return "Deleted " + of(a) },
			check: checkReleaseArgs(false),
			local: releaseAction("git_release_restore", true, func(h *githost.Host, a gitArgs) error { return h.DeleteRelease(a["name"], a["id"]) }),
		},
		"git_release_restore": {
			label: func(a gitArgs) string { return "Put back " + of(a) },
			check: checkReleaseArgs(false),
			local: releaseAction("git_release_delete", false, func(h *githost.Host, a gitArgs) error { return h.RestoreRelease(a["name"], a["id"]) }),
		},
		"git_release_file_delete": {
			label: func(a gitArgs) string { return "Deleted " + a["file"] + " from " + of(a) },
			check: checkReleaseArgs(true),
			local: releaseAction("git_release_file_restore", true, func(h *githost.Host, a gitArgs) error {
				return h.DeleteReleaseFile(a["name"], a["id"], a["file"])
			}),
		},
		"git_release_file_restore": {
			label: func(a gitArgs) string { return "Put back " + a["file"] + " in " + of(a) },
			check: checkReleaseArgs(true),
			local: releaseAction("git_release_file_delete", true, func(h *githost.Host, a gitArgs) error {
				return h.RestoreReleaseFile(a["name"], a["id"], a["file"])
			}),
		},
	} {
		actionSpecs[k] = v
	}
}
