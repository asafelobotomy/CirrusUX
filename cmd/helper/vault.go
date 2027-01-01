package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cirrusux/internal/envfile"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/offsite"
	"cirrusux/internal/passwords"
	"cirrusux/internal/seal"
	"cirrusux/internal/store"
)

// Root's part of the CirrusUX Vault (docs/SECRETS.md): which secrets it
// keeps, the one time an app's password is shown, and keeping apps' secrets
// out of the logs the panel shows.

const settingsDir = "/etc/cirrusux"

func init() {
	argChecks[helperapi.CmdVaultShow] = func(a []string) bool { return len(a) == 1 && store.ValidName(a[0]) }
	argChecks[helperapi.CmdVaultMask] = func(a []string) bool { return len(a) == 1 && containerRe.MatchString(a[0]) }
}

func vaultCommand(c conf, sub string, args []string) (any, error) {
	if sub == helperapi.CmdVaultList {
		return vaultList(c, settingsDir)
	}
	if sub == helperapi.CmdVaultMask && !hasSecrets(args[0]) {
		_, err := io.Copy(os.Stdout, os.Stdin) // not an app's, or an app without any
		return nil, err
	}
	env, err := appEnv(c)
	if err != nil {
		return nil, err
	}
	if sub == helperapi.CmdVaultMask {
		text, err := env.MaskSecrets(args[0], os.Stdin)
		if err != nil {
			return nil, err
		}
		_, err = io.WriteString(os.Stdout, text)
		return nil, err
	}
	user, password, err := env.ShowLogin(args[0])
	return helperapi.Result{Output: []string{user, password}}, err
}

// journal is the end of a unit's journal. An app's unit has what the app
// printed, so the app's secrets are taken out.
func journal(ctx context.Context, c conf, unit string) (helperapi.Lines, error) {
	l, err := command(ctx, "journalctl", "-u", unit, "-n", "1000", "-o", "short-iso", "--no-pager")
	box := strings.TrimSuffix(strings.TrimPrefix(unit, "cirrusux-"), ".service")
	// Only an app has secrets to take out: CirrusUX's own units are shown
	// also when the apps' settings are at fault.
	if err != nil || c.AppsDir == "" || !hasSecrets(box) {
		return l, err
	}
	env, err := appEnv(c)
	if err != nil {
		return helperapi.Lines{}, err
	}
	l.Lines, err = env.MaskLines(box, l.Lines)
	return l, err
}

// hasSecrets reports whether secrets are kept for a container's app. An
// install has them before it has a record, and its log is shown by then.
func hasSecrets(container string) bool {
	id, _, _ := strings.Cut(container, ".")
	_, err := os.Stat(filepath.Join(appSecretsDir, id+".json"))
	return !errors.Is(err, fs.ErrNotExist)
}

// vaultList is every secret root's side keeps, without opening one.
func vaultList(c conf, settings string) ([]helperapi.VaultSecret, error) {
	out := []helperapi.VaultSecret{}
	if c.AppsDir != "" {
		env, err := appEnv(c)
		if err != nil {
			return nil, err
		}
		apps, err := env.VaultSecrets()
		if err != nil {
			return nil, err
		}
		out = append(out, apps...)
		images, err := env.SignIns.List()
		if err != nil {
			return nil, err
		}
		for _, r := range images {
			out = append(out, helperapi.VaultSecret{Kind: helperapi.VaultRegistry, Name: "token", For: r.Image, User: r.User, Made: &r.Added})
		}
	}
	where := ""
	if s := (offsite.Store{Dir: offsite.Dir}).Settings(); s != nil {
		where = s.Where()
	}
	for _, f := range []struct{ path, kind, name, use string }{
		{filepath.Join(offsite.Dir, offsite.KeyFile), helperapi.VaultCopy, "ssh-key", where},
		{filepath.Join(offsite.Dir, offsite.SecretFile), helperapi.VaultCopy, "bucket-key", where},
		{filepath.Join(passwords.Dir, passwords.TokenFile), helperapi.VaultProton, "token", ""},
	} {
		at, err := changed(f.path)
		if err != nil {
			return nil, err
		}
		if at != nil {
			out = append(out, helperapi.VaultSecret{Kind: f.kind, Name: f.name, For: f.use, Made: at})
		}
	}
	for _, f := range []string{"agent.env", "router.env"} {
		list, err := vaultSettings(filepath.Join(settings, f))
		if err != nil {
			return nil, err
		}
		out = append(out, list...)
	}
	return out, nil
}

func changed(path string) (*time.Time, error) {
	fi, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	at := fi.ModTime()
	return &at, nil
}

// vaultSettings are the secrets in a settings file. gateway.env isn't read
// here: the gateway may be another machine, and says what it has itself.
func vaultSettings(path string) ([]helperapi.VaultSecret, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("settings: %w", err)
	}
	set := envfile.Map(string(raw))
	var out []helperapi.VaultSecret
	for _, n := range append([]string{"ROUTER_PASSWORD", "ROUTER_PROXY"}, seal.EnvNames...) {
		open := seal.SecretSetting(n, set[n])
		if open || seal.Sealed(set[n]) {
			out = append(out, helperapi.VaultSecret{Kind: helperapi.VaultSetting, Name: n, For: filepath.Base(path), Open: open})
		}
	}
	return out, nil
}
