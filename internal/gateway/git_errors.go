package gateway

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"cirrusux/internal/githost"
)

// How Git hosting's failures reach people. Each has a code (githost's
// codes.json, docs/GIT-ERRORS.md) that ends its message, wherever it is
// shown: in the panel, in git's own output, in the Changelog and in the
// log, where `grep CG-301` finds every time it happened.

var gitKindStatus = map[githost.Kind]int{
	githost.Invalid:     http.StatusBadRequest,
	githost.SignIn:      http.StatusUnauthorized,
	githost.Denied:      http.StatusForbidden,
	githost.NotFound:    http.StatusNotFound,
	githost.Exists:      http.StatusConflict,
	githost.Busy:        http.StatusConflict,
	githost.TooLarge:    http.StatusRequestEntityTooLarge,
	githost.Unavailable: http.StatusServiceUnavailable,
	githost.Timeout:     http.StatusGatewayTimeout,
	githost.Failed:      http.StatusBadGateway,
	githost.Internal:    http.StatusInternalServerError,
}

// gitCoded is err as a coded failure. One that has no code is the
// server's own: its words go to the log, not to the person.
func gitCoded(err error) *githost.Error {
	var e *githost.Error
	if errors.As(err, &e) {
		return e
	}
	slog.Error("git", "code", githost.CodeGit, "err", err)
	return githost.Errf(githost.CodeGit, "git failed")
}

// gitStatus logs a failure and maps it to an HTTP status and what to say.
func gitStatus(err error) (int, string) {
	e := gitCoded(err)
	slog.Info("git refused", "code", e.Code, "msg", e.Msg)
	return gitKindStatus[e.Kind], e.Error()
}

// gitError answers a request of the panel with a failure.
func gitError(w http.ResponseWriter, err error) {
	code, msg := gitStatus(err)
	http.Error(w, msg, code)
}

// errGitOff answers whatever is asked of Git hosting while it is off.
func errGitOff() error { return githost.Errf(githost.CodeOff, "Git hosting is off") }

func errNoRepo(name string) error {
	return githost.Errf(githost.CodeNoRepo, "There's no repository called %s", name)
}

func errBadBody() error {
	return githost.Errf(githost.CodeRequest, "The gateway couldn't read the request")
}

// errSave is a failure to write what (the token, the change), whose
// reason goes to the log.
func errSave(what string, err error) error {
	slog.Error("git: saving "+what, "code", githost.CodeSave, "err", err)
	return githost.Errf(githost.CodeSave, "Saving %s failed", what)
}

// gitRefuse answers a git client with a failure. To the first request of
// a clone or push git shows a plain-text answer whatever its status, but
// to the ones after it shows only the status number. Those get the
// failure the way git's own server gives one, inside a 200.
func (s *Server) gitRefuse(w http.ResponseWriter, r *http.Request, repo string, err error) {
	e := gitCoded(err)
	// git's first try is always without a password, so this one says nothing.
	if e.Code != githost.CodeSignIn {
		slog.Info("git refused", "code", e.Code, "repo", repo, "msg", e.Msg)
	}
	if e.Kind == githost.SignIn {
		w.Header().Set("WWW-Authenticate", `Basic realm="CirrusUX Git"`)
	} else if service, ok := strings.CutSuffix(strings.TrimPrefix(r.Header.Get("Content-Type"), "application/x-git-"), "-request"); ok && r.Method == http.MethodPost {
		reply := ""
		switch service {
		case "upload-pack":
			reply = pktLine("ERR " + e.Error())
		case "receive-pack":
			reply = pktLine(string(bandFatal) + e.Error() + "\n")
		}
		if reply != "" {
			w.Header().Set("Content-Type", "application/x-git-"+service+"-result")
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write([]byte(reply))
			return
		}
	}
	http.Error(w, e.Error(), gitKindStatus[e.Kind])
}

// pktLine frames s as git's protocol does: its length in four hex digits,
// themselves included, then s.
func pktLine(s string) string { return fmt.Sprintf("%04x%s", len(s)+4, s) }

// codeHelpURL is the panel's page about a code.
func (s *Server) codeHelpURL(r *http.Request, c githost.Code) string {
	return s.cloneBase(r) + "/#/git/-/errors/" + string(c)
}
