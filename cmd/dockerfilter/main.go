// cirrusux-dockerfilter sits between the agent and the real Docker socket.
// It runs as root, socket-activated by systemd on a unix socket only the
// cirrusux group can open, and passes through an allow-list: reads (trimmed
// of containers' variables and settings, trim.go), plus
// start/stop/restart of an existing container (Phase 2). Creating, deleting,
// exec, pulls and everything else get 403. Unix sockets don't count as activity
// for the idle check, unlike a TCP proxy container would.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"cirrusux/internal/version"
)

// Optional API version prefix, then the path.
var allowedGet = []*regexp.Regexp{
	regexp.MustCompile(`^(/v[0-9.]+)?/_ping$`),
	regexp.MustCompile(`^(/v[0-9.]+)?/version$`),
	regexp.MustCompile(`^(/v[0-9.]+)?/containers/json$`),
	regexp.MustCompile(`^(/v[0-9.]+)?/containers/[A-Za-z0-9_.-]+/json$`),
}

// Logs, without following (a tail that never ends would hold the agent)
// and with a bounded tail, so one call can't stream a container's whole
// history.
const maxTail = 5000

var allowedLogs = regexp.MustCompile(`^(/v[0-9.]+)?/containers/[A-Za-z0-9_.-]+/logs$`)

// What a container uses, once: a stream would never end.
var allowedStats = regexp.MustCompile(`^(/v[0-9.]+)?/containers/[A-Za-z0-9_.-]+/stats$`)

var allowedPost = regexp.MustCompile(`^(/v[0-9.]+)?/containers/[A-Za-z0-9_.-]+/(start|stop|restart)$`)

var apiVersion = regexp.MustCompile(`^/v1\.([0-9]+)/`)

// oldAPI reports a path naming an API version before 1.24.
func oldAPI(path string) bool {
	m := apiVersion.FindStringSubmatch(path)
	if m == nil {
		return false
	}
	n, err := strconv.Atoi(m[1])
	return err != nil || n < 24
}

func allow(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		if allowedLogs.MatchString(r.URL.Path) {
			q := r.URL.Query()
			f := strings.ToLower(q.Get("follow"))
			n, err := strconv.Atoi(q.Get("tail"))
			return (f == "" || f == "0" || f == "false") && err == nil && n >= 0 && n <= maxTail
		}
		if allowedStats.MatchString(r.URL.Path) {
			return r.URL.Query().Get("stream") == "false"
		}
		for _, re := range allowedGet {
			if re.MatchString(r.URL.Path) {
				return true
			}
		}
	case http.MethodPost:
		// No body: an old API version (before 1.24) took a container's
		// settings (mounts, privileges) in the body of a start.
		if r.ContentLength != 0 || len(r.TransferEncoding) > 0 || oldAPI(r.URL.Path) {
			return false
		}
		// Only the stop timeout may ride along; no other options.
		for k := range r.URL.Query() {
			if k != "t" {
				return false
			}
		}
		return allowedPost.MatchString(r.URL.Path)
	}
	return false
}

func main() {
	upstream := flag.String("upstream", "/var/run/docker.sock", "real Docker socket")
	listen := flag.String("listen", "", "unix socket to listen on when not socket-activated")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("cirrusux-dockerfilter", version.String())
		return
	}

	ln, err := listener(*listen)
	if err != nil {
		slog.Error("listen", "err", err)
		os.Exit(1)
	}
	eng := &engine{socket: *upstream}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(&url.URL{Scheme: "http", Host: "docker"})
		},
		ModifyResponse: eng.answered,
		ErrorHandler:   eng.failed,
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", *upstream)
		}},
	}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allow(r) {
			slog.Warn("denied", "method", r.Method, "path", r.URL.Path)
			http.Error(w, "not allowed by cirrusux-dockerfilter", http.StatusForbidden)
			return
		}
		if allowedLogs.MatchString(r.URL.Path) {
			if kept, err := eng.kept(r.Context(), r.URL.Path); kept {
				if err != nil {
					slog.Warn("a log wasn't passed on", "path", r.URL.Path, "err", err)
				}
				http.Error(w, keptAnswer, http.StatusForbidden)
				return
			}
		}
		proxy.ServeHTTP(w, r)
	})
	// IdleTimeout closes keep-alive connections a client stopped using;
	// WriteTimeout is over the agent's longest wait for an app to stop
	// (catalogue.MaxStopSeconds and some spare).
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 12 * time.Minute,
		IdleTimeout: 60 * time.Second, MaxHeaderBytes: 64 << 10}
	if err := srv.Serve(ln); err != nil {
		slog.Error("serve", "err", err)
		os.Exit(1)
	}
}

// engine remembers whether the container engine answered last time, so a
// server that has none yet says so once, not at each of the agent's reports.
type engine struct {
	socket string
	told   atomic.Bool
}

// failed answers when the engine couldn't be reached. Its socket not being
// there is no fault: the apps module hasn't set up Podman or Docker yet, or
// has only just pointed the filter at it.
func (e *engine) failed(w http.ResponseWriter, _ *http.Request, err error) {
	if absent := errors.Is(err, fs.ErrNotExist); !e.told.Swap(true) {
		if absent {
			slog.Info("no container engine is set up yet, so there are no containers to show")
		} else {
			slog.Warn("the container engine doesn't answer", "socket", e.socket, "err", err)
		}
	}
	http.Error(w, "the container engine isn't answering", http.StatusBadGateway)
}

// answered is trim with the engine marked as there again.
func (e *engine) answered(r *http.Response) error {
	e.told.Store(false)
	return trim(r)
}

// listener uses the socket systemd passed (LISTEN_FDS) or opens one.
func listener(path string) (net.Listener, error) {
	if pid, _ := strconv.Atoi(os.Getenv("LISTEN_PID")); pid == os.Getpid() && os.Getenv("LISTEN_FDS") == "1" {
		return net.FileListener(os.NewFile(3, "systemd-socket"))
	}
	_ = os.Remove(path)
	return net.Listen("unix", path)
}
