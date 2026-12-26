package appjob

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/fsutil"
)

// Changing an installed app's settings: the same definition and version,
// run again with other choices (a port, a folder, a switch such as "allow
// new accounts"). Its folders aren't touched. If it doesn't answer with the
// new choices, the previous ones come back by themselves.

// configurePlans are what runs now and what the new choices would run.
func (e *Env) configurePlans(app catalogue.App, rec Record, o catalogue.Options, create bool) (oldPlan, newPlan catalogue.Plan, err error) {
	current := e.running(rec, app)
	if oldPlan, err = e.plan(current, rec.Options, create); err != nil {
		return oldPlan, newPlan, err
	}
	newPlan, err = e.plan(current, o, create)
	return oldPlan, newPlan, err
}

func (e *Env) checkConfigure(app catalogue.App, rec Record, o catalogue.Options) error {
	oldPlan, newPlan, err := e.configurePlans(app, rec, o, false)
	if err != nil {
		return err
	}
	if oldPlan.Compose() == newPlan.Compose() {
		return fmt.Errorf("%s already has those settings", app.Name)
	}
	return e.newNeeds(oldPlan, newPlan)
}

func (e *Env) configure(ctx context.Context, st *Status, app catalogue.App, o catalogue.Options) error {
	rec, err := e.record(app.ID)
	if err != nil {
		return err
	}
	oldPlan, newPlan, err := e.configurePlans(app, rec, o, true)
	if err != nil {
		return err
	}
	appDir := filepath.Join(e.Host.AppsDir, app.ID)

	e.step(st, "Restarting "+app.Name+" with the new settings", "")
	err = e.Runtime.Up(ctx, newPlan, appDir)
	if err == nil {
		if url := e.healthURL(newPlan.App, newPlan); url != "" {
			e.step(st, "Waiting for "+app.Name+" to answer", url)
			err = e.waitHealthy(ctx, url)
		}
	}
	if err != nil {
		e.step(st, app.Name+" didn't start with the new settings: going back", err.Error())
		if rerr := e.Runtime.Up(context.WithoutCancel(ctx), oldPlan, appDir); rerr != nil {
			return fmt.Errorf("the new settings failed (%v), and so did going back: %v", err, rerr)
		}
		return fmt.Errorf("the new settings failed (%v); %s is back on its previous ones", err, app.Name)
	}

	e.step(st, "Recording the settings", "")
	main := newPlan.App.MainPort()
	rec.Options, rec.MainPort, rec.HTTPS = o, hostPortOf(newPlan, main), main.HTTPS
	if rec.Options.Ports == nil && rec.Options.Media == nil && rec.Options.Env == nil && rec.Options.Devices == nil {
		rec.Options = catalogue.Options{}
	}
	if err := fsutil.WriteJSON(filepath.Join(e.RecordsDir, app.ID+".json"), rec, 0o644); err != nil {
		return errors.Join(errors.New("the new settings run, but recording them failed"), err)
	}
	return nil
}
