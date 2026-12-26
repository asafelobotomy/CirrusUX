package build

import (
	"fmt"
	"path"
	"strings"
)

// Release asks for a passed build of a tag to become a release of its
// repository, with the files the build kept (release: in the pipeline
// file). The gateway makes it, and publishes it on GitHub too where
// copies there are on, with its own token (docs/BUILDS.md); the steps
// never see that token.
type Release struct {
	// Title is the release's name; {tag} and {version} stand for the tag
	// and the tag without its leading v. The tag itself if left out.
	Title string `json:"title,omitempty"`
	// Notes is a kept file whose text becomes the release's notes. They
	// are written from the commits if left out.
	Notes string `json:"notes,omitempty"`
	// Files narrows what the release offers to some of the kept files:
	// a file, a folder, or a name with * and ?. All of them if left out.
	Files []string `json:"files,omitempty"`
	// Draft leaves the release for a person to look at and publish.
	Draft bool `json:"draft,omitempty"`
	// Prerelease marks it as one or not; nil goes by the tag, so v1.2.0-rc.1
	// is one.
	Prerelease *bool `json:"prerelease,omitempty"`
	// Here keeps the release on this server only, though the repository is
	// copied to GitHub (github: false).
	Here bool `json:"here,omitempty"`
}

// Offers reports whether a kept file is one the release offers.
func (r Release) Offers(name string) bool {
	if len(r.Files) == 0 {
		return true
	}
	for _, f := range r.Files {
		f = strings.TrimSuffix(f, "/")
		if ok, _ := path.Match(f, name); ok || name == f || strings.HasPrefix(name, f+"/") {
			return true
		}
	}
	return false
}

const releaseHelp = "release: write true, or title:, notes:, files:, draft:, prerelease: and github: under it"

func readRelease(v any) (*Release, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		switch x {
		case "true":
			return &Release{}, nil
		case "false":
			return nil, nil
		}
	case map[string]any:
		if err := onlyKeys(x, "release", "title", "notes", "files", "draft", "prerelease", "github"); err != nil {
			return nil, err
		}
		r := &Release{}
		for key, dst := range map[string]*string{"title": &r.Title, "notes": &r.Notes} {
			if raw, ok := x[key]; ok {
				s, ok := raw.(string)
				if !ok {
					return nil, fmt.Errorf("release: %s: write text", key)
				}
				*dst = s
			}
		}
		draft, err := trueFalse(x, "draft")
		if err != nil {
			return nil, err
		}
		r.Draft = draft != nil && *draft
		if r.Prerelease, err = trueFalse(x, "prerelease"); err != nil {
			return nil, err
		}
		github, err := trueFalse(x, "github")
		if err != nil {
			return nil, err
		}
		r.Here = github != nil && !*github
		r.Files, err = textList(x["files"], "release: files: write a list of kept files or folders, one per line")
		return r, err
	}
	return nil, fmt.Errorf("%s", releaseHelp)
}

// trueFalse reads a yes-or-no under release:, nil when it isn't there.
func trueFalse(m map[string]any, key string) (*bool, error) {
	v, ok := m[key]
	if !ok {
		return nil, nil
	}
	if v != "true" && v != "false" {
		return nil, fmt.Errorf("release: %s: write true or false", key)
	}
	yes := v == "true"
	return &yes, nil
}

func checkRelease(r *Release, artifacts []string) error {
	if r == nil {
		return nil
	}
	if len(artifacts) == 0 {
		return fmt.Errorf("release: needs artifacts:, the files the release offers")
	}
	if len(r.Title) > 200 || strings.ContainsFunc(r.Title, func(c rune) bool { return c < 0x20 || c == 0x7f }) {
		return fmt.Errorf("release: title: one line, up to 200 characters")
	}
	if n := r.Notes; n != "" && (!artifactRe.MatchString(n) || strings.ContainsAny(n, "*?") ||
		strings.Contains(n, "..") || strings.HasSuffix(n, "/")) {
		return fmt.Errorf("release: notes: a file the build keeps, such as dist/NOTES.md")
	}
	if err := checkArtifacts(r.Files); err != nil {
		return fmt.Errorf("release: files: %s", strings.TrimPrefix(err.Error(), "artifacts: "))
	}
	return nil
}

// Name is the release's title for a tag.
func (r Release) Name(tag string) string {
	if r.Title == "" {
		return tag
	}
	return strings.NewReplacer("{tag}", tag, "{version}", strings.TrimPrefix(tag, "v")).Replace(r.Title)
}
