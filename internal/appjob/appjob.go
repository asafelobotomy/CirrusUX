// Package appjob installs, updates and removes CirrusStore apps. It runs as
// root inside the helper, as a background job. The request
// file comes from the agent, whose run folder (/run/cirrusux-agent) is the
// agent's own, so every request is checked again here, whatever the agent
// sent: against the built-in catalogue, or a signed definition verified
// against the sources root trusts. Each step is written to a status file
// (in a folder only root writes) that the agent reports.
package appjob

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/regauth"
	"cirrusux/internal/registry"
	"cirrusux/internal/seal"
	"cirrusux/internal/store"
	"cirrusux/internal/tailnet"
)

// Request is what the agent asks for: one file per job.
type Request struct {
	Job    string `json:"job"`
	Action string `json:"action"` // install, remove, update, configure or password
	App    string `json:"app"`
	// Options are the owner's choices: all of them for an install or a
	// configure; for an update, only those a newer definition newly asks for.
	Options catalogue.Options `json:"options"`
	// Update only: the version to move to, always of the catalogue's own
	// image. Rolling back is an update to the previous version.
	Tag    string `json:"tag,omitempty"`
	Digest string `json:"digest,omitempty"`
	// WithData goes back to the previous version with its data from before
	// the update; today's data goes to the archive.
	WithData bool `json:"withData,omitempty"`
	// Source is the CirrusStore source the app comes from ("" or built-in
	// for the built-in catalogue). Definition is its signed envelope, for an
	// install or a definition update; built-in apps have none.
	Source     string        `json:"source,omitempty"`
	Definition *store.Signed `json:"definition,omitempty"`
}

// ParseRequest reads a request strictly: unknown fields and actions refused.
func ParseRequest(b []byte) (Request, error) {
	var r Request
	if len(b) > 16<<10 {
		return r, errors.New("request too large")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return r, err
	}
	if !helperapi.JobRe.MatchString(r.Job) {
		return r, fmt.Errorf("bad job id %q", r.Job)
	}
	if !store.ValidName(r.App) {
		return r, fmt.Errorf("bad app id %q", r.App)
	}
	if r.Source != "" && r.Source != store.BuiltIn && !store.ValidName(r.Source) {
		return r, fmt.Errorf("bad source %q", r.Source)
	}
	if r.Definition != nil && (r.Source == "" || r.Source == store.BuiltIn || r.Action != "install" && r.Action != "update") {
		return r, errors.New("a signed definition comes with an install or update from a CirrusStore source")
	}
	if r.WithData && (r.Action != "update" || r.Definition != nil) {
		return r, errors.New("only going back to the previous version takes the data from before")
	}
	switch r.Action {
	case "install", "remove", "configure", "password":
		if r.Tag != "" || r.Digest != "" {
			return r, fmt.Errorf("%s takes no version", r.Action)
		}
	case "update":
		if !catalogue.ValidPin(r.Tag, r.Digest) {
			return r, fmt.Errorf("update needs an exact tag (never latest) and a sha256 digest")
		}
	default:
		return r, fmt.Errorf("unknown action %q", r.Action)
	}
	return r, nil
}

// Runtime starts and stops an app on Docker or Podman.
type Runtime interface {
	Name() string
	// Pull fetches an image. auth is a folder with a sign-in for it in
	// config.json, "" for a public one.
	Pull(ctx context.Context, ref, auth string, progress func(string)) error
	Up(ctx context.Context, p catalogue.Plan, appDir string) error
	Down(ctx context.Context, appID, appDir string) error
	// Stop stops the app and keeps everything it needs to start again, so
	// its folders can be copied while nothing writes to them.
	Stop(ctx context.Context, appID, appDir string) error
	// RemoveImage deletes a downloaded image; it fails if a container
	// still uses it.
	RemoveImage(ctx context.Context, ref string) error
}

// Env is the server: where things go, and how to ask it things.
type Env struct {
	Runtime    Runtime
	Host       catalogue.Host // AppsDir, TZ, apps user, groups, media roots
	ArchiveDir string         // removed apps' folders go here
	RecordsDir string         // installed apps
	SecretsDir string         // apps' generated secrets (root only)
	// SerialsDir remembers the newest definition run from each source
	// (serials.go); "" keeps no memory (tests).
	SerialsDir string
	// Links connects the download apps to each other (links.go).
	Links Links
	// Box opens root's box, which locks those secrets.
	Box func() (*seal.Box, error)
	// SignIns are root's, for private images; nil: none.
	SignIns   *regauth.Store
	StatusDir string // job status files (readable by the agent)
	Catalogue []catalogue.App
	// Sources are the CirrusStore sources root trusts, for signed apps.
	Sources []store.Source
	// OwnApps: root allows apps the owner described themselves (APPS_OWN).
	OwnApps bool
	Now     func() time.Time
	// Tailnet gives apps an HTTPS address there; nil: it can't.
	Tailnet Tailnet
	// PortFree reports whether nothing listens on the host port yet.
	PortFree func(port int, proto string) bool
	// Healthy checks the app's health URL once.
	Healthy       func(ctx context.Context, url string) error
	HealthTimeout time.Duration
	// Mounted says when path is on a disk that isn't mounted now; nil skips.
	Mounted func(path string) error
	// RootOnly says when others than root could change path; nil skips.
	RootOnly func(path string) error
	// CanUse reports whether the apps user can read a folder, and write in
	// it; nil skips.
	CanUse func(path string, write bool) bool
	// Chown gives one file or folder to the apps user, never through a
	// link; nil skips (tests).
	Chown func(path string, uid, gid int) error
	// Copy copies a folder with owners and modes; nil uses CopyTree.
	Copy func(ctx context.Context, src, dst string) error
	// Free is the space left for dir, in bytes; nil skips the check (tests).
	Free func(dir string) (uint64, error)
}

