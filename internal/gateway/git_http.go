package gateway

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/githost"
	"cirrusux/internal/people"
)

// Smart HTTP for git clients at /git/<name>.git/..., run through
// `git http-backend` as CGI. This route has its own sign-in, outside
// /api's: git can't send the panel's CSRF header.

const gitRequestLimit = 30 * time.Minute

// gitService accepts only the smart protocol's paths. rest is the path
// after /git/.
func gitService(rest string, q url.Values, method string) (repo string, push, ok bool) {
	name, op, found := strings.Cut(rest, ".git/")
	if !found || githost.ValidName(name) != nil {
		return "", false, false
	}
	switch {
	case op == "info/refs" && method == http.MethodGet:
		switch q.Get("service") {
		case "git-upload-pack":
			return name, false, true
		case "git-receive-pack":
			return name, true, true
		}
	case op == "git-upload-pack" && method == http.MethodPost:
		return name, false, true
	case op == "git-receive-pack" && method == http.MethodPost:
		return name, true, true
	}
	return "", false, false
}

type gitCaller struct {
	User    string // the person, for REMOTE_USER
	Label   string // for the audit log
	CanPush bool
	Repo    string // the one repository a token is limited to, if any
	Access  people.Access
	key     *CLIKey // the command line key it signed in through, if one
}

// gitSignsIn reports whether a git client coming the way this request
// did is signed in with no token: only through Tailscale, which names
// the person on every request (and in dev mode). With a password or a
// reverse proxy's login, git needs a token.
func (s *Server) gitSignsIn(r *http.Request) bool {
	return s.cfg.Dev || (s.cfg.Auth == "tailscale" && s.fromTrustedProxy(r) && r.Header.Get("Tailscale-User-Login") != "")
}

// gitCaller signs a git client in: Tailscale's identity header first,
// then a token as the Basic password. A reverse proxy's header (header
// mode) isn't believed here: /git/ is usually let through without the
// proxy's login, so a client could send that header itself. Tailscale
// sets or removes its header on every request it serves.
func (s *Server) gitCaller(r *http.Request) (gitCaller, error) {
	if s.cfg.Auth == "tailscale" && s.fromTrustedProxy(r) {
		if a, ok := s.people.ByLogin(strings.ToLower(strings.TrimSpace(r.Header.Get("Tailscale-User-Login")))); ok {
			return s.gitAs(a, a.ID, true, "")
		}
	}
	if _, secret, ok := r.BasicAuth(); ok {
		if c, ok, err := s.gitByPass(secret); ok {
			return c, err
		}
		tok, ok := s.gitTokens.Check(secret)
		if !ok {
			s.refused("Refused a Git access token that has ended or isn't known" + sender(r))
			return gitCaller{}, githost.Errf(githost.CodeBadToken, "This access token isn't accepted")
		}
		a, ok := s.accessNow(tok.Owner)
		if !ok {
			return gitCaller{}, githost.Errf(githost.CodeTokenOwner, "This token's owner may no longer sign in")
		}
		return s.gitAs(a, `token "`+tok.Name+`" of `+a.ID, tok.Scope == "read-write", tok.Repo)
	}
	if s.cfg.Dev {
		return gitCaller{User: "dev", Label: "dev", CanPush: true, Access: people.Everything("dev", "dev")}, nil
	}
	return gitCaller{}, githost.Errf(githost.CodeSignIn, "Sign in with an access token from the panel")
}

// gitAs is a person as a git client. Someone with nothing in the code
// area isn't let in at all.
func (s *Server) gitAs(a people.Access, label string, push bool, repo string) (gitCaller, error) {
	if !a.At(people.Code, people.Look) {
		return gitCaller{}, githost.Errf(githost.CodeTokenOwner, "Your account has no access to repositories")
	}
	return gitCaller{User: a.ID, Label: label, CanPush: push, Repo: repo, Access: a}, nil
}

var gitProtocolRe = regexp.MustCompile(`^[a-z0-9=:.]{1,64}$`)

