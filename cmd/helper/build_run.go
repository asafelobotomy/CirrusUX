package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/helperapi"
)

// maxBuildLog is how much of a build's output is kept.
const maxBuildLog = 4 << 20

// buildCmd runs a command with its output going to out, and returns its
// exit code; err is set only when it couldn't run or was stopped. Tests
// replace it.
//
// It takes no environment on purpose: these commands run as root, and
// nothing from a build (a secret's name least of all) belongs in root's
// environment. Secrets reach a step as files (stepSecrets).
var buildCmd = func(ctx context.Context, out io.Writer, name string, args ...string) (int, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = 10 * time.Second
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, nil
	case errors.As(err, &exit) && ctx.Err() == nil:
		return exit.ExitCode(), nil
	}
	return -1, err
}

// chownTree gives the workspace to the build user; tests, which can't,
// replace it.
var chownTree = build.ChownTree

// buildRun is the build itself, run by systemd as cirrusux-job-<job>.
func buildRun(c conf, job string) (helperapi.Result, error) {
	dir := filepath.Join(buildsDir, job)
	raw, err := os.ReadFile(filepath.Join(dir, "request.json"))
	if err != nil {
		return helperapi.Result{}, err
	}
	req, err := build.DecodeRequest(raw)
	if err != nil {
		return helperapi.Result{}, err
	}
	if req.Secrets, err = takeSecrets(dir); err != nil {
		return helperapi.Result{}, err
	}
	if err := req.Validate(); err != nil {
		return helperapi.Result{}, err
	}
	logf, err := os.OpenFile(filepath.Join(dir, "log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND|syscall.O_NOFOLLOW, 0o644)
	if err != nil {
		return helperapi.Result{}, err
	}
	defer logf.Close()
	capped := &cappedLog{w: logf, left: maxBuildLog}
	var values []string
	for _, v := range req.Secrets {
		values = append(values, v)
	}
	masked := build.NewMasker(capped, values)
	b := &builder{c: c, req: req, dir: dir, log: masked}
	b.st = build.NewStatus(req, time.Now())
	b.save()

	stopped, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	turn, err := waitTurn(stopped, c.Build.maxParallel(), req, b.logf)
	defer turn()
	ctx, cancel := context.WithTimeout(stopped, time.Duration(req.Pipeline.Minutes)*time.Minute)
	defer cancel()

	if err == nil {
		err = b.run(ctx)
	}
	defer b.cleanup()
	if stopped.Err() == nil {
		b.keepArtifacts()
	}
	defer masked.Flush()
	switch {
	case stopped.Err() != nil:
		b.logf("\nCancelled.\n")
		finishStatus(&b.st, build.Cancelled, "Cancelled")
	case ctx.Err() != nil:
		msg := fmt.Sprintf("Stopped after the pipeline's time limit (%d min)", req.Pipeline.Minutes)
		b.logf("\n%s.\n", msg)
		finishStatus(&b.st, build.Failed, msg)
	case err != nil:
		b.logf("\n%v\n", err)
		finishStatus(&b.st, build.Failed, err.Error())
	default:
		finishStatus(&b.st, build.Passed, "")
	}
	b.save()
	return helperapi.Result{Output: []string{"build " + job + ": " + b.st.State}}, nil
}

type builder struct {
	c   conf
	req build.Request
	dir string
	log io.Writer // the build's log, with secrets hidden
	st  build.Status
	// cache is the host folder mounted at /cache, if the pipeline has one.
	cache string
}

func (b *builder) save()                        { saveBuildStatus(b.dir, b.st) }
func (b *builder) logf(format string, a ...any) { fmt.Fprintf(b.log, format, a...) }
func (b *builder) workspace() string            { return filepath.Join(b.dir, "workspace") }
func (b *builder) rt() string                   { return b.c.ContainerRuntime }
func (b *builder) cmd(ctx context.Context, args ...string) (int, error) {
	return buildCmd(ctx, b.log, b.rt(), args...)
}

func (b *builder) secretsDir(i int) string {
	return filepath.Join(b.dir, "secrets-"+strconv.Itoa(i+1))
}

func (b *builder) dropSecrets(i int) {
	_ = os.Chmod(b.secretsDir(i), 0o700)
	_ = os.RemoveAll(b.secretsDir(i))
}

// stepSecrets writes the secrets step i names as files only the build
// user can read, in a folder of the build's own that the step mounts
// read-only; "" when the step names none. The folder goes when the step
// ends. Values are never on a command line or in root's environment.
func (b *builder) stepSecrets(i int) (string, error) {
	names := b.req.Pipeline.Steps[i].Secrets
	if len(names) == 0 {
		return "", nil
	}
	dir := b.secretsDir(i)
	b.dropSecrets(i)
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", err
	}
	for _, n := range names {
		if !build.SecretNameRe.MatchString(n) {
			return "", fmt.Errorf("%q isn't a secret's name", n)
		}
		if err := os.WriteFile(filepath.Join(dir, n), []byte(b.req.Secrets[n]), 0o400); err != nil {
			return "", err
		}
	}
	if err := chownTree(dir, build.UID, build.UID); err != nil {
		return "", err
	}
	return dir, os.Chmod(dir, 0o500)
}

// takeSecrets reads the build's secrets and removes their file, so they
// are on disk only until the build starts.
func takeSecrets(dir string) (map[string]string, error) {
	p := filepath.Join(dir, "secrets.json")
	raw, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := os.Remove(p); err != nil {
		return nil, err
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("secrets: %v", err)
	}
	return m, nil
}

func (b *builder) run(ctx context.Context) error {
	b.logf("Building %s at %s (%s)\n", b.req.Repo, b.req.Commit[:12], b.req.Ref)
	if err := rootAllowed(b.c, b.req); err != nil {
		return err
	}
	if err := b.prepare(ctx); err != nil {
		return err
	}
	// After a step fails, only steps marked always: still run; a step
	// marked allow_failure: fails by itself.
	var failed error
	for i, s := range b.req.Pipeline.Steps {
		if failed != nil && !s.Always {
			b.st.Steps[i].State = build.Skipped
			continue
		}
		err := b.step(ctx, i, s)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil && s.AllowFailure:
			b.logf("%v. The pipeline lets this step fail, so the build carries on.\n", err)
		case err != nil && failed == nil:
			failed = err
		}
	}
	return failed
}