// Check validates a request fully, without changing anything: the helper
// runs it before starting the background job, so a bad request fails at
// once with a clear error.
func (e *Env) Check(r Request) (catalogue.App, error) {
	app, _, err := e.check(r, false)
	return app, err
}

// check is Check, and again inside the job (inJob).
func (e *Env) check(r Request, inJob bool) (catalogue.App, origin, error) {
	app, o, err := e.resolve(r)
	if err != nil {
		return app, o, err
	}
	installed := e.installed(r.App)
	switch r.Action {
	case "install":
		if installed {
			return app, o, fmt.Errorf("%s is already installed", app.Name)
		}
		p, err := e.plan(app, r.Options, false)
		if err != nil {
			return app, o, err
		}
		for _, pm := range p.Ports {
			if !e.PortFree(pm.Host, pm.Protocol) {
				return app, o, fmt.Errorf("port %d/%s is already in use on the server", pm.Host, pm.Protocol)
			}
		}
		if err := e.checkMedia(p, catalogue.Plan{}, inJob); err != nil {
			return app, o, err
		}
		if err := e.checkTailnet(0, r.Options.Tailnet); err != nil {
			return app, o, err
		}
	case "remove", "update", "configure", "password":
		if !installed {
			return app, o, fmt.Errorf("%s isn't installed from CirrusStore", app.Name)
		}
		if r.Action == "remove" || r.Action == "password" {
			if !r.Options.Empty() {
				return app, o, fmt.Errorf("%s takes no options", r.Action)
			}
			if r.Action == "password" {
				_, _, err = e.loginOf(r.App)
			}
			return app, o, err
		}
		rec, err := e.record(app.ID)
		if err != nil {
			return app, o, err
		}
		if r.Action == "configure" {
			return app, o, e.checkConfigure(app, rec, r.Options, inJob)
		}
		if r.Definition != nil {
			// The definition's own pin, or the installed one when that is
			// what stays: a newer definition never moves an app backwards.
			keeps := r.Tag == rec.Tag && r.Digest == rec.Digest
			if (app.Tag != r.Tag || app.Digest != r.Digest) && !keeps {
				return app, o, fmt.Errorf("the definition pins %s, not %s", app.Tag, r.Tag)
			}
			if o.Source == rec.Source && o.Serial == rec.Serial {
				return app, o, fmt.Errorf("%s already has that definition", app.Name)
			}
		} else {
			if !r.Options.Empty() {
				return app, o, errors.New("an update takes options only with a newer definition")
			}
			if len(app.Services) > 0 && (r.Tag != rec.PreviousTag || r.Digest != rec.PreviousDigest) {
				// Its containers are made for each other: one can't move alone.
				return app, o, fmt.Errorf("%s has several containers: it updates with a newer definition", app.Name)
			}
			if rec.Tag == r.Tag && rec.Digest == r.Digest {
				return app, o, fmt.Errorf("%s is already at %s", app.Name, r.Tag)
			}
			// Forwards only, whatever asks: the one way back is to the
			// version it ran before, which the record names. An older
			// version may have holes that were closed since.
			back := r.Tag == rec.PreviousTag && r.Digest == rec.PreviousDigest
			if !back && registry.Older(r.Tag, rec.Tag) {
				return app, o, fmt.Errorf("%s runs %s, and %s is older: an update only goes forwards, or back to the version before", app.Name, rec.Tag, r.Tag)
			}
		}
		oldPlan, newPlan, err := e.updatePlans(app, rec, r.Tag, r.Digest, r.Options, false)
		if err == nil {
			err = e.newNeeds(oldPlan, newPlan, inJob)
		}
		if err == nil && r.WithData {
			if r.Tag != rec.PreviousTag || r.Digest != rec.PreviousDigest {
				return app, o, fmt.Errorf("only going back to %s takes the data from before", rec.PreviousTag)
			}
			_, err = e.oldCopy(newPlan, optionsOf(newPlan, rec.Options, r.Options), rec.PreviousCopy)
		}
		if err != nil {
			return app, o, err
		}
	}
	return app, o, nil
}

