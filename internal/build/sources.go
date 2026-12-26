package build

import (
	"fmt"
	"path"
	"strings"
)

// What a build's source holds beside the commit's files (docs/BUILDS.md):
// the commit's git history, and other repositories this CirrusUX keeps.

// Git settings: how much history the workspace's .git folder holds.
const (
	GitShallow = "shallow" // git: true, the last GitShallowDepth commits
	GitFull    = "full"    // git: full, every branch and tag
	// GitShallowDepth is how many commits git: true brings.
	GitShallowDepth = 50
	// MaxSources is how many other repositories one pipeline may ask for.
	MaxSources = 10
)

// Source is another repository of this CirrusUX, put in the workspace
// before the first step: Repo at Ref (a branch, tag or commit; the
// default branch if empty), in the folder Path.
type Source struct {
	Repo string `json:"repo"`
	Ref  string `json:"ref,omitempty"`
	Path string `json:"path"`
}

func readGit(v any) (string, error) {
	switch v {
	case nil, "false":
		return "", nil
	case "true":
		return GitShallow, nil
	case "full":
		return GitFull, nil
	}
	return "", fmt.Errorf("git: true (the last %d commits), full (all of the history) or false", GitShallowDepth)
}

func readSources(v any) ([]Source, error) {
	if v == nil {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("sources: write a list, each starting with - repo:")
	}
	var out []Source
	for i, raw := range list {
		where := fmt.Sprintf("sources: number %d", i+1)
		m, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: write repo:, path: and, if not the default branch, ref:", where)
		}
		if err := onlyKeys(m, where, "repo", "ref", "path"); err != nil {
			return nil, err
		}
		var s Source
		for _, f := range []struct {
			key  string
			to   *string
			need bool
		}{{"repo", &s.Repo, true}, {"path", &s.Path, true}, {"ref", &s.Ref, false}} {
			switch x := m[f.key].(type) {
			case string:
				*f.to = x
			case nil:
				if f.need {
					return nil, fmt.Errorf("%s: %s: is needed", where, f.key)
				}
			default:
				return nil, fmt.Errorf("%s: %s: write it as text", where, f.key)
			}
		}
		out = append(out, s)
	}
	return out, nil
}

func checkSources(git string, list []Source) error {
	if git != "" && git != GitShallow && git != GitFull {
		return fmt.Errorf("git: true, full or false")
	}
	if len(list) > MaxSources {
		return fmt.Errorf("sources: up to %d", MaxSources)
	}
	for i, s := range list {
		clean := path.Clean(s.Path)
		top, _, _ := strings.Cut(clean, "/")
		switch {
		case !repoRe.MatchString(s.Repo):
			return fmt.Errorf("sources: %q isn't a repository's name", s.Repo)
		case s.Ref != "" && (!branchPatternRe.MatchString(s.Ref) || strings.HasSuffix(s.Ref, "*")):
			return fmt.Errorf("sources: %s: ref: is a branch, tag or commit", s.Repo)
		case s.Path == "" || clean != s.Path || !artifactRe.MatchString(s.Path) || strings.ContainsAny(s.Path, "*?") ||
			clean == "." || strings.HasPrefix(clean, "../") || clean == ".." || top == ".git" || top == ".cirrus-home":
			return fmt.Errorf("sources: %s: path: is a folder in the workspace, such as deps/%s", s.Repo, s.Repo)
		}
		for _, other := range list[:i] {
			if other.Path == s.Path || strings.HasPrefix(s.Path, other.Path+"/") || strings.HasPrefix(other.Path, s.Path+"/") {
				return fmt.Errorf("sources: %s and %s would share a folder", other.Repo, s.Repo)
			}
		}
	}
	return nil
}

// BuildsOnTag reports whether pushing tag starts a build under this
// pipeline: only when the pipeline lists it under tags:.
func (p Pipeline) BuildsOnTag(tag string) bool { return matchAny(p.Tags, tag) }

func matchAny(patterns []string, name string) bool {
	for _, b := range patterns {
		if prefix, star := strings.CutSuffix(b, "*"); star && strings.HasPrefix(name, prefix) || b == name {
			return true
		}
	}
	return false
}

// RepoName reports whether s could name a repository here.
func RepoName(s string) bool { return repoRe.MatchString(s) && !strings.HasSuffix(s, ".git") }
