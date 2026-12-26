package githost

import (
	"context"
	"io"
	"strings"
)

// HTTPBackend runs `git http-backend` over the repositories, as CGI: env
// holds the CGI variables (REQUEST_METHOD, PATH_INFO and so on), stdin
// the request body, and the CGI reply goes to stdout. Only the
// environment given here and Host's own reach git.
func (h *Host) HTTPBackend(ctx context.Context, env []string, stdin io.Reader, stdout io.Writer) error {
	cmd := append([]string{"GIT_PROJECT_ROOT=" + h.Dir, "GIT_HTTP_EXPORT_ALL=1"}, env...)
	return h.execBox(ctx, h.serveBox(env), h.Dir, stdin, stdout, cmd, "http-backend")
}

// serveBox is the box one request is served in: its repository, which only
// the push itself may change.
func (h *Host) serveBox(env []string) box {
	var name, op string
	for _, kv := range env {
		if p, ok := strings.CutPrefix(kv, "PATH_INFO=/"); ok {
			name, op, _ = strings.Cut(p, ".git/")
		}
	}
	switch {
	case ValidName(name) != nil:
		return box{}
	case op == "git-receive-pack":
		return box{write: []string{h.path(name)}}
	}
	return box{read: []string{h.path(name)}}
}
