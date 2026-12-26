package gateway

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/snapshot"
)

// Applying the setup: one step after another, on the gateway, so closing
// the browser doesn't stop it. Each step's state is saved as it goes:
// switching Git hosting or the terminal on restarts this very gateway, and
// the next one takes the run up where it was (ResumeSetup).

// Kinds of step.
const (
	stepPeople  = "people"  // accounts and sign-in rules; done before the run starts
	stepPanel   = "panel"   // the gateway's own settings, at once
	stepServer  = "server"  // a setup job on the server, through the agent
	stepGateway = "gateway" // a setup job on this machine (split setup)
	stepApp     = "app"     // an app's install job
)

type setupStep struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	// State: waiting, running, done or failed.
	State  string            `json:"state"`
	Detail string            `json:"detail,omitempty"`
	Error  string            `json:"error,omitempty"`
	Job    string            `json:"job,omitempty"`
	Args   map[string]string `json:"args,omitempty"`
	Panel  *PanelSettings    `json:"panel,omitempty"`
}

type setupRun struct {
	Who      string      `json:"who"`
	Started  time.Time   `json:"started"`
	Finished *time.Time  `json:"finished,omitempty"`
	Failed   bool        `json:"failed,omitempty"`
	Steps    []setupStep `json:"steps"`
}

// Waits; tests shorten them.
var (
	setupPoll = time.Second
	// setupLost is how long a job this gateway knows nothing about (it was
	// started before a restart) may stay out of the reports.
	setupLost = 4 * time.Minute
	setupMax  = 50 * time.Minute
)

func (s *Server) applySetup(w http.ResponseWriter, r *http.Request) {
	var plan setupPlan
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
	d.DisallowUnknownFields()
	if err := d.Decode(&plan); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	steps, err := s.planSetup(plan, s.store.Snapshot())
	if err != nil {
		code, e := http.StatusBadRequest, errStatus{}
		if errors.As(err, &e) {
			code = e.code
		}
		http.Error(w, err.Error(), code)
		return
	}
	for i := range steps {
		steps[i].State = "waiting"
	}
	if !s.setup.claim() {
		http.Error(w, setupBusy, http.StatusConflict)
		return
	}
	// Accounts first, all or none, and now rather than as a saved step: the
	// plan may hold someone's first password, which is never written down.
	made, err := s.applyPeople(userOf(r), plan.People)
	if err != nil {
		s.setup.release()
		peopleError(w, err)
		return
	}
	s.beginSetup(w, &setupRun{Who: userOf(r), Started: time.Now(), Steps: append(made, steps...)})
}

// retrySetup runs the last run's failed steps again.
func (s *Server) retrySetup(w http.ResponseWriter, r *http.Request) {
	run := s.setup.get().Run
	if run == nil || !run.Failed {
		http.Error(w, "nothing failed", http.StatusConflict)
		return
	}
	for i, st := range run.Steps {
		if st.State == "failed" {
			run.Steps[i].State, run.Steps[i].Error, run.Steps[i].Detail, run.Steps[i].Job = "waiting", "", "", ""
		}
	}
	if !s.setup.claim() {
		http.Error(w, setupBusy, http.StatusConflict)
		return
	}
	run.Who, run.Failed, run.Finished = userOf(r), false, nil
	s.beginSetup(w, run)
}

const setupBusy = "setup is already being applied"

// beginSetup starts a run whose place the caller has claimed.
func (s *Server) beginSetup(w http.ResponseWriter, run *setupRun) {
	if err := s.setup.update(func(st *setupState) { st.Run, st.Draft = run, nil }); err != nil {
		s.setup.release()
		http.Error(w, "save failed", http.StatusInternalServerError)
		return
	}
	go s.runSetup(s.baseContext())
	writeJSONStatus(w, http.StatusAccepted, s.setup.get().Run)
}

// claim takes the one runner's place, false when it's taken.
func (s *setupStore) claim() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return false
	}
	s.running = true
	return true
}

func (s *setupStore) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.running = false
}

// ResumeSetup goes on with a run a restart interrupted.
func (s *Server) ResumeSetup() {
	if run := s.setup.get().Run; run != nil && run.Finished == nil && s.setup.claim() {
		go s.runSetup(s.baseContext())
	}
}

