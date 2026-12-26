package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"syscall"
	"time"

	"cirrusux/internal/appjob"
	"cirrusux/internal/execx"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/hostsetup"
)

// The panel's setup: how this machine is set up, and changing a few of its
// settings through cirrusux-setup, the command the owner would type. What
// may change is a closed set (internal/hostsetup). Switching a page on, or
// signing in to Tailscale, also needs the setup window that root opened.

// Where the settings and the window are, and the lock that keeps two setup
// jobs apart; tests replace them.
var (
	hostConfig  = hostsetup.ConfigFile
	setupWindow = hostsetup.WindowFile
	setupLock   = "/run/cirrusux-setup.lock"
)

// setupArgs: a job, and settings that unpack and pass every check.
func setupArgs(a []string) bool {
	if len(a) != 2 || !helperapi.JobRe.MatchString(a[0]) {
		return false
	}
	_, err := hostsetup.Decode(a[1])
	return err == nil
}

func setupCommand(ctx context.Context, sub string, args []string) (any, error) {
	switch sub {
	case helperapi.CmdSetupStatus:
		return setupStatus()
	case helperapi.CmdSetupApply:
		return setupApply(ctx, args[0], args[1])
	case helperapi.CmdSetupRun:
		return setupRun(args[0], args[1])
	case helperapi.CmdTailscaleSignin:
		return tailscaleSignin(ctx, args[0])
	default:
		return tailscaleRun(args[0])
	}
}

// setupStatus reads host.env and the window. Both must be root's own.
func setupStatus() (hostsetup.Status, error) {
	f, err := os.Open(hostConfig)
	if os.IsNotExist(err) {
		return hostsetup.Status{Pages: []string{}}, nil
	}
	if err != nil {
		return hostsetup.Status{}, err
	}
	defer f.Close()
	if err := ownerCheck(f); err != nil {
		return hostsetup.Status{}, err
	}
	b, err := os.ReadFile(hostConfig)
	if err != nil {
		return hostsetup.Status{}, err
	}
	return hostsetup.ParseStatus(string(b), openWindow()), nil
}

// openWindow is until when the setup window is open, nil when it's closed.
func openWindow() *time.Time {
	f, err := os.Open(setupWindow)
	if err != nil {
		return nil
	}
	defer f.Close()
	if ownerCheck(f) != nil {
		return nil
	}
	return hostsetup.ReadWindow(setupWindow, time.Now())
}

// setupApply checks the settings against this machine and starts the job
// that makes them: applying can restart the agent, or the gateway, so it
// has to outlive whoever asked.
func setupApply(ctx context.Context, job, word string) (helperapi.Result, error) {
	q, err := checkSetup(word)
	if err != nil {
		return helperapi.Result{}, err
	}
	if len(q.Assignments()) == 0 && !q.Finish {
		return helperapi.Result{}, errors.New("nothing to change")
	}
	return startSetup(ctx, job, "setup", "CirrusUX settings", 30*time.Minute, helperapi.CmdSetupRun, job, word)
}

func checkSetup(word string) (hostsetup.Settings, error) {
	q, err := hostsetup.Decode(word)
	if err != nil {
		return q, err
	}
	st, err := setupStatus()
	if err != nil {
		return q, err
	}
	return q, st.Allows(q, time.Now())
}

// startSetup queues a setup job's status and launches it.
func startSetup(ctx context.Context, job, action, name string, limit time.Duration, args ...string) (helperapi.Result, error) {
	if _, err := os.Stat(setupLink); err != nil {
		return helperapi.Result{}, errors.New("there is no " + setupLink + " here: CirrusUX's settings are changed by hand")
	}
	_ = os.MkdirAll(helperapi.JobsDir, 0o755)
	saveStatus(appjob.Status{Job: job, Action: action, App: "cirrusux", Name: name, State: "running", Step: "Starting", Started: time.Now()})
	unit, err := launchJob(ctx, job, []string{"RuntimeMaxSec=" + limit.String()}, args...)
	if err != nil {
		return helperapi.Result{}, err
	}
	return helperapi.Result{Output: []string{name + ": started as " + unit}}, nil
}

// oneSetup holds the setup lock until release is called. A second job
// fails at once instead of changing host.env under the first.
func oneSetup() (release func(), err error) {
	f, err := os.OpenFile(setupLock, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil, errors.New("another setup job is still running")
	}
	return func() { f.Close() }, nil
}

