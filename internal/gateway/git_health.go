package gateway

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/githost"
	"cirrusux/internal/people"
	"cirrusux/internal/snapshot"
)

// The health check of repositories (docs/GIT.md). Every repository is
// read whole every CIRRUS_GIT_CHECK_DAYS days and tidied if it is sound;
// damage is written to Activity and shown on the Git page. A person can
// ask for a check at any time. It reads and packs what is on this
// machine: nothing leaves it.

// healthWho is who a check on the timer says made it.
const healthWho = "The health check"

func init() {
	actionSpecs["git_check"] = actionSpec{
		label:        func(a gitArgs) string { return "Checked the health of " + a["name"] },
		check:        checkGitName,
		localTimeout: githost.CheckLimit + time.Minute,
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			v, err := s.git.Check(ctx, a["name"])
			if err != nil {
				return nil, nil, err
			}
			if !v.OK {
				return nil, v.Problems, errDamaged(a["name"], v)
			}
			return nil, []string{healthWords(v)}, nil
		},
	}
	actionSpecs["git_trash_empty"] = actionSpec{
		label: func(a gitArgs) string {
			return "Deleted for good the repositories that were deleted more than " + a["days"] + " days ago"
		},
		check: func(a gitArgs, _ *snapshot.Snapshot) error {
			if n, err := strconv.Atoi(a["days"]); err != nil || n < 1 || n > 3650 {
				return githost.Errf(githost.CodeSetting, "Say how many days a deleted repository is kept, 1 or more")
			}
			return nil
		},
		localTimeout: 10 * time.Minute,
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			days, _ := strconv.Atoi(a["days"])
			gone, err := s.git.EmptyTrash(ctx, days)
			s.buildsSweep()
			for _, name := range gone {
				// Gone for good: so are its secrets, unless a new
				// repository has taken the name since.
				if s.secrets != nil && !s.git.Exists(name) {
					s.secrets.drop(name)
				}
			}
			if len(gone) == 0 {
				return nil, []string{"Nothing was that old"}, err
			}
			return nil, []string{"Deleted for good: " + strings.Join(gone, ", ")}, err
		},
	}
}

func errDamaged(name string, v githost.Health) error {
	return githost.Errf(githost.CodeDamaged, "The health check of %s found damage: %s", name, v.Problems[0])
}

func healthWords(v githost.Health) string {
	took := strconv.Itoa(v.Seconds) + " s"
	if !v.Tidied {
		return "No damage found, in " + took + ". It couldn't be tidied: the gateway's log says why"
	}
	return "No damage found, and tidied, in " + took
}

// RunGitCare checks, once an hour, which repositories are due a health
// check, and makes them one at a time.
func (s *Server) RunGitCare(ctx context.Context) {
	if s.git == nil || s.cfg.GitCheckDays <= 0 {
		return
	}
	// Not straight after a start: an upgrade or a restart shouldn't begin
	// with hours of reading.
	wait := time.NewTimer(5 * time.Minute)
	defer wait.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-wait.C:
			s.healthDue(ctx, time.Now())
			wait.Reset(time.Hour)
		}
	}
}

// healthDue checks every repository whose last check is older than the
// server's interval, or that was never checked.
func (s *Server) healthDue(ctx context.Context, now time.Time) {
	names, err := s.git.Names()
	if err != nil {
		slog.Warn("health check: listing repositories", "err", err)
		return
	}
	every := time.Duration(s.cfg.GitCheckDays) * 24 * time.Hour
	for _, name := range names {
		if ctx.Err() != nil {
			return
		}
		was := s.git.ReadHealth(name)
		if was != nil && now.Sub(was.Checked) < every {
			continue
		}
		v, err := s.git.Check(ctx, name)
		if err != nil {
			slog.Warn("health check", "repo", name, "err", err)
			continue
		}
		slog.Info("health check", "repo", name, "ok", v.OK, "seconds", v.Seconds)
		if !v.OK {
			s.record(AuditEntry{Who: healthWho, Area: people.Code, What: errDamaged(name, v).Error()})
			if was == nil || was.OK {
				s.notice(NoticeHealth, name, "The health check of "+name+" found damage", v.Problems[0], repoLink(name, "settings"))
			}
		} else if was != nil && !was.OK {
			s.record(AuditEntry{Who: healthWho, Area: people.Code, What: "The health check of " + name + " finds no damage any more"})
		}
	}
}
