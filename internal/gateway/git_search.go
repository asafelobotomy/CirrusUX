package gateway

import "net/http"

// Search in the files of repositories, and who last changed each line of
// a file (githost/search.go). Both only read.

func (s *Server) gitSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	found, err := s.git.Search(r.Context(), q.Get("q"), q.Get("repo"))
	gitReply(w, found, err)
}

func (s *Server) gitBlame(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	b, err := s.git.Blame(r.Context(), r.PathValue("name"), q.Get("ref"), q.Get("path"))
	gitReply(w, b, err)
}
