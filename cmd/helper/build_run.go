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
	if req.Secrets, err = takeSecrets(job); err != nil {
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
	b := &builder{c: c, req: req, dir: dir, log: masked, hide: masked.Hide}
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
		if low := b.readReports(err != nil); low != "" && err == nil && ctx.Err() == nil {
			err = errors.New(low)
		}
	}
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
	masked.Flush()
	b.cleanup() // first: on a full disk it makes the room the result needs
	sweepContainers(b.rt(), job)
	saveResult(b.dir, b.st)
	return helperapi.Result{Output: []string{"build " + job + ": " + b.st.State}}, nil
}

type builder struct {
	c   conf
	req build.Request
	dir string
	log io.Writer // the build's log, with secrets hidden
	st  build.Status
	// hide takes the build's secrets out of text that isn't its log.
	hide func(string) string
	// cache is the host folder mounted at /cache, if the pipeline has one.
	cache string
	// appArmor is the profile the steps run with; "" is the runtime's own.
	appArmor string
}

func (b *builder) save()                        { saveBuildStatus(b.dir, b.st) }
func (b *builder) logf(format string, a ...any) { fmt.Fprintf(b.log, format, a...) }

// workspace is under a folder only root can enter: the build owns what is
// in it, and a root step can leave a set-user-ID program there, which no
// account on this machine may ever get to run.
func (b *builder) workspace() string { return filepath.Join(b.closed(), "workspace") }
func (b *builder) closed() string    { return filepath.Join(b.dir, "closed") }

func (b *builder) rt() string { return b.c.ContainerRuntime }
func (b *builder) cmd(ctx context.Context, args ...string) (int, error) {
	return buildCmd(ctx, b.log, b.rt(), args...)
}

func (b *builder) secretsDir(i int) string {
	return filepath.Join(buildSecretsDir, b.req.Job+"-"+strconv.Itoa(i+1))
}

func (b *builder) dropSecrets(i int) {
	_ = os.Chmod(b.secretsDir(i), 0o700)
	_ = os.RemoveAll(b.secretsDir(i))
}

// stepSecrets writes the secrets step i names as files only the build
// user can read, in a folder in memory that the step mounts read-only; ""
// when the step names none. The folder goes when the step ends. Values are never on a command line or in root's environment.
func (b *builder) stepSecrets(i int) (string, error) {
	names := b.req.Pipeline.Steps[i].Secrets
	if len(names) == 0 {
		return "", nil
	}
	dir := b.secretsDir(i)
	b.dropSecrets(i)
	if err := os.MkdirAll(dir, 0o700); err != nil {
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
// are there only until the build starts.
func takeSecrets(job string) (map[string]string, error) {
	p := secretsFile(job)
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
	b.loadProfile(ctx)
	// After a step fails, only steps marked always: still run; a step
	// marked allow_failure: fails by itself. The other steps of the same
	// matrix run too, so one build says which variants fail.
	var failed error
	group := ""
	for i, s := range b.req.Pipeline.Steps {
		if failed != nil && !s.Always && (s.Group == "" || s.Group != group) {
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
			failed, group = err, s.Group
		}
	}
	return failed
}

// network makes the builds' network if it isn't there. One build does so
// at a time: of two that start together on a new server, the second would
// find the name taken by the first.
func (b *builder) network(ctx context.Context) error {
	if err := os.MkdirAll(buildLocksDir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(buildLocksDir, "network"), os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer f.Close() // and with it the lock
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	if code, _ := buildCmd(ctx, io.Discard, b.rt(), "network", "inspect", build.Network); code == 0 {
		return nil
	}
	if code, err := b.cmd(ctx, build.NetworkArgs(b.rt(), b.c.Build.subnet())...); err != nil || code != 0 {
		return fmt.Errorf("couldn't create the %s network", build.Network)
	}
	return nil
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
	if err := b.network(ctx); err != nil {
		return err
	}
	ws := b.workspace()
	if err := os.Mkdir(b.closed(), 0o700); err != nil {
		return err
	}
	// Open to a step's other accounts, such as the one a root step makes to
	// run makepkg. On this machine the folder around it stays closed.
	if err := os.Mkdir(ws, 0o755); err != nil {
		return err
	}
	if err := os.Chmod(ws, 0o755); err != nil { // whatever the umask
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

// cleanup removes the workspace and source; the status and log stay for a
// week (pruneBuilds).
func (b *builder) cleanup() {
	os.RemoveAll(b.closed())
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