// setupRun is the job itself. The settings are checked again: the machine
// may have changed since the job was started.
func setupRun(job, word string) (helperapi.Result, error) {
	st := appjob.Status{Job: job, Action: "setup", App: "cirrusux", Name: "CirrusUX settings", State: "running", Step: "Applying the settings", Started: time.Now()}
	saveStatus(st)
	var out []byte
	q, err := checkSetup(word)
	if err == nil {
		var release func()
		if release, err = oneSetup(); err == nil {
			defer release()
			ctx, cancel := context.WithTimeout(context.Background(), 28*time.Minute)
			defer cancel()
			out, err = execx.Run(ctx, execx.Options{Combined: true, MaxOutput: 1 << 20}, setupLink, settingsArgs(q)...)
		}
	}
	return finishSetup(st, "The settings are in place", out, err)
}

// settingsArgs is cirrusux-setup's command line for the settings.
func settingsArgs(q hostsetup.Settings) []string {
	args := []string{"settings"}
	if q.Finish {
		args = append(args, "--finish")
	}
	return append(args, q.Assignments()...)
}

// finishSetup writes how a setup job ended: its last line is why it failed.
func finishSetup(st appjob.Status, done string, out []byte, err error) (helperapi.Result, error) {
	now := time.Now()
	st.Finished, st.Detail = &now, ""
	st.State, st.Step = "done", done
	if err != nil {
		st.State, st.Step, st.Error = "failed", "Stopped", err.Error()
		if l := lastLines(string(out), 1); len(l) == 1 {
			st.Error = strings.TrimPrefix(l[0], "cirrusux-setup: ")
		}
	}
	saveStatus(st)
	return helperapi.Result{Output: []string{st.Step}}, err
}

// loginURLRe is a link Tailscale's own client gives to sign in with. Only
// plain characters: it is shown as a link and drawn as a QR code.
var loginURLRe = regexp.MustCompile(`^https://[A-Za-z0-9.-]{1,200}(:[0-9]{1,5})?/[A-Za-z0-9/_.-]{1,200}$`)

// tailscaleState is what setup needs of `tailscale status --json`.
type tailscaleState struct {
	BackendState string
	AuthURL      string
	Self         *struct{ DNSName string }
	User         map[string]struct{ LoginName string }
}

func readTailscale(ctx context.Context) (st tailscaleState) {
	out, err := execx.Run(ctx, execx.Options{Timeout: 10 * time.Second}, "tailscale", "status", "--json", "--peers=false")
	if err == nil {
		_ = json.Unmarshal(out, &st)
	}
	return st
}

// tailscaleSignin starts signing this machine in to Tailscale: a new way in
// to the panel, so only while the setup window is open.
func tailscaleSignin(ctx context.Context, job string) (helperapi.Result, error) {
	if openWindow() == nil {
		return helperapi.Result{}, errors.New("signing in to Tailscale from the panel needs your go-ahead on this machine: " + hostsetup.ReopenCommand)
	}
	return startSetup(ctx, job, "tailscale", "Tailscale sign-in", 25*time.Minute, helperapi.CmdTailscaleRun, job)
}

// tailscaleRun is the job: `cirrusux-setup tailscale` installs Tailscale if
// it's missing, waits for someone to open the link, and publishes the panel
// on the tailnet. Meanwhile the link is kept in the job's detail.
func tailscaleRun(job string) (helperapi.Result, error) {
	st := appjob.Status{Job: job, Action: "tailscale", App: "cirrusux", Name: "Tailscale sign-in", State: "running", Step: "Getting Tailscale ready", Started: time.Now()}
	saveStatus(st)
	release, err := oneSetup()
	if err != nil {
		return finishSetup(st, "", nil, err)
	}
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 24*time.Minute)
	defer cancel()

	var out []byte
	ended := make(chan error, 1)
	go func() {
		var err error
		out, err = execx.Run(ctx, execx.Options{Combined: true, MaxOutput: 1 << 20}, setupLink, "tailscale")
		ended <- err
	}()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case err := <-ended:
			done := "Signed in"
			if s := readTailscale(context.Background()); s.Self != nil {
				if name := strings.TrimSuffix(s.Self.DNSName, "."); name != "" {
					done = "Signed in as " + name
				}
			}
			return finishSetup(st, done, out, err)
		case <-tick.C:
			step, detail := signinStep(readTailscale(ctx))
			if step != "" && (step != st.Step || detail != st.Detail) {
				st.Step, st.Detail = step, detail
				saveStatus(st)
			}
		}
	}
}

// signinStep is what the job shows for a state: the link, once there is one.
func signinStep(s tailscaleState) (step, detail string) {
	switch {
	case s.BackendState == "Running":
		return "Publishing the panel on your tailnet", ""
	case loginURLRe.MatchString(s.AuthURL):
		return "Waiting for you to sign in", s.AuthURL
	}
	return "", ""
}
