package appjob

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/helperapi"
)

// The password the owner signs in to an app with (login in its definition)
// is made here like any secret, and shown to them once: ShowLogin gives it
// out a single time and writes that down first. After that nobody reads it
// back; the owner can have a new one made, which is shown once again. Each
// install makes a new one, since an old one was shown already.

// ErrShown: the password was shown before.
var ErrShown = errors.New("this password was shown already, and is shown only once. Make a new one if you don't have it")

// loginOf is an installed app's definition, if the owner signs in to it
// with a password made here.
func (e *Env) loginOf(id string) (catalogue.App, Record, error) {
	rec, err := e.record(id)
	if err != nil {
		return catalogue.App{}, rec, fmt.Errorf("%s isn't installed from CirrusStore", id)
	}
	app, err := e.installedApp(rec)
	if err != nil {
		return app, rec, err
	}
	if app.Login == nil {
		return app, rec, fmt.Errorf("CirrusUX made no password for signing in to %s", rec.Name)
	}
	return app, rec, nil
}

// ShowLogin is the name and password to sign in to an app with, once.
func (e *Env) ShowLogin(id string) (user, password string, err error) {
	unlock, err := e.tryLockApp(id)
	if err != nil {
		return "", "", err
	}
	defer unlock()
	app, _, err := e.loginOf(id)
	if err != nil {
		return "", "", err
	}
	have, err := e.readSecrets(id)
	if err != nil {
		return "", "", err
	}
	k := have[app.Login.Secret]
	if k.Value == "" {
		return "", "", fmt.Errorf("%s has no password yet: make a new one", app.Name)
	}
	if k.Shown != nil {
		return "", "", ErrShown
	}
	if k.Unset {
		return "", "", fmt.Errorf("%s's password was being changed and that didn't finish, so it isn't known which one it uses. Make a new one", app.Name)
	}
	// First written down, then given out: were it the other way around, a
	// full disk would let it be shown again and again.
	now := e.Now()
	k.Shown = &now
	have[app.Login.Secret] = k
	if err := e.saveSecrets(id, have); err != nil {
		return "", "", err
	}
	return app.Login.User, k.Value, nil
}

// tryLockApp is lockApp without waiting: a job of the app may take hours.
func (e *Env) tryLockApp(id string) (unlock func(), err error) {
	if err := os.MkdirAll(e.StatusDir, 0o755); err != nil {
		return nil, err
	}
	if unlock, err = e.lockSoon(context.Background(), id, 0); err != nil {
		return nil, errors.New("the app is being changed: wait for that to finish")
	}
	return unlock, nil
}

// forgetLogin drops the password of an earlier install.
func (e *Env) forgetLogin(app catalogue.App) error {
	if app.Login == nil {
		return nil
	}
	have, err := e.readSecrets(app.ID)
	if err != nil {
		return err
	}
	if _, ok := have[app.Login.Secret]; !ok {
		return nil
	}
	delete(have, app.Login.Secret)
	return e.saveSecrets(app.ID, have)
}

// newPassword gives an app another password for its owner to sign in with,
// and restarts it. If it doesn't answer, the old one comes back.
func (e *Env) newPassword(ctx context.Context, st *Status, id string) error {
	app, rec, err := e.loginOf(id)
	if err != nil {
		return err
	}
	app = app.WithPin(rec.Tag, rec.Digest)
	oldPlan, err := e.plan(app, rec.Options, true)
	if err != nil {
		return err
	}
	before, err := e.readSecrets(id)
	if err != nil {
		return err
	}
	// The new one is kept as unset until the app answers with it: were the
	// job cut short here, the app would still be on the old one.
	value, err := randomText(app.SecretLength(app.Login.Secret))
	if err != nil {
		return err
	}
	next := maps.Clone(before)
	next[app.Login.Secret] = kept{Value: value, Made: e.Now(), Unset: true}
	if err := e.saveSecrets(id, next); err != nil {
		return err
	}
	appDir := filepath.Join(e.Host.AppsDir, id)
	newPlan, err := e.plan(app, rec.Options, true)
	if err == nil {
		e.step(st, "Restarting "+app.Name+" with a new password", "")
		err = e.up(ctx, newPlan, appDir)
	}
	if err == nil {
		if url := e.healthURL(app, newPlan); url != "" {
			e.step(st, "Waiting for "+app.Name+" to answer", url)
			err = e.waitHealthy(ctx, url)
		}
	}
	if err == nil {
		return e.settle(id)
	}
	e.step(st, app.Name+" didn't start with the new password: going back", err.Error())
	rerr := e.saveSecrets(id, before)
	if rerr == nil {
		rerr = e.up(context.WithoutCancel(ctx), oldPlan, appDir)
	}
	if rerr != nil {
		return fmt.Errorf("the new password failed (%v), and so did going back: %v", err, rerr)
	}
	return fmt.Errorf("the new password failed (%v); %s is back on its old one", err, app.Name)
}

