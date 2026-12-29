package gateway

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"cirrusux/internal/githost"
)

// A repository's builds are kept under its name, so they have to move
// when the name does: with a rename, into Deleted repositories and back
// out of it. A new repository that takes a name starts with none.

// trashBuilds is the name a deleted repository's builds wait under. No
// repository can have it, so nothing lists or serves them until the
// repository is restored.
func trashBuilds(id string) string { return ".trash/" + id }

// hidden says a build belongs to no repository that is there now: its
// repository was deleted, or renamed before builds followed a rename.
func (b *buildStore) hidden(r *BuildRun) bool {
	return b.exists != nil && !b.exists(r.Repo)
}

// rename moves a repository's builds with it. Builds an earlier
// repository left under the new name go first.
func (b *buildStore) rename(from, to string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.dropLocked(to)
	for _, r := range b.runs {
		if r.Repo != from {
			continue
		}
		r.Repo = to
		if err := b.save(r); err != nil {
			slog.Warn("builds: moving a build with its repository", "build", r.ID, "err", err)
		}
	}
}

// drop deletes every build kept under a name, with its log, kept files
// and signed record.
func (b *buildStore) drop(repo string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.dropLocked(repo)
}

func (b *buildStore) dropLocked(repo string) {
	for id, r := range b.runs {
		if r.Repo == repo {
			b.remove(id)
		}
	}
}

// remove forgets a build and deletes its files.
func (b *buildStore) remove(id string) {
	delete(b.runs, id)
	os.Remove(filepath.Join(b.dir, id+".json"))
	os.Remove(b.logPath(id))
	os.Remove(b.artifactsPath(id))
	os.Remove(b.recordPath(id))
	os.Remove(b.recordPath(id) + ".sig")
}

// buildsMoved is called after a repository changed its name.
func (s *Server) buildsMoved(from, to string) {
	if s.builds != nil {
		s.builds.rename(from, to)
	}
}

// buildsNew is called after a repository was made: builds an earlier
// repository of that name left behind aren't its own.
func (s *Server) buildsNew(name string) {
	if s.builds != nil {
		s.builds.drop(name)
	}
}

// buildsPurged is called after a deleted repository went for good.
func (s *Server) buildsPurged(trash string) {
	if s.builds != nil {
		s.builds.drop(trashBuilds(trash))
	}
}

// buildsSweep drops the builds of deleted repositories that have gone
// for good.
func (s *Server) buildsSweep() {
	if s.builds == nil {
		return
	}
	left, err := s.git.ListTrash()
	if err != nil {
		return
	}
	keep := map[string]bool{}
	for _, t := range left {
		keep[trashBuilds(t.ID)] = true
	}
	s.builds.mu.Lock()
	defer s.builds.mu.Unlock()
	for id, r := range s.builds.runs {
		if strings.HasPrefix(r.Repo, trashBuilds("")) && !keep[r.Repo] {
			s.builds.remove(id)
		}
	}
}

// noBuild answers a request for a build that isn't there.
func noBuild() error {
	return githost.Errf(githost.CodeNoBuild, "There's no such build. It may have been cleared away, or its repository deleted")
}
