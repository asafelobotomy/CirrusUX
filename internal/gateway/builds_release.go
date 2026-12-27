package gateway

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/githost"
	"cirrusux/internal/people"
)

// Releases a build makes (docs/BUILDS.md). A pipeline with release: asks
// for a passed build of a tag to become a release of the repository, with
// the files the build kept and the build's signed record. It is kept here
// (githost/releases.go) and, where copies to GitHub are on, published
// there too (releases_github.go).

// ReleaseResult is how making a build's release went.
type ReleaseResult struct {
	// ID is the release on this server, and Kept how many files this build
	// gave it.
	ID   string `json:"id,omitempty"`
	Kept int    `json:"kept,omitempty"`
	// URL is its copy on GitHub, and Files how many files were sent there.
	URL   string `json:"url,omitempty"`
	Files int    `json:"files,omitempty"`
	Error string `json:"error,omitempty"`
}

// wantsRelease reports whether a build is to become a release.
func (r BuildRun) wantsRelease() bool {
	// A release is of a tag; a branch's build keeps its files and no more.
	return r.Pipeline != nil && r.Pipeline.Release != nil && r.State == build.Passed && r.ArtifactsReady && r.Tag && r.Release == nil
}

// publishRelease makes a build's release if its pipeline asks for one,
// and records how that went on the build and in the Changelog.
func (s *Server) publishRelease(run BuildRun) {
	if !run.wantsRelease() {
		return
	}
	ctx, cancel := context.WithTimeout(s.baseContext(), time.Hour)
	defer cancel()
	res := ReleaseResult{}
	rel, kept, err := s.releaseOfBuild(ctx, run)
	res.ID, res.Kept = rel.ID, kept
	switch {
	case err != nil:
		slog.Info("release failed", "repo", run.Repo, "tag", run.Ref, "err", err)
		s.record(AuditEntry{Who: releaseWho, Area: people.Code, What: "Release of " + run.Repo + " " + run.Ref + " (failed)", Result: err.Error()})
	case rel.Draft:
		s.record(AuditEntry{Who: releaseWho, Area: people.Code, What: fmt.Sprintf("Made a draft release of %s %s with %d files, to publish by hand", run.Repo, run.Ref, kept)})
	default:
		s.record(AuditEntry{Who: releaseWho, Area: people.Code, What: fmt.Sprintf("Released %s %s with %d files", run.Repo, run.Ref, kept)})
		if rel.GitHub != nil && rel.GitHub.Want && s.copiesReleases(run.Repo) {
			res.URL, res.Files, err = s.releaseToGitHub(ctx, run.Repo, rel.ID)
		}
	}
	if err != nil {
		if s.baseContext().Err() != nil {
			return // the gateway is stopping: resumeReleases takes it up again
		}
		res.Error = err.Error()
	}
	_, _ = s.builds.update(run.ID, func(b *BuildRun) error { b.Release = &res; return nil })
}

// releaseWho is who made a build's release, in the Changelog.
const releaseWho = "Builds"

// releaseOfBuild makes the release of a build's tag, or takes the one
// that is there, and adds the files the build kept to it. A file the
// release already has is left as it is.
func (s *Server) releaseOfBuild(ctx context.Context, run BuildRun) (rel githost.Release, kept int, err error) {
	// The tag must still name what was built.
	if sha, err := s.git.Commit(ctx, run.Repo, tagsPrefix+run.Ref); err != nil || sha != run.Commit {
		return rel, 0, errors.New("the tag " + run.Ref + " no longer names the commit that was built")
	}
	want := run.Pipeline.Release
	pack := s.builds.artifactsPath(run.ID)
	names, notes, err := offered(pack, run.Pipeline)
	if err != nil {
		return rel, 0, err
	}
	rel, err = s.git.ReleaseOf(run.Repo, run.Ref)
	if isCode(err, githost.CodeNoRelease) {
		rel, err = s.git.AddRelease(run.Repo, s.newRelease(ctx, run, notes))
		if isCode(err, githost.CodeReleaseExists) { // another build of the tag was first
			rel, err = s.git.ReleaseOf(run.Repo, run.Ref)
		}
	}
	if err != nil {
		return rel, 0, err
	}
	if notes != nil && rel.NotesWritten {
		// A pipeline's own notes are better than a list of commits.
		if rel, err = s.git.ChangeRelease(run.Repo, rel.ID, func(r *githost.Release) error {
			r.Notes, r.NotesWritten = string(notes), false
			return nil
		}); err != nil {
			return rel, 0, err
		}
	}
	add := func(name string, r io.Reader) error {
		_, err := s.git.AddReleaseFile(run.Repo, rel.ID, name, releaseWho, r)
		switch {
		case isCode(err, githost.CodeReleaseFileExists):
			return nil
		case err == nil:
			kept++
		}
		return err
	}
	err = packFiles(pack, func(h *tar.Header, r io.Reader) error {
		if want.Notes != "" && h.Name == want.Notes || !want.Offers(h.Name) || isAur(run.Pipeline, h.Name) {
			return nil
		}
		return add(path.Base(h.Name), r)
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
				return rel, kept, rerr
			}
			if err = add(asset+suffix, bytes.NewReader(raw)); err != nil {
				break
			}
		}
	}
	if err == nil {
		err = s.keepAur(run, rel.ID, pack)
	}
	return rel, kept, err
}