func (s *Server) runSetup(ctx context.Context) {
	defer s.setup.release()
	run := s.setup.get().Run
	save := func() {
		steps := slices.Clone(run.Steps)
		if err := s.setup.update(func(st *setupState) {
			st.Run = &setupRun{Who: run.Who, Started: run.Started, Finished: run.Finished, Failed: run.Failed, Steps: steps}
			if run.Finished != nil && !run.Failed {
				st.State = "done"
			}
		}); err != nil {
			slog.Error("save setup", "err", err)
		}
	}
	for i := range run.Steps {
		st := &run.Steps[i]
		if st.State == "done" || st.State == "failed" {
			continue
		}
		again := st.State == "running" // before a restart
		st.State = "running"
		err := s.setupStep(ctx, run.Who, st, again, save)
		if ctx.Err() != nil {
			return // stopping: the next gateway goes on with it
		}
		st.State, st.Detail = "done", ""
		if err != nil {
			// The rest still runs: an app that won't install is no reason
			// to leave the backups unscheduled.
			st.State, st.Error, run.Failed = "failed", err.Error(), true
		}
		save()
	}
	now := time.Now()
	run.Finished = &now
	save()
}

// setupStep carries out one step and waits for its end.
func (s *Server) setupStep(ctx context.Context, who string, st *setupStep, again bool, save func()) error {
	if st.Kind == stepPanel {
		if err := s.savePanelSettings(*st.Panel); err != nil {
			return err
		}
		s.record(AuditEntry{Who: who, What: "Changed the panel's settings in setup"})
		return nil
	}
	if !again || st.Job == "" {
		start := s.startOnServer
		if st.Kind == stepGateway {
			start = s.startHere
		}
		job, err := start(ctx, who, st)
		if err != nil {
			return err
		}
		st.Job = job
	}
	save()
	return s.awaitJob(ctx, who, st, save)
}

// startOnServer hands the step to the agent and returns its job.
func (s *Server) startOnServer(_ context.Context, who string, st *setupStep) (string, error) {
	c := &Command{Who: who, Label: setupAudit(st)}
	if st.Kind == stepApp {
		c.ActionReq = ActionReq{Action: "app_install", Args: map[string]string{}}
		for k, v := range st.Args {
			c.Args[k] = v
		}
		if err := s.installApp(c.Args); err != nil {
			return "", err
		}
		spec := actionSpecs["app_install"]
		c.Label, c.Undo = s.label(spec, c.Args), spec.undo(c.Args)
	} else {
		c.ActionReq = ActionReq{Action: "setup_apply", Args: st.Args}
	}
	s.queue.Add(c)
	return c.ID, nil
}

// setupAudit is a host step in Activity's words.
func setupAudit(st *setupStep) string {
	if strings.HasPrefix(st.Label, "Finish ") {
		return "Finished " + strings.TrimPrefix(st.Label, "Finish ")
	}
	return "Setup changed " + st.Label
}

// startHere starts the step on the gateway's own machine.
func (s *Server) startHere(ctx context.Context, who string, st *setupStep) (string, error) {
	job := newID()
	if err := s.runSelf(ctx, helperapi.CmdSetupApply, job, st.Args["settings"]); err != nil {
		return "", err
	}
	s.record(AuditEntry{Who: who, What: setupAudit(st)})
	return job, nil
}

// awaitJob follows a job until it ends: the agent's command first, which
// says whether the job started at all, then the job's own reports.
func (s *Server) awaitJob(ctx context.Context, who string, st *setupStep, save func()) error {
	begun := time.Now()
	tick := time.NewTicker(setupPoll)
	defer tick.Stop()
	for {
		if j := s.findJob(st.Kind, st.Job); j != nil {
			switch j.State {
			case "done":
				return nil
			case "failed":
				why := cmp.Or(j.Error, "it stopped before the end")
				s.record(AuditEntry{Who: who, What: st.Label + " (failed)", Result: why})
				return errors.New(why)
			}
			if d := j.Step; d != st.Detail {
				st.Detail = d
				save()
			}
		} else {
			c, known := s.queue.Get(st.Job)
			switch {
			case known && c.State == "failed":
				return errors.New(c.Error)
			case known && c.State == "done" && s.cfg.Dev:
				return nil // the demo agent starts no jobs
			case (!known || c.State == "done") && time.Since(begun) > setupLost:
				return errors.New("no word from it: look in Activity and the logs, then try again")
			}
		}
		if time.Since(begun) > setupMax {
			return errors.New("still not done after " + setupMax.String() + ": it may finish yet, see Activity")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

// findJob is a job's last report: from the server's snapshot, or this
// machine's own folder. Nil before the first.
func (s *Server) findJob(kind, id string) *snapshot.Job {
	if kind == stepGateway {
		return s.ownJob(id)
	}
	if snap := s.store.Snapshot(); snap != nil {
		for _, j := range snap.Jobs {
			if j.ID == id {
				return &j
			}
		}
	}
	return nil
}
