package gateway

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/appjob"
	"cirrusux/internal/hostsetup"
	"cirrusux/internal/snapshot"
)

var ownerPost = map[string]string{"Tailscale-User-Login": "owner@example.com", "X-Cirrus-Request": "1"}

// setupServer is an awake single-setup server that was set up with init,
// its window open or not.
func setupServer(t *testing.T, open bool) (*Server, http.Handler) {
	t.Helper()
	cfg := testConfig()
	cfg.Setup, cfg.DataDir = "single", t.TempDir()
	s, h := newTestServerWith(t, cfg)
	t.Cleanup(s.Close)
	s.windowFile = filepath.Join(t.TempDir(), "setup-window")
	if open {
		text := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
		if err := os.WriteFile(s.windowFile, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	poll := setupPoll
	setupPoll = 5 * time.Millisecond
	t.Cleanup(func() { setupPoll = poll })
	reportSetup(t, s)
	return s, h
}

// reportSetup saves a fresh report with these jobs.
func reportSetup(t *testing.T, s *Server, jobs ...snapshot.Job) {
	t.Helper()
	st := hostsetup.ParseStatus("HOST_MODULES=\"base cirrusux backup security apps\"\n", nil)
	if err := s.store.SaveSnapshot(snapshot.Snapshot{TakenAt: time.Now(), Setup: &st, Jobs: jobs}); err != nil {
		t.Fatal(err)
	}
}

func view(t *testing.T, h http.Handler) (v SetupView) {
	t.Helper()
	w := do(h, "GET", "/api/setup", "", owner)
	if w.Code != 200 {
		t.Fatalf("GET /api/setup: %d %s", w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 600 {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("never: %s", what)
}

// nextCommand is what the agent would be handed.
func nextCommand(t *testing.T, s *Server) *Command {
	t.Helper()
	var c *Command
	eventually(t, "a command for the agent", func() bool {
		s.queue.mu.Lock()
		defer s.queue.mu.Unlock()
		for _, q := range s.queue.cmds {
			if q.State == "pending" {
				q.State, q.sent = "sent", time.Now()
				cc := *q
				c = &cc
				return true
			}
		}
		return false
	})
	return c
}

// The wizard opens by itself only while root's window is open and nobody
// has finished or left it: an upgraded server has no window.
func TestSetupOpensOnlyOnANewMachine(t *testing.T) {
	_, h := setupServer(t, false)
	if v := view(t, h); v.Open || v.State != "" {
		t.Errorf("a machine in use: %+v", v)
	}
	_, h = setupServer(t, true)
	if v := view(t, h); !v.Open || v.State != "pending" || !slices.Contains(v.Pages.Can, "git") {
		t.Errorf("a new machine: %+v", v)
	}
	if w := do(h, "POST", "/api/setup/leave", "", ownerPost); w.Code != http.StatusNoContent {
		t.Fatalf("leave: %d", w.Code)
	}
	if v := view(t, h); v.Open || v.State != "left" {
		t.Errorf("left: %+v", v)
	}
}

func TestSetupNeedsSigningIn(t *testing.T) {
	_, h := setupServer(t, true)
	for _, r := range []string{"GET /api/setup", "PUT /api/setup/draft", "POST /api/setup/apply", "POST /api/setup/leave", "POST /api/setup/retry", "POST /api/setup/tailscale"} {
		m, p, _ := strings.Cut(r, " ")
		if w := do(h, m, p, "{}", map[string]string{"X-Cirrus-Request": "1"}); w.Code != http.StatusForbidden {
			t.Errorf("%s without a login: %d", r, w.Code)
		}
	}
	if w := do(h, "POST", "/api/setup/apply", "{}", owner); w.Code != http.StatusForbidden {
		t.Errorf("cross-site apply: %d", w.Code)
	}
}

func TestSetupRefusesBadPlans(t *testing.T) {
	_, shut := setupServer(t, false)
	_, open := setupServer(t, true)
	for name, tc := range map[string]struct {
		h    http.Handler
		body string
	}{
		"page, window closed": {shut, `{"host":{"pages":["terminal"]}}`},
		"unknown page":        {open, `{"host":{"pages":["root"]}}`},
		"unknown field":       {open, `{"host":{"path":"/etc"}}`},
		"sleep in single":     {open, `{"host":{"sleep":30}}`},
		"odd keep":            {open, `{"host":{"keep":1}}`},
		"builds alone":        {open, `{"host":{"pages":["builds"]}}`},
		"name":                {open, `{"panel":{"name":"<b>x</b>"}}`},
		"assistant, no key":   {open, `{"panel":{"assistant":"logs"}}`},
		"unknown app":         {open, `{"apps":[{"app":"nonesuch"}]}`},
	} {
		if w := do(tc.h, "POST", "/api/setup/apply", tc.body, ownerPost); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
}

func TestSetupApplies(t *testing.T) {
	s, h := setupServer(t, true)
	if w := do(h, "PUT", "/api/setup/draft", `{"step":3}`, ownerPost); w.Code != http.StatusNoContent {
		t.Fatalf("draft: %d", w.Code)
	}
	if v := view(t, h); string(v.Draft) != `{"step":3}` {
		t.Errorf("draft %s", v.Draft)
	}
	body := `{"panel":{"name":"Attic box","updateCheck":"off"},"host":{"keep":14,"pages":["git"]},"apps":[{"app":"jellyfin","name":"Jellyfin","options":""}]}`
	if w := do(h, "POST", "/api/setup/apply", body, ownerPost); w.Code != http.StatusAccepted {
		t.Fatalf("apply: %d %s", w.Code, w.Body)
	}
	c := nextCommand(t, s)
	q, err := hostsetup.Decode(c.Args["settings"])
	if c.Action != "setup_apply" || err != nil || !q.Finish || *q.Keep != 14 || !slices.Equal(*q.Pages, []string{"git"}) {
		t.Fatalf("to the server: %+v %+v %v", c, q, err)
	}
	if w := do(h, "POST", "/api/setup/apply", `{}`, ownerPost); w.Code != http.StatusConflict {
		t.Errorf("a second at once: %d", w.Code)
	}
	if v := view(t, h); v.Panel.Name != "Attic box" || v.Panel.UpdateCheck || !v.Open || v.Draft != nil {
		t.Errorf("panel settings: %+v", v)
	}
	s.queue.Complete(c.ID, true, nil, "")
	reportSetup(t, s, snapshot.Job{ID: c.ID, State: "running", Step: "Applying the settings"})
	eventually(t, "the job's step", func() bool { return view(t, h).Run.Steps[1].Detail == "Applying the settings" })
	reportSetup(t, s, snapshot.Job{ID: c.ID, State: "failed", Error: "no room"})

	// A failure doesn't stop the app, and can be tried again.
	c = nextCommand(t, s)
	if c.Action != "app_install" || c.Args["app"] != "jellyfin" || c.Undo == nil {
		t.Fatalf("app: %+v", c)
	}
	s.queue.Complete(c.ID, true, nil, "")
	reportSetup(t, s, snapshot.Job{ID: c.ID, State: "done"})
	eventually(t, "the end", func() bool { return view(t, h).Run.Finished != nil })
	v := view(t, h)
	if !v.Run.Failed || v.State == "done" || v.Run.Steps[1].Error != "no room" || v.Run.Steps[2].State != "done" {
		t.Errorf("after a failure: %+v", v.Run)
	}
	eventually(t, "a retry", func() bool { return do(h, "POST", "/api/setup/retry", "", ownerPost).Code == http.StatusAccepted })
	c = nextCommand(t, s)
	if c.Action != "setup_apply" {
		t.Fatalf("retried %s", c.Action)
	}
	s.queue.Complete(c.ID, true, nil, "")
	reportSetup(t, s, snapshot.Job{ID: c.ID, State: "done"})
	eventually(t, "done", func() bool { return view(t, h).State == "done" })
	if v := view(t, h); v.Open || v.Run.Failed {
		t.Errorf("after the retry: %+v", v)
	}
}

// Switching a page on restarts the gateway half-way: the next one goes on
// from the job the last one started, and doesn't start it twice.
func TestSetupResumesAfterRestart(t *testing.T) {
	s, h := setupServer(t, true)
	if w := do(h, "POST", "/api/setup/apply", `{"host":{"pages":["git"]}}`, ownerPost); w.Code != http.StatusAccepted {
		t.Fatalf("apply: %d %s", w.Code, w.Body)
	}
	c := nextCommand(t, s)
	eventually(t, "the job saved", func() bool { return s.setup.get().Run.Steps[0].Job == c.ID })
	s.Close()
	eventually(t, "the first gateway stops", func() bool { return s.setup.claim() })

	store, err := OpenStore(s.store.dir)
	if err != nil {
		t.Fatal(err)
	}
	next := NewServer(s.cfg, store, testPower(), s.web)
	t.Cleanup(next.Close)
	next.windowFile = s.windowFile
	next.ResumeSetup()
	reportSetup(t, next, snapshot.Job{ID: c.ID, State: "done"})
	eventually(t, "done", func() bool { return next.setupView().State == "done" })
	if len(next.queue.cmds) != 0 {
		t.Errorf("started again: %+v", next.queue.cmds[0])
	}
}

// In a split setup each machine gets its own pages, through its own helper.
func TestSetupSplit(t *testing.T) {
	cfg := testConfig()
	s, _ := newTestServerWith(t, cfg)
	t.Cleanup(s.Close)
	dir := t.TempDir()
	helper := filepath.Join(dir, "helper")
	until := strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
	window := hostsetup.Window(until, time.Now())
	gw, _ := json.Marshal(hostsetup.ParseStatus("CIRRUS_ROLE=gateway\n", window))
	script := "#!/bin/sh\necho \"$*\" >> " + dir + "/calls\ncase $1 in setup-status) echo '" + string(gw) + "' ;; *) echo '{\"output\":[]}' ;; esac\n"
	if err := os.WriteFile(helper, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	s.selfCmd, s.jobsDir = []string{helper}, dir
	poll := setupPoll
	setupPoll = 5 * time.Millisecond
	t.Cleanup(func() { setupPoll = poll })
	st := hostsetup.ParseStatus("CIRRUS_ROLE=server\nHOST_MODULES=\"sleep apps\"\n", window)
	if err := s.store.SaveSnapshot(snapshot.Snapshot{TakenAt: time.Now(), Setup: &st}); err != nil {
		t.Fatal(err)
	}
	pages := []string{"git", "builds", "files"}
	thirty := 30
	steps, err := s.planHost(hostsetup.Settings{Sleep: &thirty, Pages: &pages})
	if err != nil || len(steps) != 2 {
		t.Fatalf("%+v %v", steps, err)
	}
	server, _ := hostsetup.Decode(steps[0].Args["settings"])
	mine, _ := hostsetup.Decode(steps[1].Args["settings"])
	if !slices.Equal(*server.Pages, []string{"builds", "files"}) || !slices.Equal(*mine.Pages, []string{"git"}) || mine.Sleep != nil || !mine.Finish {
		t.Errorf("server %+v, gateway %+v", server, mine)
	}
	job, err := s.startHere(t.Context(), "owner@example.com", &steps[1])
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "calls"))
	if !strings.Contains(string(b), "setup-apply "+job+" "+steps[1].Args["settings"]) {
		t.Errorf("calls: %s", b)
	}
	now := time.Now()
	if err := writeFileJSON(filepath.Join(dir, job+".json"), appjob.Status{Job: job, Action: "setup", State: "done", Started: now}); err != nil {
		t.Fatal(err)
	}
	steps[1].Job = job
	if err := s.awaitJob(t.Context(), "", &steps[1], func() {}); err != nil {
		t.Errorf("gateway job: %v", err)
	}
}

func TestSigninFromThePanel(t *testing.T) {
	_, h := setupServer(t, false)
	if w := do(h, "POST", "/api/setup/tailscale", "", ownerPost); w.Code != http.StatusConflict {
		t.Errorf("with no window: %d", w.Code)
	}
	s, h := setupServer(t, true)
	if w := do(h, "POST", "/api/setup/tailscale", "", ownerPost); w.Code != http.StatusAccepted {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	c := nextCommand(t, s)
	link := "https://login.tailscale.com/a/1b2c3d"
	reportSetup(t, s, snapshot.Job{ID: c.ID, State: "running", Step: "Waiting for you to sign in", Detail: link})
	v := s.signinView()
	if v.State != "waiting" || v.Link != link || !strings.HasPrefix(v.QR, "<svg") {
		t.Errorf("waiting: %+v", v)
	}
	// Asking again shows the same link instead of starting another.
	if w := do(h, "POST", "/api/setup/tailscale", "", ownerPost); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), link) {
		t.Errorf("again: %d %s", w.Code, w.Body)
	}
	reportSetup(t, s, snapshot.Job{ID: c.ID, State: "failed", Error: "not logged in"})
	if v := s.signinView(); v.State != "failed" || v.Error != "not logged in" {
		t.Errorf("failed: %+v", v)
	}
}

func TestAssistantLevel(t *testing.T) {
	cfg := testConfig()
	cfg.Assistant = AssistantConfig{Provider: "ollama", Name: "Ollama", Base: "http://127.0.0.1:1", Model: "m"}
	s, h := newTestServerWith(t, cfg)
	if s.assistantLevel() != "logs" {
		t.Errorf("default %s", s.assistantLevel())
	}
	if err := s.savePanelSettings(PanelSettings{Assistant: "off"}); err != nil {
		t.Fatal(err)
	}
	if w := do(h, "POST", "/api/assistant", `{"messages":[{"role":"user","text":"hi"}]}`, ownerPost); w.Code != http.StatusForbidden {
		t.Errorf("asked while off: %d", w.Code)
	}
}

// Accounts are made together or not at all, and a first password is never
// written into the saved run.
func TestSetupPeople(t *testing.T) {
	s, h := setupServer(t, true)
	bad := `{"people":{"add":[{"id":"sam","role":"member"},{"id":"Not OK"}]}}`
	if w := do(h, "POST", "/api/setup/apply", bad, ownerPost); w.Code != http.StatusBadRequest {
		t.Fatalf("a bad name: %d %s", w.Code, w.Body)
	}
	if _, ok := s.people.Get("sam"); ok || s.setup.get().Run != nil {
		t.Fatal("half of a refused plan was carried out")
	}
	good := `{"people":{"add":[{"id":"sam","role":"member","password":"correct horse battery"},{"id":"morgan","role":"viewer"}],
		"rules":{"tailscale":true,"password":true,"twoStep":"admins","where":"home","wrong":"1h","stayHours":12,"askNew":false}},"panel":{"updateCheck":"off"}}`
	if w := do(h, "POST", "/api/setup/apply", good, ownerPost); w.Code != http.StatusAccepted {
		t.Fatalf("apply: %d %s", w.Code, w.Body)
	}
	if p, ok := s.people.Get("sam"); !ok || p.Password == "" || !p.MustChange || s.people.Rules().Wrong != "1h" {
		t.Errorf("sam %+v, rules %+v", p, s.people.Rules())
	}
	c := nextCommand(t, s)
	b, _ := os.ReadFile(s.setup.path)
	if strings.Contains(string(b), "correct horse") {
		t.Error("the password was saved with the run")
	}
	s.queue.Complete(c.ID, true, nil, "")
	reportSetup(t, s, snapshot.Job{ID: c.ID, State: "done"})
	eventually(t, "done", func() bool { return view(t, h).State == "done" })
	if n := len(view(t, h).Run.Steps); n != 4 { // accounts, rules, panel, close the window
		t.Errorf("%d steps", n)
	}
}

// Setup, and the sign-in link in its jobs, are for owners alone.
func TestSetupOwnersOnly(t *testing.T) {
	s, h := setupServer(t, true)
	login, role, id := "sam@example.com", "admin", "sam"
	if _, err := s.AddPerson("owner@example.com", PersonEdit{ID: id, Role: &role, Tailscale: &login}); err != nil {
		t.Fatal(err)
	}
	sam := map[string]string{"Tailscale-User-Login": login, "X-Cirrus-Request": "1"}
	for _, r := range []string{"GET /api/setup", "PUT /api/setup/draft", "POST /api/setup/apply", "POST /api/setup/tailscale", "GET /api/setup/tailscale"} {
		m, p, _ := strings.Cut(r, " ")
		if w := do(h, m, p, "{}", sam); w.Code != http.StatusForbidden {
			t.Errorf("%s as an admin: %d", r, w.Code)
		}
	}
	reportSetup(t, s, snapshot.Job{ID: "aaaa1111", Action: "tailscale", State: "running", Detail: "https://login.tailscale.com/a/1b2c3d"}, snapshot.Job{ID: "bbbb1111", Action: "install", State: "running"})
	w := do(h, "GET", "/api/state", "", sam)
	if strings.Contains(w.Body.String(), "login.tailscale.com") || !strings.Contains(w.Body.String(), "bbbb1111") {
		t.Errorf("an admin's state: %s", w.Body)
	}
}
