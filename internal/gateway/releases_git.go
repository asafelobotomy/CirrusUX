package gateway

import (
	"mime"
	"net/http"
	"slices"
	"strings"

	"cirrusux/internal/githost"
)

// Releases for scripts and other machines (docs/GIT.md), beside the
// repository's clone address and with the same sign-in, so an access
// token that can clone can download, and one that can push can release:
//
//	GET  /git/<repo>/releases                         the list
//	POST /git/<repo>/releases                         make one
//	GET  /git/<repo>/releases/latest
//	GET  /git/<repo>/releases/latest/download/<file>
//	GET  /git/<repo>/releases/tag/<tag>
//	GET  /git/<repo>/releases/download/<tag>/<file>
//	PUT  /git/<repo>/releases/download/<tag>/<file>   add a file

// releaseAddress splits a path after /git/ that is about releases. what
// is what follows /releases, without its slash.
func releaseAddress(rest string) (repo, what string, ok bool) {
	repo, tail, _ := strings.Cut(rest, "/")
	repo = strings.TrimSuffix(repo, ".git")
	what, ok = strings.CutPrefix(tail+"/", "releases/")
	return repo, strings.TrimSuffix(what, "/"), ok && githost.ValidName(repo) == nil
}

func (s *Server) gitReleases(w http.ResponseWriter, r *http.Request, caller gitCaller, repo, what string) {
	if !s.git.Exists(repo) || caller.Repo != "" && caller.Repo != repo {
		gitError(w, errNoRepo(repo))
		return
	}
	writes := caller.CanPush && s.mayWrite(caller.Access, repo)
	if !s.gitMayWrite(w, r, caller, writes, "release") {
		return
	}
	download, isDownload := strings.CutPrefix(what, "download/")
	i := strings.LastIndexByte(download, '/') // a tag can have slashes, a file can't
	switch {
	case r.Method == http.MethodPost && what == "":
		a, err := readReleaseAsk(w, r)
		var made githost.Release
		if err == nil {
			made, err = s.newReleaseBy(r.Context(), repo, caller.Label, caller.User, a)
		}
		if err != nil {
			gitError(w, err)
			return
		}
		writeJSONStatus(w, http.StatusCreated, made)
	case r.Method == http.MethodPut && isDownload && i > 0:
		rel, err := s.git.ReleaseOf(repo, download[:i])
		if err != nil {
			gitError(w, err)
			return
		}
		s.takeReleaseFile(w, r, repo, rel, download[i+1:], caller.Label, caller.User)
	case r.Method != http.MethodGet && r.Method != http.MethodHead:
		w.Header().Set("Allow", "GET, HEAD, POST, PUT")
		http.Error(w, "not something to do with this address", http.StatusMethodNotAllowed)
	default:
		s.gitReleaseRead(w, r, repo, what, writes)
	}
}

func (s *Server) gitReleaseRead(w http.ResponseWriter, r *http.Request, repo, what string, drafts bool) {
	list, err := s.releases(r.Context(), repo, drafts)
	if err != nil {
		gitError(w, err)
		return
	}
	pick := func(tag string, is func(releaseView) bool) (releaseView, bool) {
		if i := slices.IndexFunc(list, is); i >= 0 {
			return list[i], true
		}
		gitError(w, githost.Errf(githost.CodeNoRelease, "There's no release %s in %s", tag, repo))
		return releaseView{}, false
	}
	latest := func(v releaseView) bool { return v.Latest }
	tagged := func(tag string) func(releaseView) bool { return func(v releaseView) bool { return v.Tag == tag } }

	if what == "" {
		writeJSON(w, list)
	} else if what == "latest" {
		if v, ok := pick(what, latest); ok {
			writeJSON(w, v)
		}
	} else if file, ok := strings.CutPrefix(what, "latest/download/"); ok {
		if v, ok := pick("latest", latest); ok {
			s.sendReleaseFile(w, r, repo, v.Release, file)
		}
	} else if tag, ok := strings.CutPrefix(what, "tag/"); ok {
		if v, ok := pick(tag, tagged(tag)); ok {
			writeJSON(w, v)
		}
	} else if rest, ok := strings.CutPrefix(what, "download/"); ok && strings.Contains(rest, "/") {
		i := strings.LastIndexByte(rest, '/')
		if v, ok := pick(rest[:i], tagged(rest[:i])); ok {
			s.sendReleaseFile(w, r, repo, v.Release, rest[i+1:])
		}
	} else {
		gitError(w, githost.Errf(githost.CodeNoReleaseFile, "There's nothing at this address"))
	}
}

// gitMayWrite answers a request beside the clone address that changes
// something, unless it may: it reports whether to go on. thing is what
// is sent, for the words.
func (s *Server) gitMayWrite(w http.ResponseWriter, r *http.Request, caller gitCaller, writes bool, thing string) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	// Tailscale signs a browser in by itself, so a page of another
	// site must not be able to send this. It can't send PUT or JSON
	// without being let to, and nothing here lets it.
	site := r.Header.Get("Sec-Fetch-Site")
	typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch {
	case site != "" && site != "same-origin" && site != "none", r.Method == http.MethodPost && typ != "application/json":
		gitError(w, githost.Errf(githost.CodeRequest, "Send the %s as JSON, with Content-Type: application/json", thing))
	case !caller.CanPush:
		gitError(w, githost.Errf(githost.CodeTokenReads, "This token can only read"))
	case !writes:
		gitError(w, githost.Errf(githost.CodePersonReads, "Your account can read this repository, not change it"))
	default:
		return true
	}
	return false
}