func (s *Server) gitHTTP(w http.ResponseWriter, r *http.Request) {
	// Sign in first, so nobody can learn which repositories exist.
	caller, err := s.gitCaller(r)
	if err != nil {
		s.gitRefuse(w, r, "", err)
		return
	}
	if caller.key != nil {
		// Removing the key in the panel ends a clone or push too.
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		done, ok := s.cli.begin(*caller.key, cancel)
		if !ok {
			s.gitRefuse(w, r, "", githost.Errf(githost.CodeBadToken, "This sign-in just ended. Try again"))
			return
		}
		defer done()
		r = r.WithContext(ctx)
	}
	rest := strings.TrimPrefix(r.URL.Path, "/git/")
	if repo, what, ok := releaseAddress(rest); ok {
		s.gitReleases(w, r, caller, repo, what)
		return
	}
	if repo, what, ok := buildAddress(rest); ok {
		s.gitBuilds(w, r, caller, repo, what)
		return
	}
	if repo, what, ok := pullAddress(rest); ok {
		s.gitPulls(w, r, caller, repo, what)
		return
	}
	repo, push, ok := gitService(rest, r.URL.Query(), r.Method)
	if !ok {
		s.gitRefuse(w, r, "", githost.Errf(githost.CodeAddress, "This isn't an address git can clone from or push to"))
		return
	}
	// Tailscale signs a browser in by itself, so a page of another site
	// must not be able to push or fetch as its person (the addresses beside
	// this one have gitMayWrite). git never says where a request is from; a
	// browser always does.
	if r.Method == http.MethodPost && crossSite(r) {
		http.Error(w, "cross-site request refused", http.StatusForbidden)
		return
	}
	// A token for one repository sees no other: the rest don't exist to it.
	if !s.git.Exists(repo) || caller.Repo != "" && caller.Repo != repo {
		s.gitRefuse(w, r, repo, errNoRepo(repo))
		return
	}
	if push && !caller.CanPush {
		s.gitRefuse(w, r, repo, githost.Errf(githost.CodeTokenReads, "This token can only read"))
		return
	}
	if push && !s.mayWrite(caller.Access, repo) {
		s.gitRefuse(w, r, repo, githost.Errf(githost.CodePersonReads, "Your account can read this repository, not push to it"))
		return
	}
	if s.cfg.GitMaxPush > 0 && r.ContentLength > s.cfg.GitMaxPush {
		s.gitRefuse(w, r, repo, errPushTooLarge())
		return
	}
	if push {
		unlock, err := s.git.LockPush(repo)
		if err != nil {
			s.gitRefuse(w, r, repo, err)
			return
		}
		defer unlock()
	}
	ctx, cancel := context.WithTimeout(r.Context(), gitRequestLimit)
	defer cancel()
	release, err := s.git.AcquireBackend(ctx)
	if err != nil {
		s.gitRefuse(w, r, repo, err)
		return
	}
	defer release()
	body, length, err := s.gitBody(w, r)
	if err != nil {
		s.gitRefuse(w, r, repo, err)
		return
	}
	defer body.Close()

	env := []string{
		"GATEWAY_INTERFACE=CGI/1.1", "SERVER_PROTOCOL=HTTP/1.1",
		"REQUEST_METHOD=" + r.Method, "PATH_INFO=/" + rest, "QUERY_STRING=" + r.URL.RawQuery,
		"CONTENT_TYPE=" + r.Header.Get("Content-Type"), "REMOTE_USER=" + caller.User, "REMOTE_ADDR=" + r.RemoteAddr,
	}
	if length >= 0 {
		env = append(env, "CONTENT_LENGTH="+strconv.FormatInt(length, 10))
	}
	if enc := r.Header.Get("Content-Encoding"); enc == "gzip" || enc == "x-gzip" {
		env = append(env, "HTTP_CONTENT_ENCODING="+enc)
	}
	var head githost.PushHead
	receiving := push && r.Method == http.MethodPost
	if receiving {
		head, body = peekPush(r, body)
		if x := s.refuses(ctx, repo, head); x != nil {
			s.record(AuditEntry{Who: caller.Label, Area: people.Code, What: refusePush(w, body, repo, head, x)})
			return
		}
	}
	env = append(env, s.gitServeConfig(receiving && s.git.DeniesRewrite(ctx, repo, head))...)
	if p := r.Header.Get("Git-Protocol"); gitProtocolRe.MatchString(p) {
		env = append(env, "GIT_PROTOCOL="+p)
	}

	var before map[string]string // branches and tags, for builds on push
	if receiving {
		before = s.pushRefs(ctx, repo)
	}
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := s.git.HTTPBackend(ctx, env, body, pw)
		pw.CloseWithError(err)
		done <- err
	}()
	var report pushReport
	send := passOn
	if receiving {
		if head.OK && (head.Can("side-band-64k") || head.Can("side-band")) {
			report.more = func(refused map[string]githost.Code) []string {
				return s.pushPullLines(context.WithoutCancel(ctx), r, repo, caller.Label, head, refused)
			}
		}
		send = func(w http.ResponseWriter, out *bufio.Reader) { report.copy(w, out, s.refusalNote(r)) }
	}
	code := relayCGI(w, pr, send)
	_ = pr.Close()
	err = <-done
	if err != nil {
		slog.Warn("git http-backend", "repo", repo, "err", err)
	}
	if receiving && err == nil && code == http.StatusOK {
		after := context.WithoutCancel(ctx)
		if err := s.git.FixHead(after, repo); err != nil {
			slog.Warn("git default branch", "repo", repo, "err", err)
		}
		for ref, c := range report.refused {
			slog.Info("git refused", "code", c, "repo", repo, "ref", ref)
		}
		what := "Pushed to " + repo
		if sum := s.pushSummary(after, repo, head, report.refused); sum != "" {
			what += ": " + sum
		}
		s.record(AuditEntry{Who: caller.Label, Area: people.Code, What: what})
		go s.syncPullsAfter(repo, caller.Label)
		go s.afterPush(repo, caller.Label, before, head.HasOption(skipBuildsOption))
	}
}

