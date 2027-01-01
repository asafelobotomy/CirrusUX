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
	"time"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/seal"
)

// An app's generated secrets ({{secret:name}} in its definition) live in
// SecretsDir/<id>.json, a file and a folder only root reads, each value
// locked with root's key (internal/seal). A value is made once, when the
// app is first installed, and stays the same through updates, changed
// settings and rollbacks, so a database keeps the password its data was
// made with. A login's password is another matter (login.go). The file stays when the app is removed: its
// archived folder is only usable with it.

const secretAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// kept is one secret as its file has it.
type kept struct {
	Value string    `json:"value"` // locked
	Made  time.Time `json:"made"`
	// Shown is when the owner saw it. Only a login's password is ever shown,
	// and once (login.go).
	Shown *time.Time `json:"shown,omitempty"`
	// Unset: the app wasn't started with it yet. A change of password that
	// was cut short leaves it so, and it isn't shown.
	Unset bool `json:"unset,omitempty"`
}

// randomText is random letters and digits (40 are about 238 bits).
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

// readSecrets are the app's secrets as they are kept, opened; none is an
// empty map.
func (e *Env) readSecrets(id string) (map[string]kept, error) {
	have, err := e.keptSecrets(id)
	if err != nil || len(have) == 0 {
		return have, err
	}
	box, err := e.box()
	if err != nil {
		return nil, err
	}
	for n, k := range have {
		if k.Value, err = box.Open(secretName(id, n), k.Value); err != nil {
			return nil, err
		}
		have[n] = k
	}
	return have, nil
}

// keptSecrets are the same, still locked.
func (e *Env) keptSecrets(id string) (map[string]kept, error) {
	have := map[string]kept{}
	b, err := os.ReadFile(e.secretsFile(id))
	if errors.Is(err, fs.ErrNotExist) {
		return have, nil
	}
	if err != nil {
		return nil, err
	}
	return have, json.Unmarshal(b, &have)
}

// secrets are the app's secrets by name.
func (e *Env) secrets(id string) (map[string]string, error) {
	have, err := e.readSecrets(id)
	if err != nil {
		return nil, err
	}
	return valuesOf(have), nil
}

func valuesOf(have map[string]kept) map[string]string {
	out := map[string]string{}
	for n, k := range have {
		out[n] = k.Value
	}
	return out
}

func (e *Env) saveSecrets(id string, secrets map[string]kept) error {
	box, err := e.box()
	if err != nil {
		return err
	}
	locked := map[string]kept{}
	for n, k := range secrets {
		if k.Value, err = box.Seal(secretName(id, n), k.Value); err != nil {
			return err
		}
		locked[n] = k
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
	have, err := e.readSecrets(app.ID)
	if err != nil {
		return h, fmt.Errorf("%s's secrets can't be read: %w", app.Name, err)
	}
	changed := false
	for _, n := range names {
		if have[n].Value != "" || !create {
			continue
		}
		v, err := randomText(app.SecretLength(n))
		if err != nil {
			return h, err
		}
		have[n] = kept{Value: v, Made: e.Now()}
		changed = true
	}
	if changed {
		if err := e.saveSecrets(app.ID, have); err != nil {
			return h, err
		}
	}
	h.Secrets = valuesOf(have)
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
