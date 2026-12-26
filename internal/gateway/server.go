// Package gateway serves the panel. It serves the web UI, caches the
// agent's snapshots, tracks power state, wakes a sleeping server and hosts
// the assistant (PLAN §3.1).
package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"cirrusux/internal/githost"
	"cirrusux/internal/hostsetup"
	"cirrusux/internal/people"
	"cirrusux/internal/registry"
	"cirrusux/internal/snapshot"
	"cirrusux/internal/version"
)

func init() {
	// Go doesn't know the web app manifest type; browsers want it exact.
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

type Server struct {
	cfg   Config
	store *Store
	power *Power
	// models are the chat's model connections (models.go); modelHTTP
	// replaces the client that reaches them in tests.
	models    *modelStore
	modelHTTP *http.Client
	// chats are the saved conversations (chat_store.go).
	chats *chatStore
	// reports are the bugs models reported (model_reports.go).
	reports *reportStore
	// modelUse is each question to a model (model_use.go), and OwnLog the
	// gateway's log as the panel shows it (own_log.go); main sets it.
	modelUse *modelUseStore
	OwnLog   *OwnLog
	refusals refusedCounts // refused.go
	arrivals *arrivals     // nil: not noted
	// mcp are the connected apps (mcp_store.go), mcpAsks those waiting to be
	// let in, and running the commands they have going; mcpCmd replaces ssh
	// in tests.
	mcp     *mcpStore
	cli     *cliStore // the command line tool's keys (cli.go)
	mcpAsks mcpAsks
	running runningCommands
	mcpCmd  func(account, command string) []string
	web     fs.FS
	queue   *Queue
	// registry answers update checks; tests replace it.
	registry *registry.Client
	// storeClient fetches CirrusStore catalogues; tests replace it.
	storeClient *http.Client
	// previewClient fetches a source being checked before it is trusted
	// (cirrusstore_client.go); tests replace it.
	previewClient *http.Client
	// git is Git hosting, nil when off (docs/GIT.md).
	git       *githost.Host
	files     *fileStore
	gitPeople *gitPeople
	// pullWaitMu is held while waiting merges are moved on, and
	// pullWaiting names the repositories that have one (pulls_wait.go).
	pullWaitMu  sync.Mutex
	pullWaiting sync.Map
	gitTokens   *gitTokenStore
	// builds are Git hosting's builds (builds.go), nil when it is off.
	builds *buildStore
	// buildSettings are each repository's build choices (builds_auto.go).
	buildSettings *buildSettingsStore
	mirror        *mirrorStore // copies to GitHub (mirror.go)
	// notices are what went wrong (notices.go), and downSince when the
	// server was first seen not reporting (alerts.go, RunAlerts' own).
	notices            *noticeStore
	started, downSince time.Time
	usage              *usageHistory // usage_history.go
	gitHooks           string        // the folder of the push rules' hook; empty when it couldn't be written
	webhooks           *webhookStore // webhooks.go
	signing            *signingKeys  // git_signing.go
	deps               *depsStore    // deps.go
	// secrets are builds' secrets (builds_secrets.go).
	secrets *secretStore
	// ctx lives as long as the server; Close cancels it, and with it any
	// Git action still running.
	ctx  context.Context
	stop context.CancelFunc
	// checkingUpdates lets one update check run at a time.
	checkingUpdates sync.Mutex
	// refreshingStore lets one CirrusStore check run at a time.
	refreshingStore sync.Mutex
	// checkingRelease lets one check for a CirrusUX release run at a time.
	checkingRelease sync.Mutex
	// Where releases are looked up, this machine's install and jobs, and
	// how its root helper is reached (release.go); tests replace them.
	releaseURL, setupLink, jobsDir string
	selfCmd                        []string
	// panel is the panel's own settings (panel_settings.go).
	panel atomic.Pointer[PanelSettings]
	// setup is the first-launch setup (setup.go); windowFile is where root
	// opens it, and thisHost this machine's status in a split setup.
	setup      *setupStore
	windowFile string
	thisHost   selfStatus
	// zone is the time zone every stamp the gateway writes uses (CIRRUS_TZ).
	zone *time.Location
	// protocol is the agent protocol this gateway speaks; tests change it to
	// reach the "agent too old" branch.
	protocol int
	// terms are the open terminal sessions (terminal.go); termCmd replaces
	// ssh in tests.
	terms   terminals
	termCmd func(kind, user string) []string
	// local signs people in on the local address (local.go); nil when off.
	local *localAuth
	// people are the accounts and what each may do (may.go).
	people *people.Store
	// tailscaleStatus asks this machine's Tailscale who is on the tailnet;
	// tests replace it, and development mode has none.
	tailscaleStatus func(context.Context) ([]byte, error)
}

// baseContext is the server's own lifetime, for work no request owns.
func (s *Server) baseContext() context.Context {
	if s.ctx == nil { // a Server built without NewServer
		return context.Background()
	}
	return s.ctx
}

// Close stops work the server started on its own. Call it on shutdown.
func (s *Server) Close() {
	s.countRefused(time.Now().Add(refusedFor))
	if s.stop != nil {
		s.stop()
	}
}

func NewServer(cfg Config, store *Store, power *Power, web fs.FS) *Server {
	s := &Server{zone: time.UTC, protocol: snapshot.Protocol, cfg: cfg, store: store, power: power, web: web, queue: NewQueue(), registry: &registry.Client{}, storeClient: newStoreClient()}
	s.ctx, s.stop = context.WithCancel(context.Background())
	s.previewClient = newPreviewClient(cfg.StorePreviewPrivate)
	s.newReleaseDefaults()
	s.loadPanelSettings()
	s.setup, s.windowFile = openSetup(store.dir), hostsetup.WindowFile
	if cfg.Dev { // the demo's window: write a time there to see the first launch
		s.windowFile = filepath.Join(store.dir, "setup-window")
	}
	s.files = openFiles(filepath.Join(cfg.DataDir, "file-transfers.json"))
	s.warnOpenHosts()
	if cfg.TZ != nil {
		s.zone = cfg.TZ
		store.zone = cfg.TZ
	}
	s.queue.open(filepath.Join(store.dir, "queue.json"), s.recordCommand)
	s.openPeople()
	if !cfg.Dev {
		s.tailscaleStatus = tailscaleStatus
	}
	s.models = openModels(filepath.Join(cfg.DataDir, "models.json"))
	s.chats = openChats(filepath.Join(cfg.DataDir, "chat"))
	s.reports, s.modelUse = openReports(reportsPath(cfg.DataDir)), openModelUse(cfg.DataDir)
	s.mcp = openMCP(filepath.Join(cfg.DataDir, "mcp.json"))
	s.usage = openUsage(filepath.Join(cfg.DataDir, "usage.jsonl"))
	s.notices, s.started = openNotices(filepath.Join(cfg.DataDir, "notices.json")), time.Now()
	s.cli = openCLI(filepath.Join(cfg.DataDir, "cli.json"))
	if cfg.Git {
		h, err := githost.New(cfg.GitDir, filepath.Join(cfg.DataDir, "git-home"))
		if err != nil {
			slog.Error("git hosting is off", "code", githost.CodeOff, "err", err)
		} else {
			h.AllowPrivateImport = cfg.GitImportPrivate
			s.gitHooks = os.DevNull
			if exe, err := os.Executable(); err != nil {
				slog.Warn("push rules are off: the gateway's own program wasn't found", "err", err)
			} else if dir, err := h.InstallHooks(exe); err != nil {
				slog.Warn("push rules are off: the hook couldn't be written", "err", err)
			} else {
				s.gitHooks = dir
			}
			s.git, s.gitTokens = h, openGitTokens(filepath.Join(cfg.DataDir, "git-tokens.json"))
			s.gitPeople = openGitPeople(filepath.Join(cfg.DataDir, "git-people.json"))
			s.builds = openBuilds(filepath.Join(cfg.DataDir, "builds"))
			s.buildSettings = openBuildSettings(filepath.Join(cfg.DataDir, "build-settings.json"))
			s.secrets, s.mirror = openSecrets(filepath.Join(cfg.DataDir, "build-secrets.json")), openMirror(filepath.Join(cfg.DataDir, "git-mirror.json"))
			s.webhooks = openWebhooks(filepath.Join(cfg.DataDir, "git-webhooks.json"))
			s.deps = openDeps(filepath.Join(cfg.DataDir, "git-deps.json"))
			s.signing = openSigningKeys(filepath.Join(cfg.DataDir, "git-signing-keys.json"))
		}
	}
	if s.local != nil && s.local.sharedTag() != "" && s.local.shared() == "" {
		s.dropShared() // it was switched off by a version that kept them, or with Git hosting off
	}
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /agent/snapshot", s.agentOnly(s.agentSnapshot))
	mux.HandleFunc("GET /agent/commands", s.agentOnly(s.agentCommands))
	mux.HandleFunc("POST /agent/results", s.agentOnly(s.agentResults))

	apiMux := http.NewServeMux()
	api := routes{apiMux, s} // each route behind what may.go says it needs
	api.HandleFunc("GET /api/me", s.me)
	api.HandleFunc("GET /api/state", s.state)
	api.HandleFunc("POST /api/wake", s.wake)
	api.HandleFunc("GET /api/ui", s.getUI)
	api.HandleFunc("PUT /api/ui", s.putUI)
	api.HandleFunc("GET /api/changelog", s.changelog)
	api.HandleFunc("GET /api/changelog/{id}", s.getFullCommand)
	api.HandleFunc("GET /api/gateway-log", s.getOwnLog)
	api.HandleFunc("GET /api/model-use", s.getModelUse)
	api.HandleFunc("POST /api/actions", s.postAction)
	api.HandleFunc("GET /api/actions/{id}", s.getAction)
	api.HandleFunc("GET /api/actions", s.listActions)
	api.HandleFunc("POST /api/actions/check", s.checkAction)
	api.HandleFunc("GET /api/digest", s.getDigest)
	api.HandleFunc("GET /api/usage", s.getUsage)
	api.HandleFunc("GET /api/wallpaper", s.getWallpaper)
	api.HandleFunc("PUT /api/wallpaper", s.putWallpaper)
	api.HandleFunc("POST /api/assistant", s.askAssistant)
	api.HandleFunc("GET /api/model-reports", s.getModelReports)
	api.HandleFunc("GET /api/catalogue", s.getCatalogue)
	api.HandleFunc("GET /api/store", s.getStore)
	api.HandleFunc("POST /api/store/refresh", s.refreshStore)
	api.HandleFunc("POST /api/store/preview", s.previewSource)
	api.HandleFunc("POST /api/apps/preview", s.previewApp)
	api.HandleFunc("POST /api/apps/pin", s.pinImage)
	api.HandleFunc("GET /api/updates", s.getUpdates)
	api.HandleFunc("POST /api/updates/check", s.checkUpdates)
	api.HandleFunc("GET /api/release", s.getRelease)
	api.HandleFunc("POST /api/release/check", s.postReleaseCheck)
	s.modelRoutes(api)
	s.chatRoutes(api)
	s.setupRoutes(api)
	s.gitRoutes(api)
	s.terminalRoutes(api)
	s.noticeRoutes(api)
	s.buildRoutes(mux, api)
	s.fileRoutes(mux, api)
	s.peopleRoutes(api)
	s.mcpRoutes(mux, api)
	s.cliRoutes(mux, apiMux, api)
	// Everything that believes an identity header first checks the name it
	// was asked for (hosts.go); /agent/ has its own token instead.
	mux.Handle("/api/", s.hostGate(s.auth(apiMux)))
	if s.git != nil {
		mux.Handle("/git/", s.hostGate(http.HandlerFunc(s.gitHTTP)))
	}

	mux.Handle("/", s.hostGate(s.auth(http.HandlerFunc(s.static))))
	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// ---- API ----

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	c := s.cfg
	a := accessOf(r)
	writeJSON(w, map[string]any{
		"user": a.ID, "name": a.Name, "role": a.Role, "may": levelsOf(a), "folders": a.Folders, "cannot": s.refusedTo(a), "dev": c.Dev, "version": version.String(),
		"server": s.serverName(), "serverHost": c.ServerHost, "gateway": c.GatewayName,
		"setup": c.Setup, "tz": c.TZName, "wake": s.power.CanWake(), "wakeVia": c.Wake,
		"assistant": map[string]any{"enabled": s.assistantLevel() != "off", "name": s.assistantName(), "logs": s.assistantLevel() == "logs"},
		"git":       s.git != nil,
		"terminal":  c.Terminal.On,
		// Signed in with the local address's password: the panel offers to sign out.
		"local": viaLocal(r),
		// The panel is for one person, so nothing about others is offered.
		"onePerson": s.people.One,
	})
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	a := accessOf(r)
	snap := viewFor(a, s.store.Snapshot())
	unread := 0
	if a.Owner() {
		unread = s.notices.view().Unread
	}
	writeJSON(w, map[string]any{
		"unread":   unread,
		"now":      time.Now(),
		"power":    s.power.View(time.Now(), snap),
		"snapshot": snap,
		"compat":   compatOf(s.protocol, snap),
	})
}

func (s *Server) wake(w http.ResponseWriter, r *http.Request) {
	if code, err := s.wakeServer(userOf(r), via(r.Context())+suggested(r)); err != nil {
		http.Error(w, err.Error(), code)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// wakeServer sends the wake, or says why not, with the HTTP status for
// that. note goes after what the log says.
func (s *Server) wakeServer(who, note string) (int, error) {
	if !s.power.CanWake() {
		return http.StatusNotImplemented, errors.New("no wake method is set up (CIRRUS_WAKE)")
	}
	v := s.power.View(time.Now(), s.store.Snapshot())
	if v.State == "awake" {
		return http.StatusConflict, errors.New(s.serverName() + " is already awake")
	}
	failed := func(err error) {
		s.record(AuditEntry{Who: who, What: "Wake of " + s.serverName() + " (failed)", Result: err.Error()})
	}
	if !s.power.Wake(failed) {
		return http.StatusConflict, errors.New("a wake is already in progress")
	}
	s.record(AuditEntry{Who: who, What: "Sent a wake to " + s.serverName() + note})
	return 0, nil
}

// record writes one action to the audit log and, if configured, the admin
// box's CHANGELOG.md.
func (s *Server) record(e AuditEntry) {
	e.At = time.Now()
	if err := s.store.Audit(e); err != nil {
		slog.Error("audit", "err", err)
	}
	s.appendChangelog(e)
}

func (s *Server) appendChangelog(e AuditEntry) {
	if s.cfg.Changelog == "" {
		return
	}
	e.At = time.Now()
	if err := appendChangelog(s.zone, s.cfg.Changelog, e); err != nil {
		slog.Error("changelog", "err", err)
	}
}

func (s *Server) changelog(w http.ResponseWriter, r *http.Request) {
	n := 100
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 {
		n = min(v, 1000) // the Activity page asks for more than the pages that show the latest few
	}
	writeJSON(w, s.auditFor(accessOf(r), n))
}

// ---- static UI ----

func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if p == "" {
		p = "index.html"
	}
	if _, err := fs.Stat(s.web, p); err != nil {
		p = "index.html" // client-side routes
	}
	if strings.HasPrefix(p, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFileFS(w, r, s.web, p)
}

func writeJSON(w http.ResponseWriter, v any) {
	writeJSONStatus(w, http.StatusOK, v)
}

func writeJSONStatus(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