// settle notes that the app runs with the secrets kept for it.
func (e *Env) settle(id string) error {
	have, err := e.readSecrets(id)
	if err != nil {
		return err
	}
	changed := false
	for n, k := range have {
		if k.Unset {
			k.Unset, changed = false, true
			have[n] = k
		}
	}
	if !changed {
		return nil
	}
	return e.saveSecrets(id, have)
}

// ForgetSecrets deletes what is kept for an app that isn't installed. Its
// archived folder and its backups can't be run with another install then,
// where they hold a database with its own password.
func (e *Env) ForgetSecrets(id string) error {
	unlock, err := e.tryLockApp(id)
	if err != nil {
		return err
	}
	defer unlock()
	if e.installed(id) {
		return fmt.Errorf("%s is installed and uses its secrets. Remove it first", id)
	}
	if err := os.Remove(e.secretsFile(id)); err != nil {
		return fmt.Errorf("nothing is kept for %s", id)
	}
	return nil
}

// VaultSecrets are the secrets made for apps, without their values.
func (e *Env) VaultSecrets() ([]helperapi.VaultSecret, error) {
	files, err := filepath.Glob(filepath.Join(e.SecretsDir, "*.json"))
	var out []helperapi.VaultSecret
	for _, f := range files {
		id := strings.TrimSuffix(filepath.Base(f), ".json")
		have, kerr := e.keptSecrets(id)
		if kerr != nil {
			err = errors.Join(err, fmt.Errorf("%s: %w", f, kerr))
			continue
		}
		name, login := id, ""
		app, rec, lerr := e.loginOf(id)
		if rec.Name != "" {
			name = rec.Name
		} else if known, ok := e.find(id); ok {
			name = known.Name
		}
		if lerr == nil {
			login = app.Login.Secret
		}
		for n, k := range have {
			v := helperapi.VaultSecret{Kind: helperapi.VaultApp, App: id, Name: n, For: name, Made: &k.Made, Removed: rec.App == ""}
			if n == login {
				v.Login, v.User, v.Shown = true, app.Login.User, k.Shown
			}
			out = append(out, v)
		}
	}
	slices.SortFunc(out, func(a, b helperapi.VaultSecret) int { return strings.Compare(a.App+"/"+a.Name, b.App+"/"+b.Name) })
	return out, err
}

// MaskLines are lines of a log of an app's container with the app's
// secrets taken out: some apps print the password they are started with.
func (e *Env) MaskLines(container string, lines []string) ([]string, error) {
	id, _, _ := strings.Cut(container, ".")
	secrets, err := e.secrets(id)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(lines)
	for _, n := range longestFirst(secrets) {
		for i := range out {
			out[i] = strings.ReplaceAll(out[i], secrets[n], catalogue.MaskedSecret)
		}
	}
	// Then as a program may print it in another shape. These are shorter
	// than the secret itself in places, so they come after it.
	for _, n := range longestFirst(secrets) {
		for _, shape := range shapes(secrets[n]) {
			for i := range out {
				out[i] = strings.ReplaceAll(out[i], shape, catalogue.MaskedSecret)
			}
		}
	}
	return out, nil
}