// prepare sets up the network and its firewall, then unpacks the source
// for the build user.
func (b *builder) prepare(ctx context.Context) error {
	if b.rt() == "" {
		return errors.New("builds need CONTAINER_RUNTIME in helper.env")
	}
	rules := filepath.Join(b.dir, "firewall.nft")
	if err := os.WriteFile(rules, []byte(build.Firewall()), 0o600); err != nil {
		return err
	}
	if code, err := buildCmd(ctx, b.log, "nft", "-f", rules); err != nil || code != 0 {
		return errors.New("couldn't load the firewall rules that keep builds off your network (is nftables installed?), so nothing ran")
	}
	if code, _ := buildCmd(ctx, io.Discard, b.rt(), "network", "inspect", build.Network); code != 0 {
		if code, err := b.cmd(ctx, build.NetworkArgs(b.rt(), b.c.Build.subnet())...); err != nil || code != 0 {
			return fmt.Errorf("couldn't create the %s network", build.Network)
		}
	}
	ws := b.workspace()
	if err := os.Mkdir(ws, 0o700); err != nil {
		return err
	}
	f, err := os.Open(filepath.Join(b.dir, "source.tar.gz"))
	if err != nil {
		return err
	}
	err = build.Extract(f, ws)
	f.Close()
	if err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(ws, ".cirrus-home"), 0o755); err != nil && !os.IsExist(err) {
		return err
	}
	if err := chownTree(ws, build.UID, build.UID); err != nil {
		return err
	}
	b.cache, err = prepareCache(b.req, b.c.Build.cacheMB(), b.logf)
	return err
}

func (b *builder) step(ctx context.Context, i int, s build.Step) error {
	now := time.Now()
	ss := &b.st.Steps[i]
	ss.State, ss.Started = build.Running, &now
	b.save()
	b.logf("\n── Step %d of %d: %s (%s) ──\n", i+1, len(b.req.Pipeline.Steps), s.Name, s.Image)
	if code, err := b.cmd(ctx, "pull", s.Image); err != nil || code != 0 {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return b.stepFailed(i, -1, fmt.Sprintf("Step %s: couldn't pull %s", s.Name, s.Image))
	}
	secrets, err := b.stepSecrets(i)
	defer b.dropSecrets(i)
	if err != nil {
		return b.stepFailed(i, -1, fmt.Sprintf("Step %s: couldn't hand over its secrets: %v", s.Name, err))
	}
	code, err := b.cmd(ctx, build.RunArgs(b.req, i, b.workspace(), b.cache, secrets, b.c.Build.limits())...)
	if s.Root {
		// What a root step made is root's; later steps, which aren't, get it back.
		if cerr := b.reown(); cerr != nil && err == nil && ctx.Err() == nil {
			return b.stepFailed(i, -1, fmt.Sprintf("Step %s: %v", s.Name, cerr))
		}
	}
	if ctx.Err() != nil || err != nil {
		// The runtime keeps a container going when its client is stopped.
		rm, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		buildCmd(rm, io.Discard, b.rt(), "rm", "-f", build.ContainerName(b.req.Job, i))
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return b.stepFailed(i, -1, fmt.Sprintf("Step %s: %v", s.Name, err))
	}
	if code != 0 {
		return b.stepFailed(i, code, fmt.Sprintf("Step %s failed (exit code %d)", s.Name, code))
	}
	end := time.Now()
	ss.State, ss.Finished, ss.Exit = build.Passed, &end, &code
	b.save()
	return nil
}

func (b *builder) stepFailed(i, code int, msg string) error {
	end := time.Now()
	ss := &b.st.Steps[i]
	ss.State, ss.Finished = build.Failed, &end
	if code >= 0 {
		ss.Exit = &code
	}
	b.save()
	return errors.New(msg)
}

// cleanup removes the workspace and source; the status and log stay for a
// week (pruneBuilds).
func (b *builder) cleanup() {
	os.RemoveAll(b.workspace())
	for i := range b.req.Pipeline.Steps {
		b.dropSecrets(i)
	}
	os.Remove(filepath.Join(b.dir, "source.tar.gz"))
}

// cappedLog keeps the first maxBuildLog bytes of output and says once
// that the rest was dropped.
type cappedLog struct {
	mu   sync.Mutex
	w    io.Writer
	left int
	cut  bool
}

func (l *cappedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case len(p) <= l.left:
		l.left -= len(p)
		return l.w.Write(p)
	case !l.cut:
		l.cut = true
		l.w.Write(p[:l.left])
		l.left = 0
		io.WriteString(l.w, "\n[The log is cut here at "+fmt.Sprint(maxBuildLog>>20)+" MB; the build carries on.]\n")
	}
	return len(p), nil
}
