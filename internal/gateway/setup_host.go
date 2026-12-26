package gateway

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/appjob"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/hostsetup"
	"cirrusux/internal/qr"
	"cirrusux/internal/snapshot"
)

// How the two machines are set up, and signing the panel's own machine in
// to Tailscale.

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// selfStatus remembers the gateway machine's status for a few seconds: the
// wizard asks often while something runs, and each answer takes a sudo.
type selfStatus struct {
	mu sync.Mutex
	at time.Time
	st *hostsetup.Status
}

const selfStatusFor = 5 * time.Second

// hostStatus is how the server and, in a split setup, the gateway's own
// machine are set up. Nil for one that hasn't said.
func (s *Server) hostStatus() (server, gateway *hostsetup.Status) {
	if s.cfg.Dev {
		return devHost(s.cfg.Split())
	}
	if snap := s.store.Snapshot(); snap != nil && snap.Setup != nil {
		c := *snap.Setup
		server = &c
		// The report may be older than a window that has since closed.
		if !s.cfg.Split() {
			server.Window = hostsetup.ReadWindow(s.windowFile, time.Now())
		}
	}
	if !s.cfg.Split() || !s.haveHelper() {
		return server, nil
	}
	c := &s.thisHost
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Since(c.at) > selfStatusFor {
		var st hostsetup.Status
		c.at, c.st = time.Now(), nil
		if s.selfJSON(context.Background(), &st, helperapi.CmdSetupStatus) == nil {
			c.st = &st
		}
	}
	return server, c.st
}

// ownWindow: the setup window on the gateway's own machine is open.
func (s *Server) ownWindow(now time.Time) bool {
	return hostsetup.ReadWindow(s.windowFile, now) != nil
}

// selfJSON runs the root helper on the gateway's own machine.
func (s *Server) selfJSON(ctx context.Context, out any, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	argv := append(slices.Clone(s.selfCmd), args...)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	b, err := cmd.Output()
	if err != nil {
		lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
		msg := strings.TrimPrefix(lines[len(lines)-1], "cirrusux-helper: ")
		return errors.New(cmp.Or(msg, err.Error()))
	}
	return json.Unmarshal(b, out)
}

func (s *Server) runSelf(ctx context.Context, args ...string) error {
	var res helperapi.Result
	return s.selfJSON(ctx, &res, args...)
}

// ownJob is a job on the gateway's own machine, nil before it reports.
func (s *Server) ownJob(id string) *snapshot.Job {
	for _, j := range appjob.Statuses(s.jobsDir) {
		if j.Job != id {
			continue
		}
		if j.State == "running" && time.Since(j.Started) > setupMax {
			j.State, j.Error = "failed", "it stopped before the end"
		}
		return &snapshot.Job{ID: j.Job, Action: j.Action, Name: j.Name, State: j.State, Step: j.Step, Detail: j.Detail, Error: j.Error, Started: j.Started, Finished: j.Finished}
	}
	return nil
}

// signinJob is a Tailscale sign-in on the panel's own machine.
type signinJob struct {
	Job     string    `json:"job"`
	Started time.Time `json:"started"`
}

// tailscaleView is where that sign-in stands.
type tailscaleView struct {
	// On: the panel is published on the tailnet already.
	On bool `json:"on"`
	// Can: the setup window is open, so it can be started here.
	Can bool `json:"can"`
	// State: "", starting, waiting (for someone to open Link), done, failed.
	State string `json:"state,omitempty"`
	Step  string `json:"step,omitempty"`
	Link  string `json:"link,omitempty"`
	QR    string `json:"qr,omitempty"` // Link as an SVG drawn here
	Error string `json:"error,omitempty"`
}

func (s *Server) signinView() tailscaleView {
	server, own := s.hostStatus()
	if !s.cfg.Split() {
		own = server
	}
	var v tailscaleView
	if own != nil && own.Managed {
		v.On, v.Can = own.Tailscale, own.Open(time.Now())
	}
	sj := s.setup.get().Signin
	if sj == nil {
		return v
	}
	kind := stepServer
	if s.cfg.Split() {
		kind = stepGateway
	}
	j := s.findJob(kind, sj.Job)
	c, known := s.queue.Get(sj.Job)
	switch {
	case j != nil && j.State == "failed":
		v.State, v.Error = "failed", j.Error
	case j != nil && j.State == "done":
		v.State, v.Step = "done", j.Step
	case j != nil:
		v.State, v.Step = "starting", j.Step
		if strings.HasPrefix(j.Detail, "https://") {
			v.State, v.Link = "waiting", j.Detail
			if code, err := qr.Encode(j.Detail); err == nil {
				v.QR = code.SVG()
			}
		}
	case known && c.State == "failed":
		v.State, v.Error = "failed", c.Error
	case time.Since(sj.Started) < setupLost:
		v.State = "starting"
	}
	return v
}

func (s *Server) getSignin(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.signinView()) }

func (s *Server) startSignin(w http.ResponseWriter, r *http.Request) {
	v := s.signinView()
	switch {
	case v.State == "starting" || v.State == "waiting":
		writeJSON(w, v) // one at a time: the same link again
		return
	case v.On:
		http.Error(w, "this machine is on your tailnet already", http.StatusConflict)
		return
	case !v.Can:
		http.Error(w, "signing in to Tailscale from the panel needs your go-ahead on this machine: "+hostsetup.ReopenCommand, http.StatusConflict)
		return
	}
	job, what := newID(), "Started signing the panel's machine in to Tailscale"
	if s.cfg.Split() {
		if err := s.runSelf(r.Context(), helperapi.CmdTailscaleSignin, job); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		s.record(AuditEntry{Who: userOf(r), What: what})
	} else {
		if msg := s.agentRefuses("tailscale_signin", s.store.Snapshot()); msg != "" {
			http.Error(w, msg, http.StatusConflict)
			return
		}
		c := &Command{ActionReq: ActionReq{Action: "tailscale_signin"}, Label: what, Who: userOf(r)}
		s.queue.Add(c)
		job = c.ID
	}
	if err := s.setup.update(func(st *setupState) { st.Signin = &signinJob{Job: job, Started: time.Now()} }); err != nil {
		http.Error(w, "save failed", http.StatusInternalServerError)
		return
	}
	writeJSONStatus(w, http.StatusAccepted, s.signinView())
}

// devHost is a made-up machine for the demo (CIRRUS_DEV).
func devHost(split bool) (server, gateway *hostsetup.Status) {
	until := time.Now().Add(6 * 24 * time.Hour)
	server = &hostsetup.Status{Managed: true, Role: "single", TZ: "Europe/London", Window: &until,
		Backups: true, Backup: &hostsetup.Schedule{Every: "day", Times: []string{"03:30"}}, Keep: 7, KeyEnd: "h7k2qx",
		Scans: true, Scan: "weekly", Apps: true, MediaRoots: []string{"/srv/media"}, Firewall: true, Tailscale: true, Pages: []string{}}
	if split {
		server.Role, server.Sleeps, server.Sleep, server.Tailscale = "server", true, 30, false
		gateway = &hostsetup.Status{Managed: true, Role: "gateway", TZ: server.TZ, Window: &until, Tailscale: true, Pages: []string{}}
	}
	return server, gateway
}
