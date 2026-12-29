package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"cirrusux/internal/envfile"
	"cirrusux/internal/execx"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/passwords"
)

func init() {
	argChecks[helperapi.CmdPasswordsSet] = func(a []string) bool { return len(a) == 1 && helperapi.JobRe.MatchString(a[0]) }
	argChecks[helperapi.CmdPasswordsSignin] = argChecks[helperapi.CmdPasswordsSet]
	argChecks[helperapi.CmdPasswordsChoose] = func(a []string) bool { return len(a) == 1 && passwords.ChoiceRe.MatchString(a[0]) }
}

func passwordsBox() (passwords.Box, error) { return rootBox() }

// passwordsCommand is the copy of a password manager (internal/passwords),
// apart from the part that reads the passwords.
func passwordsCommand(ctx context.Context, sub string, args []string) (any, error) {
	st := passwords.Store{Dir: passwords.Dir, ToolDir: passwords.ToolDir, Now: time.Now}
	said := func(s string) helperapi.Result { return helperapi.Result{Output: []string{s}} }
	switch sub {
	case helperapi.CmdPasswordsStatus:
		s := st.Status()
		s.Running = unitRunning(ctx, passwords.Unit)
		s.Keys = backupKeys()
		return s, nil
	case helperapi.CmdPasswordsSet:
		raw, err := readRequest(helperapi.RequestsDir, args[0])
		if err != nil {
			return nil, err
		}
		q, err := passwords.ParseRequest(raw)
		if err != nil {
			return nil, err
		}
		box, err := passwordsBox()
		if err != nil {
			return nil, err
		}
		if err := st.Set(box, q); err != nil {
			return nil, err
		}
		// The first copy also shows whether the token works. One being made
		// with the old token starts over.
		return run(ctx, "systemctl", "restart", "--no-block", passwords.Unit)
	case helperapi.CmdPasswordsOff:
		// A copy being made would put its result back.
		if _, err := run(ctx, "systemctl", "stop", passwords.Unit); err != nil {
			return nil, err
		}
		return said("the token is deleted; the copies are kept"), st.Off()
	case helperapi.CmdPasswordsNow:
		if !st.Status().On {
			return nil, errors.New("enter an access token first")
		}
		return run(ctx, "systemctl", "start", "--no-block", passwords.Unit)
	case helperapi.CmdPasswordsKeep:
		return said("done"), st.Keep(passwords.RunDir)
	case helperapi.CmdPasswordsOpen:
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Minute)
		defer cancel()
		return said("ready"), st.Open(ctx, passwordsBox, passwords.HTTPGet, passwords.RunDir)
	}
	return passwordsSignin(ctx, st, sub, args)
}

// passwordsSignin is signing in to the password manager from the panel.
func passwordsSignin(ctx context.Context, st passwords.Store, sub string, args []string) (any, error) {
	said := func(s string) helperapi.Result { return helperapi.Result{Output: []string{s}} }
	switch sub {
	case helperapi.CmdPasswordsSignin:
		raw, err := readRequest(helperapi.RequestsDir, args[0])
		if err != nil {
			return nil, err
		}
		var q passwords.Signin
		if json.Unmarshal(raw, &q) != nil {
			return nil, errors.New("the request can't be read") // never quote it
		}
		extra, err := passwords.Extra(q.Extra)
		if err != nil {
			return nil, err
		}
		if signingIn(ctx) {
			return nil, errors.New("a sign-in is going on already")
		}
		if err := st.Forget(); err != nil {
			return nil, err
		}
		if err := os.Remove(passwords.ExtraFile); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if extra != "" {
			if err := fsutil.WriteFile(passwords.ExtraFile, []byte(extra), 0o600); err != nil {
				return nil, err
			}
		}
		return run(ctx, "systemctl", "start", "--no-block", passwords.SetupUnit)
	case helperapi.CmdPasswordsProgress:
		b, err := json.Marshal(st.Progress(signingIn(ctx), passwords.SetupRunDir))
		return said(string(b)), err
	case helperapi.CmdPasswordsChoose:
		return said("chosen"), st.Choose(args[0], passwords.SetupRunDir)
	case helperapi.CmdPasswordsCancel:
		// It signs out first, which can take longer than the panel waits.
		return run(ctx, "systemctl", "stop", "--no-block", passwords.SetupUnit)
	case helperapi.CmdPasswordsConnected:
		_ = os.Remove(passwords.ExtraFile)
		ok, err := st.Connected(passwordsBox, passwords.SetupRunDir)
		if err != nil || !ok {
			return said("no new token"), err
		}
		return run(ctx, "systemctl", "restart", "--no-block", passwords.Unit)
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Minute)
	defer cancel()
	return said("ready"), st.Prepare(ctx, passwords.HTTPGet, passwords.ExtraFile, passwords.SetupRunDir)
}

// signingIn also counts the end, when the token is being sealed.
func signingIn(ctx context.Context) bool {
	out, _ := execx.Run(ctx, execx.Options{}, "systemctl", "show", "-P", "ActiveState", passwords.SetupUnit)
	s := strings.TrimSpace(string(out))
	return s != "" && s != "inactive" && s != "failed"
}

// backupConfig is where the backup module keeps its settings.
var backupConfig = "/etc/cirrusux/backup.env"

// backupKeys are the public keys backups are encrypted to.
func backupKeys() []string {
	b, err := os.ReadFile(backupConfig)
	if err != nil {
		return nil
	}
	return strings.Fields(envfile.Map(string(b))["BACKUP_AGE_RECIPIENT"])
}

// passwordsReader is the part that reaches the password manager: a copy, or
// a sign-in. It refuses to run as root: the unit gives it an account of its
// own. When the unit is stopped it still signs out.
func passwordsReader(sub string) {
	if os.Geteuid() == 0 {
		fail("%s doesn't run as root", sub)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer stop()
	f := passwords.Fetcher{Tool: passwords.Store{ToolDir: passwords.ToolDir}.Tool(), Run: passwords.RunDir,
		Recipients: strings.Fields(os.Getenv("PASSWORDS_AGE_RECIPIENT")), Now: time.Now}
	do := f.Fetch
	if sub == helperapi.CmdPasswordsConnect {
		f.Run, do = passwords.SetupRunDir, f.Connect
	}
	ctx, cancel := context.WithTimeout(ctx, 24*time.Minute)
	defer cancel()
	if err := do(ctx); err != nil {
		if sub == helperapi.CmdPasswordsConnect {
			// The unit's last step files how the sign-in ended, and the panel
			// shows it. Cancelled or failed, the unit needn't stay listed as
			// failed as well.
			fmt.Fprintf(os.Stderr, "cirrusux-helper: the sign-in ended: %v\n", err)
			return
		}
		fail("%v", err)
	}
}