// offered is what a pack holds for a release: the names its files will
// have, and its notes, nil when the pipeline names none.
func offered(pack string, p *build.Pipeline) (names map[string]bool, notes []byte, err error) {
	want := p.Release
	names = map[string]bool{}
	err = packFiles(pack, func(h *tar.Header, r io.Reader) error {
		if want.Notes != "" && h.Name == want.Notes {
			var rerr error
			notes, rerr = io.ReadAll(io.LimitReader(r, githost.MaxReleaseNotes))
			// Cut in the middle of a letter, or not text at all.
			notes = bytes.ToValidUTF8(notes, nil)
			return rerr
		}
		if !want.Offers(h.Name) || isAur(p, h.Name) {
			return nil
		}
		base := path.Base(h.Name)
		if err := githost.ValidReleaseFile(base); err != nil {
			return err
		}
		if names[base] {
			return fmt.Errorf("two kept files are called %s; a release needs each name once", base)
		}
		names[base] = true
		return nil
	})
	switch {
	case err != nil:
		return nil, nil, err
	case want.Notes != "" && notes == nil:
		return nil, nil, errors.New("release: notes: the build kept no file called " + want.Notes)
	case len(names) == 0 && len(p.Aur) == 0:
		return nil, nil, errors.New("the build kept no files for the release to offer")
	}
	return names, notes, nil
}

func (s *Server) newRelease(ctx context.Context, run BuildRun, notes []byte) githost.Release {
	want := run.Pipeline.Release
	rel := githost.Release{Tag: run.Ref, Commit: run.Commit, Title: want.Name(run.Ref), Notes: string(notes), Draft: want.Draft,
		Prerelease: githost.IsPrerelease(run.Ref), Who: run.Who, Build: run.ID, GitHub: &githost.ReleaseGitHub{Want: !want.Here}}
	if want.Prerelease != nil {
		rel.Prerelease = *want.Prerelease
	}
	if notes == nil {
		text, err := s.git.Notes(ctx, run.Repo, run.Commit, run.Ref)
		if err != nil {
			slog.Warn("release notes", "repo", run.Repo, "tag", run.Ref, "err", err)
		}
		rel.Notes, rel.NotesWritten = text, true
	}
	return rel
}

// resumeReleases makes the releases and pull requests that a restart of the
// gateway cut short: of builds that passed in the last day and have no result yet.
func (s *Server) resumeReleases() {
	for _, id := range s.builds.unreleased(time.Now().Add(-24 * time.Hour)) {
		if run, ok := s.builds.get(id); ok {
			if !run.Record && s.signRecord(run) {
				run.Record = true
			}
			s.publishRelease(run)
			s.proposePull(run)
		}
	}
}

func (b *buildStore) unreleased(since time.Time) (ids []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, r := range b.runs {
		if (r.wantsRelease() || r.wantsPull()) && r.Finished != nil && r.Finished.After(since) {
			ids = append(ids, id)
		}
	}
	return ids
}

func isCode(err error, c githost.Code) bool {
	var e *githost.Error
	return errors.As(err, &e) && e.Code == c
}

// recordName is the build record's name as a download, and among a
// release's files for a build under build.yml.
const recordName = "cirrus-build.json"
