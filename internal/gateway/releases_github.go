package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cirrusux/internal/githost"
	"cirrusux/internal/people"
)

// A release's copy on GitHub (docs/BUILDS.md). The gateway copies the tag
// to the repository's GitHub copy, makes a release there for it, and
// uploads the files the release has here. It uses the token of Copies to
// GitHub (mirror.go), which no build step ever sees, and only for a
// repository whose copying is on.

const (
	gitHubAPI     = "https://api.github.com"
	gitHubUploads = "https://uploads.github.com"
)

// gitHub is the two addresses of GitHub's API; tests stand in for them.
type gitHub struct {
	api, uploads string
	client       *http.Client
}

func newGitHub() *gitHub {
	return &gitHub{api: gitHubAPI, uploads: gitHubUploads, client: &http.Client{
		Timeout: 30 * time.Minute,
		// The token goes to the address asked for and nowhere it points on to.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (g *gitHub) do(ctx context.Context, token, method, addr, typ string, body io.Reader, size int64, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, addr, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "CirrusUX")
	if body != nil {
		req.Header.Set("Content-Type", typ)
		req.ContentLength = size
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return 0, githost.Errf(githost.CodeCopyReach, "GitHub couldn't be reached")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 300 && out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, errors.New("GitHub's answer wasn't readable")
		}
	}
	return resp.StatusCode, nil
}

func gitHubSays(code int) error {
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden:
		return githost.Errf(githost.CodeCopyDenied, "GitHub refused the token: it needs write access to this repository's contents")
	case http.StatusNotFound:
		return githost.Errf(githost.CodeCopyNoRepo, "GitHub has no such repository, or the token can't see it")
	}
	return githost.Errf(githost.CodeCopy, "GitHub answered %d", code)
}

type ghRelease struct {
	ID      int64  `json:"id"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name string `json:"name"`
	} `json:"assets"`
}

// copiesReleases reports whether releases of a repository go to GitHub:
// it has an address there and its copying isn't off.
func (s *Server) copiesReleases(repo string) bool {
	s.mirror.mu.Lock()
	defer s.mirror.mu.Unlock()
	cfg, rule := s.mirror.rule(repo)
	return githost.IsGitHub(cfg.URL) && rule.Mode != MirrorOff
}

// releaseToGitHub publishes a release on GitHub, or adds to the one there
// the files it lacks, and notes on the release how that went. It returns
// how many files it sent.
func (s *Server) releaseToGitHub(ctx context.Context, repo, id string) (addr string, sent int, err error) {
	s.mirror.releasing.Lock()
	defer s.mirror.releasing.Unlock()
	rel, err := s.git.Release(repo, id) // as it is now that its turn has come
	if err != nil {
		return "", 0, err
	}
	addr, sent, err = s.sendRelease(ctx, repo, rel)
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	now := time.Now().UTC()
	_, serr := s.git.ChangeRelease(repo, id, func(r *githost.Release) error {
		if addr == "" && r.GitHub != nil {
			addr = r.GitHub.URL // made earlier; this try didn't get that far
		}
		r.GitHub = &githost.ReleaseGitHub{Want: true, URL: addr, Error: msg, At: &now}
		return nil
	})
	if serr != nil {
		slog.Warn("release on GitHub: noting how it went", "repo", repo, "err", serr)
	}
	const who = "Releases on GitHub"
	if err != nil {
		slog.Info("release on GitHub failed", "repo", repo, "tag", rel.Tag, "err", msg)
		s.record(AuditEntry{Who: who, Area: people.Code, What: "Release of " + repo + " " + rel.Tag + " on GitHub (failed)", Result: msg})
		return addr, sent, err
	}
	s.record(AuditEntry{Who: who, Area: people.Code, What: fmt.Sprintf("Published %s %s on GitHub with %d files", repo, rel.Tag, sent)})
	return addr, sent, nil
}

func (s *Server) sendRelease(ctx context.Context, repo string, rel githost.Release) (string, int, error) {
	st := s.mirror
	st.mu.Lock()
	cfg, rule := st.rule(repo)
	user, token := st.sign(repo, cfg.URL)
	st.mu.Unlock()
	switch {
	case !githost.IsGitHub(cfg.URL) || rule.Mode == MirrorOff:
		return "", 0, githost.Errf(githost.CodeCopyOff, "Copies to GitHub are off for %s, so its release wasn't published there. Turn them on in the repository's Settings", repo)
	case token == "":
		return "", 0, githost.Errf(githost.CodeCopyNoToken, "No GitHub token is set")
	case rel.Draft:
		return "", 0, errors.New("a draft isn't sent to GitHub; publish it first")
	}
	st.run.Lock()
	err := s.git.PushOut(ctx, repo, cfg.URL, user, token, []string{tagsPrefix + rel.Tag})
	st.run.Unlock()
	if err != nil {
		return "", 0, err
	}
	gh, name := st.gitHub, strings.TrimPrefix(cfg.URL, "https://github.com/")
	base := gh.api + "/repos/" + name
	ask := map[string]any{"tag_name": rel.Tag, "name": rel.Title, "prerelease": rel.Prerelease}
	if rel.NotesWritten || rel.Notes == "" {
		ask["generate_release_notes"] = true
	} else {
		ask["body"] = rel.Notes
	}
	body, _ := json.Marshal(ask)
	var made ghRelease
	code, err := gh.do(ctx, token, http.MethodPost, base+"/releases", "application/json", bytes.NewReader(body), int64(len(body)), &made)
	if err == nil && code == http.StatusUnprocessableEntity {
		// There already: add to it, as a second run of the build would.
		code, err = gh.do(ctx, token, http.MethodGet, base+"/releases/tags/"+url.PathEscape(rel.Tag), "", nil, 0, &made)
	}
	switch {
	case err != nil:
		return "", 0, err
	case code >= 300 || made.ID == 0:
		return "", 0, gitHubSays(code)
	}
	there := map[string]bool{}
	for _, a := range made.Assets {
		there[a.Name] = true
	}
	up := fmt.Sprintf("%s/repos/%s/releases/%d/assets?name=", gh.uploads, name, made.ID)
	sent := 0
	for _, f := range rel.Files {
		if there[f.Name] {
			continue
		}
		body, _, err := s.git.OpenReleaseFile(repo, rel, f.Name)
		if err != nil {
			return made.HTMLURL, sent, err
		}
		code, err := gh.do(ctx, token, http.MethodPost, up+url.QueryEscape(f.Name), "application/octet-stream", body, f.Size, nil)
		body.Close()
		switch {
		case err != nil:
			return made.HTMLURL, sent, fmt.Errorf("%s: %w", f.Name, err)
		case code == http.StatusUnprocessableEntity:
			continue // the release has a file of that name already; it is left
		case code >= 300:
			return made.HTMLURL, sent, fmt.Errorf("%s: %w", f.Name, gitHubSays(code))
		}
		sent++
	}
	return made.HTMLURL, sent, nil
}
