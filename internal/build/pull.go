package build

import (
	"fmt"
	"strings"
)

// PullRequest asks for the files a passed build of the default branch kept
// to be proposed as a change (pull_request: in the pipeline file), such as
// lock files with newer versions in them. The gateway commits them to a
// branch and opens the pull request (docs/BUILDS.md); the steps get
// nothing to push with.
type PullRequest struct {
	Title string `json:"title,omitempty"`
	// Files narrows it to some of the kept files, as Release.Files.
	Files []string `json:"files,omitempty"`
}

// Name is the pull request's title.
func (p PullRequest) Name() string {
	if p.Title == "" {
		return "Update dependencies"
	}
	return p.Title
}

// Offers reports whether a kept file is one it proposes.
func (p PullRequest) Offers(name string) bool { return Release{Files: p.Files}.Offers(name) }

func readPullRequest(v any) (*PullRequest, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		switch x {
		case "true":
			return &PullRequest{}, nil
		case "false":
			return nil, nil
		}
	case map[string]any:
		if err := onlyKeys(x, "pull_request", "title", "files"); err != nil {
			return nil, err
		}
		p := &PullRequest{}
		if raw, ok := x["title"]; ok {
			if p.Title, ok = raw.(string); !ok {
				return nil, fmt.Errorf("pull_request: title: write text")
			}
		}
		var err error
		p.Files, err = textList(x["files"], "pull_request: files: write a list of kept files or folders, one per line")
		return p, err
	}
	return nil, fmt.Errorf("pull_request: write true, or title: and files: under it")
}

func checkPullRequest(p *PullRequest, artifacts []string) error {
	if p == nil {
		return nil
	}
	if len(artifacts) == 0 {
		return fmt.Errorf("pull_request: needs artifacts:, the files it changes")
	}
	if len(p.Title) > 200 || strings.ContainsFunc(p.Title, func(c rune) bool { return c < 0x20 || c == 0x7f }) {
		return fmt.Errorf("pull_request: title: one line, up to 200 characters")
	}
	return checkPaths("pull_request: files", p.Files)
}