func errPushTooLarge() error {
	return githost.Errf(githost.CodePushTooLarge, "The push is larger than CIRRUS_GIT_MAX_PUSH_MB allows")
}

// gitBody limits the request body. A chunked body (git sends pushes over
// 1 MiB that way) is spooled to a file first, since http-backend wants
// CONTENT_LENGTH. length is -1 for a request without a body.
func (s *Server) gitBody(w http.ResponseWriter, r *http.Request) (io.ReadCloser, int64, error) {
	limited := http.MaxBytesReader(w, r.Body, s.cfg.GitMaxPush)
	if r.Method != http.MethodPost {
		return io.NopCloser(strings.NewReader("")), -1, nil
	}
	if r.ContentLength >= 0 {
		return limited, r.ContentLength, nil
	}
	dir := filepath.Join(s.cfg.DataDir, "git-home")
	f, err := os.CreateTemp(dir, "push-*")
	if err != nil {
		return nil, 0, errSave("the push", err)
	}
	_ = os.Remove(f.Name()) // gone when closed
	n, err := io.Copy(f, limited)
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		f.Close()
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, 0, errPushTooLarge()
		}
		return nil, 0, errSave("the push", err)
	}
	return f, n, nil
}

// relayCGI copies a CGI reply (headers, a blank line, the body) to w,
// the body with send, and returns the status it sent.
func relayCGI(w http.ResponseWriter, out io.Reader, send func(http.ResponseWriter, *bufio.Reader)) int {
	br := bufio.NewReader(out)
	hdr, err := textproto.NewReader(br).ReadMIMEHeader()
	if err != nil {
		http.Error(w, githost.Errf(githost.CodeGit, "git didn't answer").Error(), http.StatusBadGateway)
		return http.StatusBadGateway
	}
	code := http.StatusOK
	if st := hdr.Get("Status"); st != "" {
		if n, err := strconv.Atoi(strings.Fields(st)[0]); err == nil && n >= 100 && n < 600 {
			code = n
		}
		hdr.Del("Status")
	}
	for k, vs := range hdr {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(code)
	send(w, br)
	return code
}

// passOn copies a body as it comes.
func passOn(w http.ResponseWriter, br *bufio.Reader) {
	rc := http.NewResponseController(w)
	buf := make([]byte, 32<<10)
	for {
		n, err := br.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			_ = rc.Flush()
		}
		if err != nil {
			return
		}
	}
}
