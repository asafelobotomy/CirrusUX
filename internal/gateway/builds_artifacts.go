package gateway

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"cirrusux/internal/build"
)

// The files a build kept (artifacts: in its pipeline, docs/BUILDS.md). The
// server packs them, its agent sends the pack here once the build is over,
// and the panel offers it as a download. The gateway keeps the packs of
// each repository's newest builds and drops older ones.

const (
	// maxArtifactsUpload is the largest pack the gateway takes: the
	// helper's own limit (BUILD_ARTIFACTS_MB) is at most this.
	maxArtifactsUpload = 1 << 30
	// keepArtifacts is how many of a repository's builds keep their files.
	keepArtifacts = 10
)

func (b *buildStore) artifactsPath(id string) string {
	return filepath.Join(b.dir, id+".artifacts.tar.gz")
}

var errArtifactsNotWanted = errors.New("that build has no files to take")

func (s *Server) agentBuildArtifacts(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	b, ok := s.builds.peek(id)
	switch {
	case !ok:
		http.Error(w, "no such build", http.StatusNotFound)
		return
	case b.Artifacts == nil || b.ArtifactsReady || !build.Finished(b.State):
		http.Error(w, errArtifactsNotWanted.Error(), http.StatusConflict)
		return
	case r.ContentLength > maxArtifactsUpload:
		http.Error(w, "too large", http.StatusRequestEntityTooLarge)
		return
	}
	tmp, err := os.CreateTemp(s.builds.dir, "upload-*")
	if err != nil {
		http.Error(w, "saving the files failed", http.StatusInternalServerError)
		return
	}
	defer os.Remove(tmp.Name())
	n, err := io.Copy(tmp, http.MaxBytesReader(w, r.Body, maxArtifactsUpload))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		http.Error(w, "too large", http.StatusRequestEntityTooLarge)
		return
	case err != nil || n == 0:
		http.Error(w, "saving the files failed", http.StatusInternalServerError)
		return
	}
	_, err = s.builds.update(id, func(b *BuildRun) error {
		if b.Artifacts == nil || b.ArtifactsReady {
			return errArtifactsNotWanted
		}
		if err := os.Rename(tmp.Name(), s.builds.artifactsPath(id)); err != nil {
			return err
		}
		b.Artifacts.Bytes, b.ArtifactsReady = n, true
		return nil
	})
	switch {
	case errors.Is(err, errArtifactsNotWanted) || errors.Is(err, errNoBuild):
		http.Error(w, errArtifactsNotWanted.Error(), http.StatusConflict)
		return
	case err != nil:
		http.Error(w, "saving the files failed", http.StatusInternalServerError)
		return
	}
	s.builds.pruneArtifacts(b.Repo)
	if kept, ok := s.builds.get(id); ok { // not of a repository deleted meanwhile
		// Signing and publishing read the whole pack, so the agent isn't kept waiting.
		go func() {
			if s.signRecord(kept) {
				kept.Record = true
			}
			s.publishRelease(kept)
			s.proposePull(kept)
		}()
	}
	writeJSON(w, map[string]any{"size": n})
}

// pruneArtifacts drops the kept files of a repository's builds beyond its
// newest keepArtifacts that have any.
func (b *buildStore) pruneArtifacts(repo string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var mine []*BuildRun
	for _, r := range b.runs {
		if r.Repo == repo && r.ArtifactsReady {
			mine = append(mine, r)
		}
	}
	slices.SortFunc(mine, func(x, y *BuildRun) int { return y.Created.Compare(x.Created) })
	for _, r := range mine[min(len(mine), keepArtifacts):] {
		os.Remove(b.artifactsPath(r.ID))
		r.Artifacts, r.ArtifactsReady = nil, false
		_ = b.save(r)
	}
}

// buildArtifacts is the download: the pack as the server made it.
func (s *Server) buildArtifacts(w http.ResponseWriter, r *http.Request) {
	b, ok := s.builds.get(r.PathValue("id"))
	if !ok || !b.ArtifactsReady {
		http.Error(w, "that build has no files to download", http.StatusNotFound)
		return
	}
	f, err := os.Open(s.builds.artifactsPath(b.ID))
	if err != nil {
		http.Error(w, "that build has no files to download", http.StatusNotFound)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		http.Error(w, "reading the files failed", http.StatusInternalServerError)
		return
	}
	name := b.Repo + "-" + fileSafe.ReplaceAllString(b.Ref, "-") + "-" + b.Commit[:8] + "-files.tar.gz"
	h := w.Header()
	h.Set("Content-Type", "application/gzip")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", fi.ModTime(), f)
}
