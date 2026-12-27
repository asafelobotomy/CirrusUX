package gateway

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/deps"
	"cirrusux/internal/githost"
	"cirrusux/internal/people"
)

// Pull requests a build opens (docs/BUILDS.md). A pipeline with
// pull_request: asks for the files a passed build of the default branch
// kept to be proposed as a change: with a schedule and a package
// manager's update command, that keeps dependencies up to date. The
// gateway makes the commit; the build never gets anything to push with.

const (
	maxPullFiles = 100
	maxPullBytes = 16 << 20
	maxPullRows  = 100
)

// PullResult is how opening a build's pull request went.
type PullResult struct {
	// Number is the pull request, 0 when there was nothing to change.
	Number int    `json:"number,omitempty"`
	Error  string `json:"error,omitempty"`
}

func (r BuildRun) wantsPull() bool {
	return r.Pipeline != nil && r.Pipeline.PullRequest != nil && r.State == build.Passed && r.ArtifactsReady && !r.Tag && r.Pull == nil
}

// proposePull opens or brings up to date a build's pull request, and
// records how that went.
func (s *Server) proposePull(run BuildRun) {
	if !run.wantsPull() {
		return
	}
	ctx, cancel := context.WithTimeout(s.baseContext(), 5*time.Minute)
	defer cancel()
	n, err := s.pullOfBuild(ctx, run)
	res := PullResult{Number: n}
	if err != nil {
		if s.baseContext().Err() != nil {
			return // the gateway is stopping: resumeReleases takes it up again
		}
		res.Error = err.Error()
		slog.Info("a build's pull request failed", "repo", run.Repo, "err", err)
		s.record(AuditEntry{Who: releaseWho, Area: people.Code, What: "Pull request of a build of " + run.Repo + " (failed)", Result: res.Error})
	}
	_, _ = s.builds.update(run.ID, func(b *BuildRun) error { b.Pull = &res; return nil })
}

// pullOfBuild returns the number of the pull request that brings what the
// build changed, 0 when it changed nothing new.
func (s *Server) pullOfBuild(ctx context.Context, run BuildRun) (int, error) {
	repo, want := run.Repo, run.Pipeline.PullRequest
	base, err := s.git.DefaultBranch(ctx, repo)
	if err != nil {
		return 0, err
	}
	if run.Ref != base {
		return 0, errors.New("only a build of " + base + " opens a pull request")
	}
	files, err := s.proposed(run)
	if err != nil {
		return 0, err
	}
	pipeline := run.File
	if pipeline == "" {
		pipeline = "build"
	}
	in := githost.Proposal{Branch: "cirrus/" + pipeline, Message: want.Name(), Commit: run.Commit, Files: files}
	s.syncPulls(ctx, repo, "")
	open, declined, err := s.pullFrom(ctx, repo, in.Branch, base)
	if err != nil {
		return 0, err
	}
	if open == 0 {
		in.Declined = declined
	}
	before := s.pushRefs(ctx, repo)
	sha, err := s.git.Propose(ctx, repo, in)
	if err != nil || sha == "" {
		return 0, err
	}
	title, body := want.Name(), s.pullBody(ctx, run, files)
	var p githost.Pull
	if open > 0 {
		s.syncPulls(ctx, repo, releaseWho)
		p, err = s.git.EditPull(ctx, repo, open, githost.PullEdit{Title: &title, Body: &body, Who: releaseWho})
	} else {
		p, err = s.git.OpenPull(ctx, repo, githost.PullInput{Title: title, Body: body, Base: base, Head: in.Branch, Who: releaseWho})
	}
	// The branch moved, whatever became of the pull request.
	go s.afterPush(repo, releaseWho, before, false)
	if err != nil {
		return 0, err
	}
	if open == 0 {
		s.record(AuditEntry{Who: releaseWho, Area: people.Code, What: "Opened " + pullLabel(repo, p) + ", to bring " + p.Head + " into " + p.Base})
	}
	return p.Number, nil
}

// pullFrom finds the open pull request from head into base. Without one,
// declined is the commit of the newest, if that was closed unmerged.
func (s *Server) pullFrom(ctx context.Context, repo, head, base string) (open int, declined string, err error) {
	all, err := s.git.Pulls(ctx, repo)
	newest := 0
	for _, p := range all {
		if p.Head != head || p.Base != base {
			continue
		}
		if p.State == githost.PullOpen {
			return p.Number, "", nil
		}
		if p.Number > newest {
			newest, declined = p.Number, ""
			if p.State == githost.PullClosed {
				declined = p.HeadSHA
			}
		}
	}
	return 0, declined, err
}

// proposed reads the kept files the pull request is to change.
func (s *Server) proposed(run BuildRun) (map[string][]byte, error) {
	files, size := map[string][]byte{}, 0
	err := packFiles(s.builds.artifactsPath(run.ID), func(h *tar.Header, r io.Reader) error {
		if !run.Pipeline.PullRequest.Offers(h.Name) {
			return nil
		}
		raw, err := io.ReadAll(io.LimitReader(r, maxPullBytes+1))
		if err != nil {
			return err
		}
		files[h.Name] = raw
		if size += len(raw); size > maxPullBytes || len(files) > maxPullFiles {
			return fmt.Errorf("a build's pull request can change up to %d files of %d MiB together", maxPullFiles, maxPullBytes>>20)
		}
		return nil
	})
	if err == nil && len(files) == 0 {
		err = errors.New("the build kept no files for the pull request to change")
	}
	return files, err
}

// pullBody says where the change comes from and, for lock files this
// server can read, which versions it changes.
func (s *Server) pullBody(ctx context.Context, run BuildRun, files map[string][]byte) string {
	file, err := build.FileFor(run.File)
	if err != nil {
		file = build.File
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Made by build `%s` of `%s`. The next build that finds more brings this up to date. Close it to turn these versions down.\n", run.ID, file)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !slices.Contains(deps.Files, path.Base(name)) {
			continue
		}
		old := &capBuffer{n: maxDepFile}
		if err := s.git.Raw(ctx, run.Repo, run.Commit, name, old); err != nil {
			continue
		}
		changes := deps.Changes(deps.Parse(path.Base(name), old.Bytes()), deps.Parse(path.Base(name), files[name]))
		if len(changes) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n### %s\n\n| Package | From | To |\n| --- | --- | --- |\n", cell(name))
		for _, c := range changes[:min(len(changes), maxPullRows)] {
			fmt.Fprintf(&b, "| %s | %s | %s |\n", cell(c.Name), cell(c.From), cell(c.To))
		}
		if more := len(changes) - maxPullRows; more > 0 {
			fmt.Fprintf(&b, "\nAnd %d more.\n", more)
		}
	}
	text := b.String()
	if len(text) > 60<<10 {
		text = text[:strings.LastIndexByte(text[:60<<10], '\n')+1]
	}
	return text
}

// cell writes text from a file as code in a table, so nothing in it is
// read as Markdown.
func cell(s string) string {
	if s == "" {
		return "none"
	}
	if len(s) > 200 {
		s = strings.ToValidUTF8(s[:200], "") + "…"
	}
	return "`" + strings.NewReplacer("`", "'", "|", "/", "\n", " ", "\r", " ").Replace(s) + "`"
}
