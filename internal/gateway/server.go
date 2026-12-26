// Package gateway serves the panel. It serves the web UI, caches the
// agent's snapshots, tracks power state, wakes a sleeping server and hosts
// the assistant (PLAN §3.1).
package gateway

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"cirrusux/internal/assistant"
	"cirrusux/internal/githost"
	"cirrusux/internal/hostsetup"
	"cirrusux/internal/registry"
	"cirrusux/internal/snapshot"
	"cirrusux/internal/version"
)

func init() {
	// Go doesn't know the web app manifest type; browsers want it exact.
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

type Server struct {
	cfg       Config
	store     *Store
	power     *Power
	assistant *assistant.Client
	web       fs.FS
	queue     *Queue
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
	gitTokens *gitTokenStore
	// builds are Git hosting's builds (builds.go), nil when it is off.
	builds *buildStore
	// buildSettings are each repository's build choices (builds_auto.go).
	buildSettings *buildSettingsStore
	mirror        *mirrorStore // copies to GitHub (mirror.go)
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
	// opens it, and own is this machine's status in a split setup.
	setup      *setupStore
	windowFile string
	own        selfStatus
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
	if cfg.Local.On() {
		s.local = newLocalAuth(cfg.Local, cfg.DataDir)
	}
	if cfg.AssistantEnabled() {
		a := cfg.Assistant
		s.assistant = &assistant.Client{Base: a.Base, Model: a.Model, Key: a.Key}
	}
	if cfg.Git {
		h, err := githost.New(cfg.GitDir, filepath.Join(cfg.DataDir, "git-home"))
		if err != nil {
			slog.Error("git hosting is off", "code", githost.CodeOff, "err", err)
		} else {
			h.AllowPrivateImport = cfg.GitImportPrivate
			s.git, s.gitTokens = h, openGitTokens(filepath.Join(cfg.DataDir, "git-tokens.json"))
			s.gitPeople = openGitPeople(filepath.Join(cfg.DataDir, "git-people.json"))
			s.builds = openBuilds(filepath.Join(cfg.DataDir, "builds"))
			s.buildSettings = openBuildSettings(filepath.Join(cfg.DataDir, "build-settings.json"))
			s.secrets, s.mirror = openSecrets(filepath.Join(cfg.DataDir, "build-secrets.json")), openMirror(filepath.Join(cfg.DataDir, "git-mirror.json"))
		}
	}
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /agent/snapshot", s.agentOnly(s.agentSnapshot))
	mux.HandleFunc("GET /agent/commands", s.agentOnly(s.agentCommands))
	mux.HandleFunc("POST /agent/results", s.agentOnly(s.agentResults))

	api := http.NewServeMux()
	api.HandleFunc("GET /api/me", s.me)
	api.HandleFunc("GET /api/state", s.state)
	api.HandleFunc("POST /api/wake", s.wake)
	api.HandleFunc("GET /api/ui", s.getUI)
	api.HandleFunc("PUT /api/ui", s.putUI)
	api.HandleFunc("GET /api/changelog", s.changelog)
	api.HandleFunc("POST /api/actions", s.postAction)
	api.HandleFunc("GET /api/actions/{id}", s.getAction)
	api.HandleFunc("GET /api/digest", s.getDigest)
	api.HandleFunc("GET /api/wallpaper", s.getWallpaper)
	api.HandleFunc("PUT /api/wallpaper", s.putWallpaper)
	api.HandleFunc("POST /api/assistant", s.askAssistant)
	api.HandleFunc("GET /api/catalogue", s.getCatalogue)
	api.HandleFunc("GET /api/store", s.getStore)
	api.HandleFunc("POST /api/store/refresh", s.refreshStore)
	api.HandleFunc("POST /api/store/preview", s.previewSource)
	api.HandleFunc("POST /api/apps/preview", s.previewApp)
	api.HandleFunc("GET /api/updates", s.getUpdates)
	api.HandleFunc("POST /api/updates/check", s.checkUpdates)
	api.HandleFunc("GET /api/release", s.getRelease)
	api.HandleFunc("POST /api/release/check", s.postReleaseCheck)
	s.setupRoutes(api)
	s.gitRoutes(api)
	s.terminalRoutes(api)
	s.buildRoutes(mux, api)
	s.fileRoutes(mux, api)
	// Everything that believes an identity header first checks the name it
	// was asked for (hosts.go); /agent/ has its own token instead.
	mux.Handle("/api/", s.hostGate(s.auth(api)))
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

// ---- agent ----

// agentOnly requires the agent's token on /agent/ endpoints.
func (s *Server) agentOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.cfg.AgentToken)) != 1 {
			http.Error(w, "bad token", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *Server) agentSnapshot(w http.ResponseWriter, r *http.Request) {
	var snap snapshot.Snapshot
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&snap); err != nil || snap.TakenAt.IsZero() {
		http.Error(w, "bad snapshot", http.StatusBadRequest)
		return
	}
	// Trust the gateway's clock over the agent's for freshness.
	if d := time.Since(snap.TakenAt); d < -time.Minute || d > time.Minute {
		slog.Warn("agent clock differs", "by", d.Round(time.Second))
		snap.TakenAt = time.Now()
	}
	s.noteNetReverted(&snap)
	if err := s.store.SaveSnapshot(snap); err != nil {
		slog.Error("save snapshot", "err", err)
		http.Error(w, "store failed", http.StatusInternalServerError)
		return
	}
	s.dispatchBuilds()
	w.WriteHeader(http.StatusNoContent)
}

