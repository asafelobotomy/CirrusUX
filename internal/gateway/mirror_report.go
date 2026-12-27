package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"strings"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/githost"
)

// Build results on GitHub (docs/GIT.md). A repository that asks for it has
// the builds of its commits shown there as commit statuses, so a pull
// request on GitHub says how its builds here went. It says a pipeline's
// name and how it ended, and nothing of this server: no address, no log.

const (
	// reportFor is how long after a build was made GitHub is told of it. A
	// commit GitHub doesn't have by then isn't coming.
	reportFor = 24 * time.Hour
	// maxReports is how many results one round sends.
	maxReports = 20
	reportWho  = "Results to GitHub"
)

// reportState is a build as GitHub's statuses have it.
func reportState(b BuildRun) (state, words string) {
	switch b.State {
	case build.Passed:
		return "success", "Passed"
	case build.Failed:
		return "failure", "Failed"
	case build.Cancelled:
		return "error", "Cancelled"
	case build.Queued:
		return "pending", "Waiting to start"
	}
	return "pending", "Running"
}

// reportName is what a pipeline's builds are called there.
func reportName(file string) string {
	if file == "" {
		file = "build"
	}
	return "CirrusUX / " + file
}

// reportBuilds tells GitHub how a repository's builds stand, where that
// changed since it was last told.
func (s *Server) reportBuilds(ctx context.Context, repo string, now time.Time) {
	st := s.mirror
	if st == nil || s.builds == nil {
		return
	}
	st.mu.Lock()
	on := st.f.Repos[repo].Report
	st.mu.Unlock()
	if !on {
		return
	}
	st.reporting.Lock() // one round at a time, so no result is overtaken
	defer st.reporting.Unlock()
	st.mu.Lock()
	cfg := st.f.Repos[repo]
	_, token := st.sign(repo, cfg.URL)
	var told map[string]string
	was := ""
	if p := st.f.State[repo]; p != nil {
		told, was = maps.Clone(p.Reported), p.ReportError
	}
	st.mu.Unlock()
	if !cfg.Report || !githost.IsGitHub(cfg.URL) || now.Before(st.reportWait[repo]) {
		return
	}
	if told == nil {
		told = map[string]string{}
	}
	keep, sent, msg := map[string]bool{}, 0, ""
	for _, b := range s.builds.list(repo) { // newest first
		key := b.Commit + " " + b.File
		if b.Tag || keep[key] || now.Sub(b.Created) > reportFor {
			continue
		}
		keep[key] = true
		state, words := reportState(b)
		if told[key] == b.ID+" "+state || sent == maxReports || msg != "" || now.Before(st.reportMiss[repo+" "+key]) {
			continue
		}
		if token == "" {
			msg = errNoSign(cfg.URL).Error()
			continue
		}
		sent++
		switch code, err := s.sendStatus(ctx, cfg.URL, token, b.Commit, state, words, reportName(b.File)); {
		case err != nil:
			msg = err.Error()
		case code == http.StatusCreated:
			told[key] = b.ID + " " + state
			delete(st.reportMiss, repo+" "+key)
		case code == http.StatusUnprocessableEntity:
			// GitHub doesn't have the commit, or not yet.
			st.reportMiss[repo+" "+key] = now.Add(5 * time.Minute)
		case code == http.StatusForbidden:
			msg = githost.Errf(githost.CodeCopyDenied, "GitHub refused the build results: the token needs write access to this repository's commit statuses").Error()
		default:
			msg = gitHubSays(code).Error()
		}
	}
	for key := range st.reportMiss {
		if now.Sub(st.reportMiss[key]) > reportFor {
			delete(st.reportMiss, key)
		}
	}
	delete(st.reportWait, repo)
	if msg != "" {
		st.reportWait[repo] = now.Add(mirrorRetry)
	}
	maps.DeleteFunc(told, func(k, _ string) bool { return !keep[k] })
	if sent == 0 && msg == was {
		return
	}
	s.mirrorSave(repo, func(m *mirrorState) { m.Reported, m.ReportError = told, msg })
	if msg != "" && msg != was {
		slog.Info("build results to GitHub", "repo", repo, "msg", msg)
		s.record(AuditEntry{Who: reportWho, What: "Showing the builds of " + repo + " on GitHub (failed)", Result: msg})
	}
}

func (s *Server) sendStatus(ctx context.Context, url, token, sha, state, words, name string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	body, _ := json.Marshal(map[string]string{"state": state, "description": words, "context": name})
	g := s.mirror.gitHub
	addr := g.api + "/repos/" + strings.TrimSuffix(strings.TrimPrefix(url, "https://github.com/"), ".git") + "/statuses/" + sha
	return g.do(ctx, token, http.MethodPost, addr, "application/json", bytes.NewReader(body), int64(len(body)), nil)
}
