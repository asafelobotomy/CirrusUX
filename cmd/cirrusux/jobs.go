package main

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// Installing and updating go on by themselves after the action that
// started them: the server runs them as jobs and reports how they go.

type job struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	App    string `json:"app"`
	State  string `json:"state"`
	Step   string `json:"step"`
	Error  string `json:"error"`
}

// app is an installed app.
type app struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Tag            string `json:"tag"`
	PreviousTag    string `json:"previousTag"`
	PreviousDigest string `json:"previousDigest"`
	// PreviousData is when the copy of its data from before was made.
	PreviousData *time.Time `json:"previousData"`
	// Options are the choices it runs with; an older one has none.
	Options *appOptions `json:"options"`
}

const jobWait = 2 * time.Hour

// awaitJob waits for the end of a job that the server hadn't reported
// before: kind is its action and of its app.
func (t *tool) awaitJob(c *client, before state, kind, of string) error {
	var old []job
	if before.Snapshot != nil {
		old = before.Snapshot.Jobs
	}
	step := ""
	return c.until(jobWait, func(v state) (bool, error) {
		if v.Snapshot == nil {
			return false, nil
		}
		i := slices.IndexFunc(v.Snapshot.Jobs, func(j job) bool {
			return j.Action == kind && j.App == of && !slices.ContainsFunc(old, func(o job) bool { return o.ID == j.ID })
		})
		if i < 0 {
			return false, nil
		}
		j := v.Snapshot.Jobs[i]
		if j.Step != step && j.Step != "" {
			step = j.Step
			fmt.Fprintln(t.err, clean(step))
		}
		switch j.State {
		case "failed":
			return true, errors.New("it failed: " + j.Error)
		case "done":
			fmt.Fprintln(t.err, "Finished.")
			return true, nil
		}
		return false, nil
	})
}

// start takes an action that starts a job, and waits for the job if asked.
func (t *tool) start(c *client, before state, action string, args map[string]string, kind, of string, wait bool) error {
	if err := t.finish(t.act(c, action, args)); err != nil {
		return err
	}
	if !wait {
		return nil
	}
	fmt.Fprintln(t.err, "Waiting for it to finish…")
	return t.awaitJob(c, before, kind, of)
}
