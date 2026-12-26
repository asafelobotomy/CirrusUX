package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"path"
	"regexp"
	"strings"

	"cirrusux/internal/githost"
)

// Release tags (docs/BUILDS.md). A repository can name the file that
// holds its version. A push that changes that version on the default
// branch then tags the commit v<version>, unless the tag is there
// already, and the tag builds like one a person pushed. A tag is never
// moved.

var (
	tagFromRe = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._-]*(/[A-Za-z0-9._][A-Za-z0-9._-]*){0,7}$`)
	versionRe = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$`)
	cargoRe   = regexp.MustCompile(`(?m)^version\s*=\s*"([^"]*)"\s*$`)
)

func checkTagFrom(file string) error {
	if file == "" {
		return nil
	}
	if len(file) > 200 || !tagFromRe.MatchString(file) || strings.Contains(file, "..") {
		return errors.New("tag_from: a file in the repository, such as VERSION, Cargo.toml or package.json")
	}
	return nil
}

// versionIn reads the version a file holds: Cargo.toml's first version
// line, package.json's "version", or the first line of any other file.
// It is "" unless that is a version such as 1.2.3 or 1.2.3-rc.1.
func versionIn(file, text string) string {
	var v string
	switch path.Base(file) {
	case "Cargo.toml":
		if m := cargoRe.FindStringSubmatch(text); m != nil {
			v = m[1]
		}
	case "package.json":
		var pkg struct {
			Version string `json:"version"`
		}
		if json.Unmarshal([]byte(text), &pkg) == nil {
			v = pkg.Version
		}
	default:
		first, _, _ := strings.Cut(text, "\n")
		v = strings.TrimSpace(first)
	}
	if !versionRe.MatchString(v) {
		return ""
	}
	return v
}

func (s *Server) versionAt(ctx context.Context, repo, sha, file string) string {
	if sha == "" {
		return ""
	}
	blob, err := s.git.Blob(ctx, repo, sha, file)
	if err != nil || blob.Binary || blob.TooLarge {
		return ""
	}
	return versionIn(file, blob.Text)
}

// tagRelease tags the default branch's new commit when a push changed the
// version there, and adds the tag to after so it builds.
func (s *Server) tagRelease(ctx context.Context, repo, who string, before, after map[string]string) {
	file := s.buildSettings.get(repo).TagFrom
	if file == "" {
		return
	}
	branch, err := s.git.DefaultBranch(ctx, repo)
	if err != nil {
		return
	}
	ref := headsPrefix + branch
	old, sha := before[ref], after[ref]
	if sha == "" || old == sha {
		return
	}
	v := s.versionAt(ctx, repo, sha, file)
	if v == "" || v == s.versionAt(ctx, repo, old, file) {
		return
	}
	tag := "v" + v
	if _, taken := after[tagsPrefix+tag]; taken {
		return
	}
	if err := s.git.Tag(ctx, repo, tag, sha); err != nil {
		var gerr *githost.Error
		if !errors.As(err, &gerr) || gerr.Kind != githost.Exists {
			slog.Warn("release tags", "repo", repo, "tag", tag, "err", err)
			s.record(AuditEntry{Who: who, What: "Tag " + tag + " in " + repo + " (failed)", Result: err.Error()})
		}
		return
	}
	after[tagsPrefix+tag] = sha
	s.record(AuditEntry{Who: who, What: "Tagged " + sha[:12] + " in " + repo + " as " + tag + ", the version its push put in " + file})
}
