package gateway

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/githost"
)

// Releases on GitHub (docs/BUILDS.md). A pipeline with release: asks for
// a passed build of a tag to be published: the gateway copies the tag to
// the repository's GitHub copy, makes a release there for it, and uploads
// the files the build kept, with the build's signed record. It uses the
// token of Copies to GitHub (mirror.go), which no build step ever sees,
// and only for a repository whose copying is on.

const (
	gitHubAPI     = "https://api.github.com"
	gitHubUploads = "https://uploads.github.com"
	maxNotes      = 100 << 10
)

// ReleaseResult is how publishing a build's release went.
type ReleaseResult struct {
	URL   string `json:"url,omitempty"`
	Files int    `json:"files,omitempty"`
	Error string `json:"error,omitempty"`
}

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
}

// publishRelease publishes a build's release if its pipeline asks for
// one, and records how that went on the build and in the Changelog.
func (s *Server) publishRelease(run BuildRun) {
	if run.Pipeline == nil || run.Pipeline.Release == nil || run.State != build.Passed || !run.ArtifactsReady {
		return
	}
	if !run.Tag {
		return // a release is of a tag; a branch's build keeps its files and no more
	}
	ctx, cancel := context.WithTimeout(s.baseContext(), time.Hour)
	defer cancel()
	res := ReleaseResult{}
	var err error
	if res.URL, res.Files, err = s.release(ctx, run); err != nil {
		res.Error = err.Error()
	}
	_, _ = s.builds.update(run.ID, func(b *BuildRun) error { b.Release = &res; return nil })
	const who = "Releases on GitHub"
	if err != nil {
		slog.Info("release on GitHub failed", "repo", run.Repo, "tag", run.Ref, "err", res.Error)
		s.record(AuditEntry{Who: who, What: "Release of " + run.Repo + " " + run.Ref + " on GitHub (failed)", Result: res.Error})
		return
	}
	s.record(AuditEntry{Who: who, What: fmt.Sprintf("Published %s %s on GitHub with %d files", run.Repo, run.Ref, res.Files)})
}

func (s *Server) release(ctx context.Context, run BuildRun) (string, int, error) {
	st := s.mirror
	st.mu.Lock()
	cfg, rule := st.rule(run.Repo)
	token := st.f.Token
	st.mu.Unlock()
	switch {
	case cfg.URL == "" || rule.Mode == MirrorOff:
		return "", 0, githost.Errf(githost.CodeCopyOff, "Copies to GitHub are off for %s, so its release wasn't published. Turn them on in the repository's Settings", run.Repo)
	case token == "":
		return "", 0, githost.Errf(githost.CodeCopyNoToken, "No GitHub token is set")
	}
	// The tag must still name what was built.
	ref := tagsPrefix + run.Ref
	if c, err := s.git.Commits(ctx, run.Repo, ref, "", 1); err != nil || len(c) == 0 || c[0].SHA != run.Commit {
		return "", 0, errors.New("the tag " + run.Ref + " no longer names the commit that was built")
	}
	// What the release offers: each kept file under its own name, and the notes.
	rel := run.Pipeline.Release
	pack := s.builds.artifactsPath(run.ID)
	names := map[string]bool{}
	var notes []byte
	err := packFiles(pack, func(h *tar.Header, r io.Reader) error {
		if rel.Notes != "" && h.Name == rel.Notes {
			var rerr error
			notes, rerr = io.ReadAll(io.LimitReader(r, maxNotes))
			return rerr
		}
		if !rel.Offers(h.Name) {
			return nil
		}
		base := path.Base(h.Name)
		if names[base] {
			return fmt.Errorf("two kept files are called %s; a release needs each name once", base)
		}
		names[base] = true
		return nil
	})
	switch {
	case err != nil:
		return "", 0, err
	case rel.Notes != "" && notes == nil:
		return "", 0, errors.New("release: notes: the build kept no file called " + rel.Notes)
	case len(names) == 0:
		return "", 0, errors.New("the build kept no files for the release to offer")
	}
	st.run.Lock()
	err = s.git.PushOut(ctx, run.Repo, cfg.URL, token, []string{ref})
	st.run.Unlock()
	if err != nil {
		return "", 0, err
	}
	gh := s.mirror.gitHub
	base := gh.api + "/repos/" + strings.TrimPrefix(cfg.URL, "https://github.com/")
	ask := map[string]any{"tag_name": run.Ref, "name": rel.Name(run.Ref)}
	if notes != nil {
		ask["body"] = string(notes)
	} else {
		ask["generate_release_notes"] = true
	}
	body, _ := json.Marshal(ask)
	var made ghRelease
	code, err := gh.do(ctx, token, http.MethodPost, base+"/releases", "application/json", bytes.NewReader(body), int64(len(body)), &made)
	if err == nil && code == http.StatusUnprocessableEntity {
		// There already: add to it, as a second run of the build would.
		code, err = gh.do(ctx, token, http.MethodGet, base+"/releases/tags/"+url.PathEscape(run.Ref), "", nil, 0, &made)
	}
	switch {
	case err != nil:
		return "", 0, err
	case code >= 300 || made.ID == 0:
		return "", 0, gitHubSays(code)
	}
	up := fmt.Sprintf("%s/repos/%s/releases/%d/assets?name=", gh.uploads, strings.TrimPrefix(cfg.URL, "https://github.com/"), made.ID)
	sent := 0
	send := func(name string, r io.Reader, size int64) error {
		code, err := gh.do(ctx, token, http.MethodPost, up+url.QueryEscape(name), "application/octet-stream", r, size, nil)
		switch {
		case err != nil:
			return fmt.Errorf("%s: %w", name, err)
		case code == http.StatusUnprocessableEntity:
			return nil // the release has a file of that name already; it is left
		case code >= 300:
			return fmt.Errorf("%s: %w", name, gitHubSays(code))
		}
		sent++
		return nil
	}
	err = packFiles(pack, func(h *tar.Header, r io.Reader) error {
		if rel.Notes != "" && h.Name == rel.Notes || !rel.Offers(h.Name) {
			return nil
		}
		return send(path.Base(h.Name), io.LimitReader(r, h.Size), h.Size)
	})
	// The record goes by its pipeline's name, since several pipelines can
	// add to one release.
	asset := "cirrus-build-" + run.File + ".json"
	if run.File == "" {
		asset = recordName
	}
	if err == nil && run.Record && !names[asset] && !names[asset+".sig"] {
		for _, suffix := range []string{"", ".sig"} {
			raw, rerr := os.ReadFile(s.builds.recordPath(run.ID) + suffix)
			if rerr != nil {
				return made.HTMLURL, sent, rerr
			}
			if err = send(asset+suffix, bytes.NewReader(raw), int64(len(raw))); err != nil {
				break
			}
		}
	}
	return made.HTMLURL, sent, err
}

// recordName is the build record's name as a download, and among a
// release's files for a build under build.yml.
const recordName = "cirrus-build.json"
