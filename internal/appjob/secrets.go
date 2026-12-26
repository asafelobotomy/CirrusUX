package appjob

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/fsutil"
)

// An app's generated secrets ({{secret:name}} in its definition) live in
// SecretsDir/<id>.json, a file and a folder only root reads. A value is
// made once, when the app is first installed, and stays the same through
// updates, changed settings and rollbacks, so a database keeps the password
// its data was made with. The file stays when the app is removed: its
// archived folder is only usable with it.

const secretAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// newSecret is 40 random letters and digits (about 238 bits).
func newSecret() (string, error) {
	out := make([]byte, 0, 40)
	buf := make([]byte, 64)
	for len(out) < cap(out) {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			// 248 is the largest multiple of 62 a byte holds: no bias.
			if b < 248 && len(out) < cap(out) {
				out = append(out, secretAlphabet[int(b)%len(secretAlphabet)])
			}
		}
	}
	return string(out), nil
}

func (e *Env) secretsFile(id string) string { return filepath.Join(e.SecretsDir, id+".json") }

// hostFor is the server as app's plan needs it: e.Host with the app's
// secrets filled in. Every catalogue.Resolve of a job goes through it.
// With create, a secret the definition names and the file doesn't have yet
// is made and saved first; without, it is left out and shows masked, which
// is enough to check a request.
func (e *Env) hostFor(app catalogue.App, create bool) (catalogue.Host, error) {
	h := e.Host
	names := app.SecretNames()
	if len(names) == 0 {
		return h, nil
	}
	if e.SecretsDir == "" {
		return h, errors.New("this server has nowhere to keep an app's secrets")
	}
	have := map[string]string{}
	b, err := os.ReadFile(e.secretsFile(app.ID))
	switch {
	case err == nil:
		if err := json.Unmarshal(b, &have); err != nil {
			return h, fmt.Errorf("%s's secrets can't be read: %v", app.Name, err)
		}
	case !errors.Is(err, fs.ErrNotExist):
		return h, err
	}
	changed := false
	for _, n := range names {
		if have[n] != "" || !create {
			continue
		}
		if have[n], err = newSecret(); err != nil {
			return h, err
		}
		changed = true
	}
	if changed {
		if err := os.MkdirAll(e.SecretsDir, 0o700); err != nil {
			return h, err
		}
		if err := fsutil.WriteJSON(e.secretsFile(app.ID), have, 0o600); err != nil {
			return h, err
		}
	}
	h.Secrets = have
	return h, nil
}

// plan applies the owner's options to app on this server, with the
// app's secrets.
func (e *Env) plan(app catalogue.App, o catalogue.Options, create bool) (catalogue.Plan, error) {
	if err := e.placesReady(o); err != nil {
		return catalogue.Plan{}, err
	}
	h, err := e.hostFor(app, create)
	if err != nil {
		return catalogue.Plan{}, err
	}
	return catalogue.Resolve(app, o, h)
}

// planMode is the mode of a file a plan is written to: root's alone when
// it holds a secret.
func planMode(p catalogue.Plan) os.FileMode {
	if p.Secrets {
		return 0o600
	}
	return 0o644
}
