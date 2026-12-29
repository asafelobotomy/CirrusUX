package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"cirrusux/internal/githost"
	"cirrusux/internal/snapshot"
)

// Moving from GitHub (docs/GIT.md): list what an account has there, and
// import the chosen ones, each as its own action. The GitHub token set
// for copies is used when there is one, so private repositories come
// too; it is read from the gateway's own file and never put in an
// action's arguments, which are kept and shown.

// GitHubRepo is one repository GitHub listed.
type GitHubRepo struct {
	Name        string `json:"name"` // as it would be called here
	URL         string `json:"url"`
	Private     bool   `json:"private,omitempty"`
	Fork        bool   `json:"fork,omitempty"`
	Archived    bool   `json:"archived,omitempty"`
	Description string `json:"description,omitempty"`
	KB          int64  `json:"kb"`
	// Here: a repository of that name is on this server already.
	Here bool `json:"here,omitempty"`
	// Odd: its name can't be used here as it is.
	Odd bool `json:"odd,omitempty"`
}

var gitHubOwnerRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)

const gitHubListPages = 5 // of 100

func (s *Server) gitHubList(w http.ResponseWriter, r *http.Request) {
	owner := r.URL.Query().Get("owner")
	s.mirror.mu.Lock()
	token := s.mirror.f.Token
	s.mirror.mu.Unlock()
	if owner != "" && !gitHubOwnerRe.MatchString(owner) {
		gitError(w, githost.Errf(githost.CodeImportAddress, "That isn't a GitHub account name"))
		return
	}
	if owner == "" && token == "" {
		gitError(w, githost.Errf(githost.CodeImportAddress, "Give a GitHub account name, or set a GitHub token to list your own"))
		return
	}
	gh := s.mirror.gitHub
	out := []GitHubRepo{}
	more := false
	for page := 1; page <= gitHubListPages; page++ {
		addr := fmt.Sprintf("%s/users/%s/repos?type=owner&sort=full_name&per_page=100&page=%d", gh.api, url.PathEscape(owner), page)
		if owner == "" {
			addr = fmt.Sprintf("%s/user/repos?affiliation=owner&sort=full_name&per_page=100&page=%d", gh.api, page)
		}
		var got []struct {
			Name        string `json:"name"`
			FullName    string `json:"full_name"`
			Private     bool   `json:"private"`
			Fork        bool   `json:"fork"`
			Archived    bool   `json:"archived"`
			Description string `json:"description"`
			Size        int64  `json:"size"`
		}
		code, err := gh.get(r.Context(), token, addr, &got)
		if err != nil {
			gitError(w, err)
			return
		}
		if code != http.StatusOK {
			gitError(w, gitHubListSays(code, owner))
			return
		}
		for _, g := range got {
			item := GitHubRepo{Name: strings.ToLower(g.Name), URL: "https://github.com/" + g.FullName, Private: g.Private, Fork: g.Fork,
				Archived: g.Archived, Description: cut(g.Description, 200), KB: g.Size}
			if githost.CheckGitHubURL(item.URL) != nil {
				continue
			}
			item.Odd = githost.ValidName(item.Name) != nil
			item.Here = !item.Odd && s.git.Exists(item.Name)
			out = append(out, item)
		}
		if len(got) < 100 {
			break
		}
		more = page == gitHubListPages
	}
	writeJSON(w, map[string]any{"repos": out, "more": more, "token": token != ""})
}

// get asks GitHub's API for something, with the token when there is one.
func (g *gitHub) get(ctx context.Context, token, addr string, out any) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return 0, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "CirrusUX")
	resp, err := g.client.Do(req)
	if err != nil {
		return 0, githost.Errf(githost.CodeImportReach, "GitHub couldn't be reached")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, githost.Errf(githost.CodeImport, "GitHub's answer wasn't readable")
		}
	}
	return resp.StatusCode, nil
}

func gitHubListSays(code int, owner string) error {
	switch code {
	case http.StatusUnauthorized:
		return githost.Errf(githost.CodeImportSignIn, "GitHub refused the token set for copies. Replace it in a repository's Settings")
	case http.StatusForbidden, http.StatusTooManyRequests:
		return githost.Errf(githost.CodeImportSignIn, "GitHub won't answer more questions for now. Try again in an hour, or set a GitHub token")
	case http.StatusNotFound:
		return githost.Errf(githost.CodeImportNoRepo, "GitHub has no account called %s", owner)
	}
	return githost.Errf(githost.CodeImport, "GitHub answered %d", code)
}

func init() {
	actionSpecs["git_import_github"] = actionSpec{
		label: func(a gitArgs) string {
			l := "Imported " + a["url"] + " as repository " + a["name"]
			if a["copy"] == "on" {
				l += ", and set it as the place it is copied to"
			}
			return l
		},
		check: func(a gitArgs, snap *snapshot.Snapshot) error {
			if err := githost.CheckGitHubURL(a["url"]); err != nil {
				return err
			}
			if a["copy"] != "" && a["copy"] != "on" {
				return githost.Errf(githost.CodeSetting, "copy is on, or left out")
			}
			return checkGitName(a, snap)
		},
		localTimeout: 30 * time.Minute,
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			st := s.mirror
			st.mu.Lock()
			token := st.f.Token
			st.mu.Unlock()
			from := a["url"]
			if token != "" {
				from = "https://x-access-token:" + url.QueryEscape(token) + "@" + strings.TrimPrefix(from, "https://")
			}
			if err := s.git.Import(ctx, a["name"], from); err != nil {
				return nil, nil, err
			}
			s.gitTokens.dropRepo(a["name"])
			s.buildsNew(a["name"])
			if a["copy"] == "on" {
				st.mu.Lock()
				if st.f.Repos == nil {
					st.f.Repos = map[string]MirrorRepo{}
				}
				st.f.Repos[a["name"]] = MirrorRepo{URL: a["url"]}
				delete(st.f.State, a["name"])
				err := st.save()
				st.mu.Unlock()
				if err != nil {
					return gitUndo("git_delete", gitArgs{"name": a["name"]}), []string{"The copy address wasn't saved: set it in the repository's Settings"}, nil
				}
			}
			return gitUndo("git_delete", gitArgs{"name": a["name"]}), nil, nil
		},
	}
}
