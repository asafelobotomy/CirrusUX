package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"cirrusux/internal/appjob"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/regauth"
)

// Sign-ins for private images (internal/regauth). Root adds them at a
// terminal: the panel can use one, but never see its token, add one or
// point it at another registry.

func init() {
	argChecks[helperapi.CmdRegistry] = func(a []string) bool {
		return len(a) == 3 && a[0] == "add" || len(a) == 1 && a[0] == "list" || len(a) == 2 && a[0] == "remove"
	}
	argChecks[helperapi.CmdImageLook] = func(a []string) bool { return len(a) == 1 && helperapi.JobRe.MatchString(a[0]) }
}

func signIns() *regauth.Store {
	return &regauth.Store{File: regauth.File, RunDir: appjob.RunDir, Box: rootBox, Now: time.Now}
}

// imageLook answers a request about a private image.
func imageLook(ctx context.Context, job string) (helperapi.Result, error) {
	b, err := readRequest(helperapi.RequestsDir, job)
	if err != nil {
		return helperapi.Result{}, err
	}
	var q helperapi.ImageLook
	if err := json.Unmarshal(b, &q); err != nil {
		return helperapi.Result{}, fmt.Errorf("request: %v", err)
	}
	latest, digest, err := signIns().Look(ctx, q)
	if err != nil || latest == "" {
		return helperapi.Result{Output: []string{}}, err
	}
	return helperapi.Result{Output: []string{latest, digest}}, nil
}

// registryCommand is `cirrusux-helper registry`, in plain text.
func registryCommand(a []string) {
	if err := registryOp(signIns(), a, os.Stdin, os.Stdout); err != nil {
		fail("registry: %v", err)
	}
}

func registryOp(s *regauth.Store, a []string, in *os.File, out io.Writer) error {
	switch a[0] {
	case "list":
		all, err := s.List()
		if err == nil && len(all) == 0 {
			fmt.Fprintln(out, "No sign-ins. Add one: sudo cirrusux-helper registry add ghcr.io/owner/app USER")
		}
		for _, r := range all {
			fmt.Fprintf(out, "%s  as %s, added %s", r.Image, r.User, r.Added.Format("2 Jan 2006"))
			if r.Problem != "" {
				fmt.Fprintf(out, " (%s)", r.Problem)
			}
			fmt.Fprintln(out)
		}
		return err
	case "remove":
		if err := s.Remove(a[1]); err != nil {
			return err
		}
		fmt.Fprintf(out, "Removed the sign-in for %s. Its token still works elsewhere: withdraw it at the registry if you don't need it.\n", a[1])
		return nil
	}
	token, err := askToken(in)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := s.Add(ctx, a[1], a[2], token); err != nil {
		return err
	}
	fmt.Fprintf(out, "The registry took it. This server now uses it for %s. The panel shows it in a few minutes.\n", strings.TrimSuffix(a[1], "/"))
	return nil
}

// askToken reads one line, without showing it when somebody types it. It is
// never an argument, which others on the server could read.
func askToken(in *os.File) (string, error) {
	if st, err := in.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
		stty := func(arg string) error {
			cmd := exec.Command("stty", arg)
			cmd.Stdin = in
			return cmd.Run()
		}
		fmt.Fprint(os.Stderr, "Token (it needs to read packages, nothing more): ")
		if err := stty("-echo"); err != nil {
			return "", fmt.Errorf("the terminal can't hide what you type: %v", err)
		}
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
		go func() {
			if _, ok := <-stop; ok {
				_ = stty("echo")
				os.Exit(1)
			}
		}()
		defer func() {
			signal.Stop(stop)
			_ = stty("echo")
			fmt.Fprintln(os.Stderr)
		}()
	}
	line, err := bufio.NewReader(io.LimitReader(in, 16<<10)).ReadString('\n')
	if line = strings.TrimSpace(line); line != "" {
		return line, nil
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return "", errors.New("no token")
}
