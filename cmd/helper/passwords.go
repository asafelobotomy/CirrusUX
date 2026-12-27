package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/passwords"
	"cirrusux/internal/seal"
)

func init() {
	argChecks[helperapi.CmdPasswordsSet] = func(a []string) bool { return len(a) == 1 && helperapi.JobRe.MatchString(a[0]) }
}

// passwordsCommand is the copy of a password manager (internal/passwords),
// apart from the part that reads the passwords.
func passwordsCommand(ctx context.Context, sub string, args []string) (any, error) {
	st := passwords.Store{Dir: passwords.Dir, ToolDir: passwords.ToolDir, Now: time.Now}
	said := func(s string) helperapi.Result { return helperapi.Result{Output: []string{s}} }
	switch sub {
	case helperapi.CmdPasswordsStatus:
		s := st.Status()
		s.Running = unitRunning(ctx, passwords.Unit)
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
		box, err := seal.ForRoot(ctx)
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
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Minute)
	defer cancel()
	unseal := func() (passwords.Box, error) { return seal.ForRoot(ctx) }
	return said("ready"), st.Open(ctx, unseal, passwords.HTTPGet, passwords.RunDir)
}

// passwordsFetch reads the password manager and encrypts what it holds. It
// refuses to do so as root: the unit gives it an account of its own.
func passwordsFetch() {
	if os.Geteuid() == 0 {
		fail("passwords-fetch doesn't run as root")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 19*time.Minute)
	defer cancel()
	f := passwords.Fetcher{Tool: passwords.Store{ToolDir: passwords.ToolDir}.Tool(), Run: passwords.RunDir,
		Recipients: strings.Fields(os.Getenv("PASSWORDS_AGE_RECIPIENT")), Now: time.Now}
	if err := f.Fetch(ctx); err != nil {
		fail("%v", err)
	}
}
