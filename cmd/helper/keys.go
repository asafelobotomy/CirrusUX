package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/appjob"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/seal"
)

// Root's side of the keys that lock stored secrets (docs/SECRETS.md). Only
// setup, the backup and an app's unit call these; no sudoers rule names
// them, so neither the panel nor the agent can.

// rootBox is the box of root's own part. Opening the key can mean asking
// the security chip, so it is done once, and only when a secret is needed.
var rootBox = sync.OnceValues(func() (*seal.Box, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return seal.ForRoot(ctx)
})

// keysOps are the subcommands of `cirrusux-helper keys`, with their
// arguments.
var keysOps = map[string]string{
	"where":   "PART",
	"make":    "PART",
	"as-file": "PART",
	"plain":   "FILE",
	"lock":    "PART FILE",
	"seal":    "PART NAME",
	"open":    "PART NAME",
	"export":  "FOLDER",
	"import":  "FOLDER",
}

var boxNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}(\.[a-z][a-z0-9-]{0,63})?$`)

func init() {
	argChecks[helperapi.CmdKeys] = func(a []string) bool {
		if len(a) == 0 {
			return false
		}
		args, ok := keysOps[a[0]]
		return ok && len(a)-1 == len(strings.Fields(args))
	}
	argChecks[helperapi.CmdAppEnv] = func(a []string) bool { return len(a) == 1 && boxNameRe.MatchString(a[0]) }
}

// appEnvFile hands a container's secrets to its Podman unit, which runs
// this just before it starts.
func appEnvFile(c conf, box string) (helperapi.Result, error) {
	env, err := appEnv(c)
	if err != nil {
		return helperapi.Result{}, err
	}
	return helperapi.Result{Output: []string{}}, env.WriteUnitEnv(podmanUnits, appjob.RunDir, box)
}

// keysCommand runs one of keysOps and prints plain text, for setup's shell
// code.
func keysCommand(a []string) {
	if err := keysOp(context.Background(), a); err != nil {
		fail("keys: %v", err)
	}
}

func keysOp(ctx context.Context, a []string) error {
	// Setup's own tests work on a folder instead of /.
	keys := seal.OpenKeys(os.Getenv("CIRRUS_KEYS_ROOT"))
	arg := func(i int) string {
		if i < len(a) {
			return a[i]
		}
		return ""
	}
	switch op := a[0]; op {
	case "where":
		if path, by := keys.Find(arg(1)); path != "" {
			fmt.Println(by, filepath.Join(seal.Dir, filepath.Base(path)))
		}
		return nil
	case "make":
		_, err := keys.Box(ctx, arg(1))
		return err
	case "as-file":
		return keys.AsFile(ctx, arg(1))
	case "plain":
		names, err := seal.EnvPlain(arg(1))
		if len(names) > 0 {
			fmt.Println(strings.Join(names, " "))
		}
		return err
	case "lock", "seal", "open":
		return keysText(ctx, keys, op, arg(1), arg(2))
	case "export":
		return keys.Export(ctx, arg(1))
	case "import":
		parts, err := keys.Import(ctx, arg(1))
		if err == nil {
			fmt.Println(strings.Join(parts, " "))
		}
		return err
	}
	return fmt.Errorf("there's no command %q", a[0])
}

func keysText(ctx context.Context, keys *seal.Keys, op, part, what string) error {
	box, err := keys.Box(ctx, part)
	if err != nil {
		return err
	}
	if op == "lock" {
		// The dated copies setup kept hold the same secrets.
		for _, f := range append([]string{what}, seal.EnvCopies(what)...) {
			if _, err := box.LockEnv(f); err != nil {
				return err
			}
		}
		return nil
	}
	in, err := io.ReadAll(io.LimitReader(os.Stdin, 64<<10))
	if err != nil {
		return err
	}
	text := strings.TrimSuffix(string(in), "\n")
	if op == "seal" {
		text, err = box.Seal(what, text)
	} else {
		text, err = box.Open(what, text)
	}
	if err == nil {
		fmt.Println(text)
	}
	return err
}