// Run carries out a checked request, writing its status as it goes.
func (e *Env) Run(ctx context.Context, r Request) error {
	// One job per app at a time: a second one waits, then is checked
	// against what the first left (removed, or already on that version).
	if store.ValidName(r.App) { // an app id: safe in a path
		if unlock, err := e.lockApp(r.App); err == nil {
			defer unlock()
		}
	}
	app, o, err := e.check(r, true)
	st := Status{Job: r.Job, Action: r.Action, App: r.App, Name: app.Name, State: "running", Started: e.Now()}
	if err != nil {
		return e.finish(&st, err)
	}
	switch r.Action {
	case "remove":
		err = e.remove(ctx, &st, app)
	case "update":
		err = e.update(ctx, &st, app, r.Tag, r.Digest, o, r.Options, r.WithData)
	case "password":
		err = e.newPassword(ctx, &st, r.App)
	case "configure":
		err = e.configure(ctx, &st, app, r.Options)
	default:
		err = e.install(ctx, &st, app, r.Options, o)
	}
	if err == nil && r.Action != "remove" {
		err = e.settle(r.App) // it runs with what is kept for it
	}
	if err == nil {
		e.link(ctx, &st, r.Action)
	}
	return e.finish(&st, err)
}

// Refuse records that a request failed its check, without waiting for the
// app's lock: the request never runs, and another job of the same app may
// hold the lock for a long time.
func (e *Env) Refuse(r Request, reason error) error {
	app, _ := e.find(r.App)
	st := Status{Job: r.Job, Action: r.Action, App: r.App, Name: app.Name, Started: e.Now()}
	return e.finish(&st, reason)
}

// Queue records a checked request as running before its job starts. The
// job's own first status comes a moment later, from its own unit; without
// this, the agent's report straight after the action could miss the job
// and wait a whole interval to report again.
func (e *Env) Queue(r Request) error {
	app, _ := e.find(r.App)
	st := Status{Job: r.Job, Action: r.Action, App: r.App, Name: app.Name, State: "running", Step: "Starting", Started: e.Now()}
	return e.writeStatus(&st)
}

func (e *Env) install(ctx context.Context, st *Status, app catalogue.App, o catalogue.Options, from origin) error {
	if err := e.forgetLogin(app); err != nil {
		return err
	}
	p, err := e.plan(app, o, true)
	if err != nil {
		return err
	}
	appDir := filepath.Join(e.Host.AppsDir, app.ID)

	e.step(st, "Creating the app's folders", "")
	if err := e.ownFolders(p); err != nil {
		return err
	}
	if err := e.writeStarting(p); err != nil {
		return err
	}
	if err := e.makeMedia(st, p); err != nil {
		return err
	}

	if err := e.download(ctx, st, app); err != nil {
		return err
	}

	e.step(st, "Starting "+app.Name, "")
	if err := e.up(ctx, p, appDir); err != nil {
		_ = e.Runtime.Down(context.WithoutCancel(ctx), app.ID, appDir)
		return fmt.Errorf("start: %w", err)
	}

	if url := e.healthURL(app, p); url != "" {
		e.step(st, "Waiting for "+app.Name+" to answer", url)
		if err := e.waitHealthy(ctx, url); err != nil {
			_ = e.Runtime.Down(context.WithoutCancel(ctx), app.ID, appDir)
			return fmt.Errorf("%s didn't answer on %s within %s: %w; stopped it again", app.Name, url, e.HealthTimeout, err)
		}
	}

	if err := e.publish(ctx, st, tailnet.Served{}, e.served(p, o)); err != nil {
		_ = e.Runtime.Down(context.WithoutCancel(ctx), app.ID, appDir)
		return fmt.Errorf("%w; stopped %s again", err, app.Name)
	}

	e.step(st, "Recording the install", "")
	e.sawSerial(from.Source, app.ID, from.Serial)
	rec := Record{App: app.ID, Name: app.Name, Tag: app.Tag, Digest: app.Digest, Runtime: e.Runtime.Name(), MainPort: hostPortOf(p, app.MainPort()), HTTPS: app.MainPort().HTTPS, Options: o, Installed: e.Now(), URL: e.urlOf(app.ID, o),
		Source: from.Source, Serial: from.Serial, Definition: from.Signed}
	return fsutil.WriteJSON(filepath.Join(e.RecordsDir, app.ID+".json"), rec, 0o644)
}

func (e *Env) step(st *Status, step, detail string) {
	st.Step, st.Detail = step, detail
	_ = e.writeStatus(st)
}

func (e *Env) finish(st *Status, err error) error {
	t := e.Now()
	st.Finished = &t
	st.State = "done"
	if err != nil {
		st.State, st.Error = "failed", err.Error()
	} else if st.done != "" {
		st.Step = st.done
	} else {
		st.Step = st.Name + map[string]string{"install": " is installed", "update": " is updated", "remove": " is removed", "configure": " has its new settings", "restore": " is restored", "password": " has a new password"}[st.Action]
	}
	if werr := e.writeStatus(st); werr != nil && err == nil {
		err = werr
	}
	return err
}

func (e *Env) find(id string) (catalogue.App, bool) {
	for _, a := range e.Catalogue {
		if a.ID == id {
			return a, true
		}
	}
	return catalogue.App{}, false
}

func (e *Env) installed(id string) bool {
	_, err := os.Stat(filepath.Join(e.RecordsDir, id+".json"))
	return err == nil
}
