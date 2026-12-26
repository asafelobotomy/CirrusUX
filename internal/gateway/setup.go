package gateway

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"cirrusux/internal/hostsetup"
)

// The panel's first-launch setup (docs/SETUP.md). It opens by itself only
// on a machine where `cirrusux-setup init` has just opened the setup
// window; anyone may run it again from Settings. Nothing changes until the
// last step, which goes through setup_run.go. Only owners reach these
// routes, and nobody reaches them without signing in.

// setupState is setup.json.
type setupState struct {
	// State: "" (never opened), left (finish later) or done.
	State string `json:"state,omitempty"`
	// Draft is the wizard's own notes for "finish later". The gateway
	// doesn't read it, and the wizard keeps passwords out of it.
	Draft json.RawMessage `json:"draft,omitempty"`
	Run   *setupRun       `json:"run,omitempty"`
	// Signin is the last Tailscale sign-in started here.
	Signin *signinJob `json:"signin,omitempty"`
}

// setupStore keeps setup.json. Every change goes through update.
type setupStore struct {
	mu   sync.Mutex
	path string
	st   setupState
	// running: a runner goroutine works through st.Run.
	running bool
}

func openSetup(dir string) *setupStore {
	s := &setupStore{path: filepath.Join(dir, "setup.json")}
	_ = readFileJSON(s.path, &s.st)
	return s
}

func (s *setupStore) get() setupState {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.st
	if st.Run != nil {
		run := *st.Run
		run.Steps = slices.Clone(run.Steps)
		st.Run = &run
	}
	return st
}

func (s *setupStore) update(f func(*setupState)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&s.st)
	return writeFileJSON(s.path, s.st)
}

// SetupView is GET /api/setup.
type SetupView struct {
	// Open: show the wizard by itself. State is as setupState's, or pending.
	Open  bool   `json:"open"`
	State string `json:"state"`
	// Server is how the server is set up, nil until it has reported.
	Server *hostsetup.Status `json:"server"`
	// Gateway is this machine's, in a split setup.
	Gateway *hostsetup.Status `json:"gateway,omitempty"`
	// Pages are the optional pages there are, those that are on, and those
	// that can be switched on now.
	Pages  pagesView     `json:"pages"`
	Panel  panelView     `json:"panel"`
	Signin tailscaleView `json:"tailscale"`
	// Reopen is what to type on a machine to switch pages on after setup.
	Reopen string          `json:"reopen"`
	Draft  json.RawMessage `json:"draft,omitempty"`
	Run    *setupRun       `json:"run,omitempty"`
}

type pagesView struct {
	On  []string `json:"on"`
	Can []string `json:"can"`
	// Closed: the machines whose setup window is closed (server, gateway).
	Closed []string `json:"closed"`
}

type panelView struct {
	Name        string `json:"name"`
	UpdateCheck bool   `json:"updateCheck"`
	Assistant   string `json:"assistant"`
	// AssistantReady: a provider and key are in gateway.env.
	AssistantReady bool   `json:"assistantReady"`
	AssistantName  string `json:"assistantName"`
}

func (s *Server) setupRoutes(api routes) {
	api.HandleFunc("GET /api/setup", s.getSetup)
	api.HandleFunc("PUT /api/setup/draft", s.putSetupDraft)
	api.HandleFunc("POST /api/setup/leave", s.leaveSetup)
	api.HandleFunc("POST /api/setup/apply", s.applySetup)
	api.HandleFunc("POST /api/setup/retry", s.retrySetup)
	api.HandleFunc("GET /api/setup/tailscale", s.getSignin)
	api.HandleFunc("POST /api/setup/tailscale", s.startSignin)
}

func (s *Server) setupView() SetupView {
	st, now := s.setup.get(), time.Now()
	v := SetupView{State: st.State, Draft: st.Draft, Run: st.Run, Reopen: hostsetup.ReopenCommand,
		Pages: pagesView{On: []string{}, Can: []string{}, Closed: []string{}},
		Panel: panelView{Name: s.serverName(), UpdateCheck: s.updateCheck(), Assistant: s.assistantLevel(),
			AssistantReady: s.cfg.AssistantEnabled(), AssistantName: s.cfg.Assistant.Name},
		Signin: s.signinView(),
	}
	v.Server, v.Gateway = s.hostStatus()
	if st.State == "" && s.ownWindow(now) {
		v.State = "pending"
	}
	v.Open = v.State == "pending" || st.Run != nil && st.Run.Finished == nil
	each := func(name string, h *hostsetup.Status) {
		if h == nil || !h.Managed {
			return
		}
		v.Pages.On = append(v.Pages.On, h.Pages...)
		if !h.Open(now) {
			v.Pages.Closed = append(v.Pages.Closed, name)
			return
		}
		for _, p := range hostsetup.PagesFor(h.Role) {
			if p != "builds" || s.serverHasApps(v.Server) {
				v.Pages.Can = append(v.Pages.Can, p)
			}
		}
	}
	each("server", v.Server)
	each("gateway", v.Gateway)
	return v
}

func (s *Server) serverHasApps(h *hostsetup.Status) bool { return h != nil && h.Apps }

func (s *Server) getSetup(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.setupView()) }

// putSetupDraft keeps the wizard's unfinished answers on the gateway, so
// setup can go on from another device.
func (s *Server) putSetupDraft(w http.ResponseWriter, r *http.Request) {
	var draft map[string]json.RawMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&draft); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	b, _ := json.Marshal(draft)
	if err := s.setup.update(func(st *setupState) { st.Draft = b }); err != nil {
		http.Error(w, "save failed", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// leaveSetup is "Leave and finish later": the wizard stops opening by
// itself, and the window stays as it is.
func (s *Server) leaveSetup(w http.ResponseWriter, r *http.Request) {
	err := s.setup.update(func(st *setupState) {
		if st.State == "" {
			st.State = "left"
		}
	})
	if err != nil {
		http.Error(w, "save failed", http.StatusInternalServerError)
		return
	}
	s.startAssistantLow()
	w.WriteHeader(http.StatusNoContent)
}
