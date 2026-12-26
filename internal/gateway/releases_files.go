package gateway

import (
	"io"
	"mime"
	"net/http"

	"cirrusux/internal/githost"
)

// The files of a release: downloading them, and adding one.

func (s *Server) releaseFileGet(w http.ResponseWriter, r *http.Request) {
	repo := r.PathValue("name")
	rel, err := s.git.Release(repo, r.PathValue("id"))
	if err == nil && rel.Draft && !s.mayWrite(accessOf(r), repo) {
		err = githost.Errf(githost.CodeNoRelease, "There's no release %s in %s", rel.ID, repo)
	}
	if err != nil {
		gitError(w, err)
		return
	}
	s.sendReleaseFile(w, r, repo, rel, r.PathValue("file"))
}

func (s *Server) sendReleaseFile(w http.ResponseWriter, r *http.Request, repo string, rel githost.Release, name string) {
	f, info, err := s.git.OpenReleaseFile(repo, rel, name)
	if err != nil {
		gitError(w, err)
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": info.Name}))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("ETag", `"`+info.SHA256+`"`)
	http.ServeContent(w, r, "", info.Added, f)
}

func (s *Server) releaseFilePut(w http.ResponseWriter, r *http.Request) {
	repo := r.PathValue("name")
	rel, err := s.git.Release(repo, r.PathValue("id"))
	if err != nil {
		gitError(w, err)
		return
	}
	s.takeReleaseFile(w, r, repo, rel, r.PathValue("file"), userOf(r), userOf(r))
}

// takeReleaseFile adds an uploaded file to a release and answers with it.
func (s *Server) takeReleaseFile(w http.ResponseWriter, r *http.Request, repo string, rel githost.Release, name, who, user string) {
	if r.ContentLength > githost.MaxReleaseFile {
		gitError(w, githost.Errf(githost.CodeReleaseFull, "A release's file can be up to %d GB", githost.MaxReleaseFile>>30))
		return
	}
	var body io.Reader = http.MaxBytesReader(w, r.Body, githost.MaxReleaseFile+1)
	f, err := s.git.AddReleaseFile(repo, rel.ID, name, user, body)
	if err != nil {
		gitError(w, err)
		return
	}
	s.recordRelease(who, "Added "+name+" to the release "+rel.Tag+" of "+repo+via(r.Context()), "git_release_file_delete",
		gitArgs{"name": repo, "id": rel.ID, "tag": rel.Tag, "file": name})
	writeJSONStatus(w, http.StatusCreated, f)
}