// ---- API ----

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	c := s.cfg
	writeJSON(w, map[string]any{
		"user": userOf(r), "dev": c.Dev, "version": version.String(),
		"server": s.serverName(), "serverHost": c.ServerHost, "gateway": c.GatewayName,
		"setup": c.Setup, "tz": c.TZName, "wake": s.power.CanWake(), "wakeVia": c.Wake,
		"assistant": map[string]any{"enabled": s.assistantLevel() != "off", "name": c.Assistant.Name, "logs": s.assistantLevel() == "logs"},
		"git":       s.git != nil,
		"terminal":  c.Terminal.On,
		// Signed in with the local address's password: the panel offers to sign out.
		"local": viaLocal(r),
	})
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	snap := s.store.Snapshot()
	writeJSON(w, map[string]any{
		"now":      time.Now(),
		"power":    s.power.View(time.Now(), snap),
		"snapshot": snap,
		"compat":   compatOf(s.protocol, snap),
	})
}

func (s *Server) wake(w http.ResponseWriter, r *http.Request) {
	if !s.power.CanWake() {
		http.Error(w, "no wake method is set up (CIRRUS_WAKE)", http.StatusNotImplemented)
		return
	}
	v := s.power.View(time.Now(), s.store.Snapshot())
	if v.State == "awake" {
		http.Error(w, s.serverName()+" is already awake", http.StatusConflict)
		return
	}
	who := userOf(r)
	failed := func(err error) {
		s.record(AuditEntry{Who: who, What: "Wake of " + s.serverName() + " (failed)", Result: err.Error()})
	}
	if !s.power.Wake(failed) {
		http.Error(w, "a wake is already in progress", http.StatusConflict)
		return
	}
	s.record(AuditEntry{Who: who, What: "Sent a wake to " + s.serverName()})
	w.WriteHeader(http.StatusAccepted)
}

// record writes one action to the audit log and, if configured, the admin
// box's CHANGELOG.md.
func (s *Server) record(e AuditEntry) {
	e.At = time.Now()
	if err := s.store.Audit(e); err != nil {
		slog.Error("audit", "err", err)
	}
	if s.cfg.Changelog != "" {
		if err := appendChangelog(s.zone, s.cfg.Changelog, e); err != nil {
			slog.Error("changelog", "err", err)
		}
	}
}

func (s *Server) changelog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.store.RecentAudit(100))
}

func (s *Server) getUI(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.store.UI())
}

func (s *Server) putUI(w http.ResponseWriter, r *http.Request) {
	var body struct {
		BaseVersion int             `json:"baseVersion"`
		Data        json.RawMessage `json:"data"`
	}
	// Settings and boards only; the wallpaper image has its own endpoint.
	// The limit still allows a wallpaper inlined by an older version.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&body); err != nil || !json.Valid(body.Data) {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	doc, err := s.store.SaveUI(body.BaseVersion, body.Data)
	if errors.Is(err, ErrConflict) {
		writeJSONStatus(w, http.StatusConflict, doc)
		return
	}
	if err != nil {
		http.Error(w, "save failed", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]int{"version": doc.Version})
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
