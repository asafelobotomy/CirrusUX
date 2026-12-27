package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/appjob"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/offsite"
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
	"where":       "PART",
	"make":        "PART",
	"as-file":     "PART",
	"plain":       "FILE",
	"lock":        "PART FILE",
	"unlock":      "PART FILE",
	"seal":        "PART NAME",
	"open":        "PART NAME",
	"plain-data":  "",
	"lock-data":   "",
	"unlock-data": "FOLDER",
	"export":      "FOLDER",
	"import":      "FOLDER",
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
func keysCommand(c conf, confErr error, a []string) {
	if err := keysOp(context.Background(), c, confErr, a); err != nil {
		fail("keys: %v", err)
	}
}

// keysOp does it. confErr is what reading root's config
// said: only the commands about apps need it.
func keysOp(ctx context.Context, c conf, confErr error, a []string) error {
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
	case "lock", "unlock", "seal", "open":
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
	if confErr != nil {
		return confErr
	}
	return keysData(ctx, c, keys, a[0], arg(1))
}

func keysText(ctx context.Context, keys *seal.Keys, op, part, what string) error {
	box, err := keys.Box(ctx, part)
	if err != nil {
		return err
	}
	switch op {
	case "lock":
		// The dated copies setup kept hold the same secrets.
		for _, f := range append([]string{what}, seal.EnvCopies(what)...) {
			if _, err := box.LockEnv(f); err != nil {
				return err
			}
		}
		return nil
	case "unlock":
		_, err := box.UnlockFile(what, func(s string) string { return s })
		return err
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

// keysData locks what root's side stored in the open before 0.17, or
// writes it back for such a release.
func keysData(ctx context.Context, c conf, keys *seal.Keys, op, gatewayData string) error {
	copies := offsite.Store{Dir: offsite.Dir, Run: offsite.RunTool, Now: time.Now, Box: rootBox}
	units := ""
	if c.ContainerRuntime == "podman" {
		units = podmanUnits
	}
	apps := func(open bool) error {
		if c.AppsDir == "" {
			return nil
		}
		env, err := appEnv(c)
		if err != nil {
			return err
		}
		changed, err := env.Relock(units, open)
		if units != "" && len(changed) > 0 {
			_, rerr := run(ctx, "systemctl", "daemon-reload")
			err = errors.Join(err, rerr)
		}
		return err
	}
	switch op {
	case "plain-data":
		files, _ := filepath.Glob(filepath.Join(appSecretsDir, "*.json"))
		for _, f := range files {
			// An app's file is locked last, once everything else of it is.
			if b, err := os.ReadFile(f); err == nil && c.AppsDir != "" && !strings.Contains(string(b), `"sealed:1:`) && len(b) > 4 {
				fmt.Println(f)
			}
		}
		for _, f := range copies.Plain() {
			fmt.Println(f)
		}
		return nil
	case "lock-data":
		return errors.Join(apps(false), copies.Lock())
	case "unlock-data":
		errs := []error{apps(true), copies.Unlock()}
		if gatewayData != "-" {
			box, err := keys.Box(ctx, seal.Gateway)
			if err == nil {
				err = unlockGateway(box, gatewayData)
			}
			errs = append(errs, err)
		}
		return errors.Join(errs...)
	}
	return fmt.Errorf("unknown command %q", op)
}

// unlockGateway writes the gateway's secrets back as releases before 0.17
// stored them: the files in its folder, and the two keys it has folders
// for. What only newer releases know (aur/) stays locked.
func unlockGateway(box *seal.Box, dir string) error {
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	more, _ := filepath.Glob(filepath.Join(dir, "local-tls", "*"))
	terminal, _ := filepath.Glob(filepath.Join(dir, "terminal", "*"))
	var errs []error
	for _, f := range append(append(files, more...), terminal...) {
		fi, err := os.Lstat(f)
		if err != nil || !fi.Mode().IsRegular() || fi.Size() > 16<<20 {
			continue
		}
		plain := func(s string) string { return s }
		if filepath.Ext(f) == ".json" {
			plain = func(s string) string {
				b, _ := json.Marshal(s)
				return string(b[1 : len(b)-1])
			}
		}
		if _, err := box.UnlockFile(f, plain); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, fmt.Errorf("%s: %w", f, err))
		}
	}
	return errors.Join(errs...)
}
