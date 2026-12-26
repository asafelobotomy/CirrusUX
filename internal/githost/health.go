package githost

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cirrusux/internal/fsutil"
)

// The health check of a repository (docs/GIT.md): git reads every object
// and follows every link between them, so damage on the disk is found
// when it happens and not on the day a clone fails. A repository that
// passes is then tidied: loose objects are packed, and what nothing has
// named for 30 days is dropped (gc.pruneExpire). What the check found is
// kept in the repository's own folder, so it follows a rename and a
// restore.

// Health is what the last check of a repository found.
type Health struct {
	Checked time.Time `json:"checked"`
	OK      bool      `json:"ok"`
	// Problems are git's own words, a few lines of them.
	Problems []string `json:"problems,omitempty"`
	// Tidied says the repository was packed after it passed.
	Tidied  bool `json:"tidied"`
	Seconds int  `json:"seconds"`
}

const (
	healthFile = "cirrus-health.json"
	// CheckLimit is how long one repository's check and tidy may take.
	CheckLimit      = 2 * time.Hour
	maxProblems     = 10
	maxProblemRunes = 200
)

// fsckArgs checks every object. The old faults a push lets through with a
// warning (gateway/git_push.go) aren't damage here either.
var fsckArgs = []string{
	"-c", "fsck.badTimezone=warn", "-c", "fsck.missingSpaceBeforeDate=warn", "-c", "fsck.missingSpaceBeforeEmail=warn",
	"fsck", "--no-dangling", "--no-progress",
}

// ReadHealth is what the last check of a repository found, or nil when it
// was never checked.
func (h *Host) ReadHealth(name string) *Health {
	raw, err := os.ReadFile(filepath.Join(h.path(name), healthFile))
	if err != nil {
		return nil
	}
	var v Health
	if json.Unmarshal(raw, &v) != nil || v.Checked.IsZero() {
		return nil
	}
	return &v
}

// Check reads the whole of a repository, tidies it if it is sound, and
// keeps and returns what it found. Pushes and clones go on meanwhile; a
// rename or delete waits. An error means the check couldn't be made, not
// that damage was found: that is Health.OK.
func (h *Host) Check(ctx context.Context, name string) (Health, error) {
	if err := h.need(name); err != nil {
		return Health{}, err
	}
	one := h.rw("check:" + name)
	if !one.TryLock() {
		return Health{}, Errf(CodeRepoBusy, "%s is already being checked", name)
	}
	defer one.Unlock()
	shared, err := h.LockPush(name)
	if err != nil {
		return Health{}, err
	}
	defer shared()
	ctx, cancel := context.WithTimeout(ctx, CheckLimit)
	defer cancel()

	p, start := h.path(name), h.now()
	v := Health{OK: true}
	out := &limitWriter{n: 64 << 10}
	err = h.exec(ctx, p, out, nil, fsckArgs...)
	var e *Error
	switch {
	case err == nil:
	case errors.As(err, &e) && e.Code == CodeGit:
		v.OK, v.Problems = false, problemLines(out.buf.String()+"\n"+e.stderr)
	default:
		return Health{}, err // stopped or couldn't run: nothing was learned
	}
	if v.OK {
		if _, err := h.run(ctx, p, 64<<10, "gc", "--quiet"); err != nil {
			if ctx.Err() != nil {
				return Health{}, err
			}
			slog.Warn("git: tidying after a health check", "repo", name, "err", err)
		} else {
			v.Tidied = true
		}
	}
	v.Checked = h.now().UTC()
	v.Seconds = int(v.Checked.Sub(start).Seconds())
	if err := fsutil.WriteJSON(filepath.Join(p, healthFile), v, 0o600); err != nil {
		return v, err
	}
	return v, nil
}

// problemLines picks what git said was wrong out of what fsck printed.
func problemLines(text string) []string {
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		low := strings.ToLower(l)
		if l == "" || strings.HasPrefix(low, "warning") || strings.HasPrefix(low, "notice") || strings.HasPrefix(low, "checking") {
			continue
		}
		if r := []rune(l); len(r) > maxProblemRunes {
			l = string(r[:maxProblemRunes]) + "…"
		}
		if len(lines) == maxProblems {
			lines = append(lines, "and more")
			break
		}
		lines = append(lines, l)
	}
	if len(lines) == 0 {
		lines = []string{"git found the repository damaged without saying where"}
	}
	return lines
}

// OtherRef is something a push made that is neither a branch nor a tag,
// such as refs/notes/commits.
type OtherRef struct {
	Name   string `json:"name"`
	Commit string `json:"commit"`
}

const maxOtherRefs = 200

// otherRefs lists refs outside branches, tags and the server's own. The
// panel shows them so they aren't forgotten: a clone doesn't fetch them
// and nothing protects them.
func (h *Host) otherRefs(ctx context.Context, name string) ([]OtherRef, error) {
	list := []OtherRef{}
	out, err := h.run(ctx, h.path(name), refsLimit, "for-each-ref", "--format=%(refname)%00%(objectname)",
		"--exclude=refs/heads", "--exclude=refs/tags", "--exclude=refs/cirrus")
	if err != nil {
		// git before 2.42 has no --exclude: list all and leave those out here.
		if out, err = h.run(ctx, h.path(name), refsLimit, "for-each-ref", "--format=%(refname)%00%(objectname)"); err != nil {
			return list, err
		}
	}
	for _, f := range records(out, 2) {
		if strings.HasPrefix(f[0], "refs/heads/") || strings.HasPrefix(f[0], "refs/tags/") || strings.HasPrefix(f[0], "refs/cirrus/") {
			continue
		}
		if len(list) == maxOtherRefs {
			break
		}
		list = append(list, OtherRef{Name: f[0], Commit: f[1]})
	}
	return list, nil
}
