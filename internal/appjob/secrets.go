package appjob

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/seal"
)

// An app's generated secrets ({{secret:name}} in its definition) live in
// SecretsDir/<id>.json, a file and a folder only root reads, each value
// locked with root's key (internal/seal). A value is made once, when the app is first installed, and stays the same through
// updates, changed settings and rollbacks, so a database keeps the password
// its data was made with. The file stays when the app is removed: its
// archived folder is only usable with it.

const secretAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// newSecret is 40 random letters and digits (about 238 bits).
func newSecret() (string, error) { return randomText(40) }

func randomText(length int) (string, error) {
	out := make([]byte, 0, length)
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

func secretName(id, name string) string { return "app/" + id + "/" + name }

func (e *Env) box() (*seal.Box, error) {
	if e.Box == nil {
		return nil, seal.ErrNoKey
	}
	return e.Box()
}

// secrets are the app's secrets, opened; none is an empty map.
func (e *Env) secrets(id string) (map[string]string, error) {
	have := map[string]string{}
	b, err := os.ReadFile(e.secretsFile(id))
	if errors.Is(err, fs.ErrNotExist) {
		return have, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &have); err != nil {
		return nil, err
	}
	box, err := e.box()
	if err != nil {
		return nil, err
	}
	for n, v := range have {
		if have[n], err = box.Open(secretName(id, n), v); err != nil {
			return nil, err
		}
	}
	return have, nil
}

func (e *Env) saveSecrets(id string, secrets map[string]string) error {
	box, err := e.box()
	if err != nil {
		return err
	}
	locked := map[string]string{}
	for n, v := range secrets {
		if locked[n], err = box.Seal(secretName(id, n), v); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(e.SecretsDir, 0o700); err != nil {
		return err
	}
	return fsutil.WriteJSON(e.secretsFile(id), locked, 0o600)
}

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
	have, err := e.secrets(app.ID)
	if err != nil {
		return h, fmt.Errorf("%s's secrets can't be read: %w", app.Name, err)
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
		if err := e.saveSecrets(app.ID, have); err != nil {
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
	if o.Tailnet != 0 || app.WantsHosts() {
		name := e.tailnetName(app.ID)
		if name != "" {
			h.Names = append(slices.Clone(h.Names), name)
		}
		if o.Tailnet != 0 {
			h.TailnetName = name
		}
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
