package gateway

import (
	"log/slog"
	"os"
	"path/filepath"

	"cirrusux/internal/githost"
)

// A repository's builds are kept under its name, so they have to move
// when the name does: with a rename, into Deleted repositories and back
// out of it. A new repository that takes a name starts with none
// (git_moves.go, with all else that is kept under the name).

// trashBuilds is the name a deleted repository's builds wait under. No
// repository can have it, so nothing lists or serves them until the
// repository is restored.
func trashBuilds(id string) string { return ".trash/" + id }

// hidden says a build belongs to no repository that is there now.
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

// noBuild answers a request for a build that isn't there.
func noBuild() error {
	return githost.Errf(githost.CodeNoBuild, "There's no such build. It may have been cleared away, or its repository deleted")
}
