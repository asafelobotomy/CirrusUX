package gateway

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"cirrusux/internal/githost"
)

// gitFromEnv reads the Git hosting settings.
func (c *Config) gitFromEnv() error {
	c.Git = os.Getenv("CIRRUS_GIT") == "1"
	c.GitImportPrivate = os.Getenv("CIRRUS_GIT_IMPORT_PRIVATE") == "1"
	c.GitCheckDays = max(envInt("CIRRUS_GIT_CHECK_DAYS", 7), 0)
	c.GitDir = env("CIRRUS_GIT_DIR", filepath.Join(c.DataDir, "git"))
	switch v := env("CIRRUS_GIT_SANDBOX", "on"); v {
	case "on", "off":
		c.GitNoSandbox = v == "off"
	default:
		return fmt.Errorf("CIRRUS_GIT_SANDBOX is on or off, not %q", v)
	}
	mb, err := strconv.Atoi(env("CIRRUS_GIT_MAX_PUSH_MB", "1024"))
	if err != nil || mb < 1 {
		return fmt.Errorf("CIRRUS_GIT_MAX_PUSH_MB must be a whole number of megabytes, 1 or more")
	}
	c.GitMaxPush = int64(mb) << 20
	if raw := os.Getenv("CIRRUS_GIT_URL"); raw != "" {
		u, err := url.Parse(strings.TrimSuffix(raw, "/"))
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil {
			return fmt.Errorf("CIRRUS_GIT_URL must be an address like https://homeserver.example.ts.net, without a path")
		}
		c.GitURL = u.String()
	}
	return nil
}

// openGit starts Git hosting, or logs why it stays off.
func (s *Server) openGit() {
	cfg := s.cfg
	h, err := githost.New(cfg.GitDir, filepath.Join(cfg.DataDir, "git-home"))
	if err != nil {
		slog.Error("git hosting is off", "code", githost.CodeOff, "err", err)
		return
	}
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
	s.builds.exists = h.Exists
	s.buildSettings = openBuildSettings(filepath.Join(cfg.DataDir, "build-settings.json"))
	s.tagWaits = openTagWaits(filepath.Join(cfg.DataDir, "git-tag-waits.json"))
	s.secrets, s.mirror = openSecrets(filepath.Join(cfg.DataDir, "build-secrets.json"), s.box), openMirror(filepath.Join(cfg.DataDir, "git-mirror.json"), s.box)
	s.webhooks = openWebhooks(filepath.Join(cfg.DataDir, "git-webhooks.json"), s.box)
	s.deps = openDeps(filepath.Join(cfg.DataDir, "git-deps.json"))
	s.signing = openSigningKeys(filepath.Join(cfg.DataDir, "git-signing-keys.json"))
	s.aurKey, s.aurClient = &aurKeyStore{dir: filepath.Join(cfg.DataDir, "aur"), box: s.box}, newAurClient(cfg.GitImportPrivate)
	if cfg.GitNoSandbox {
		h.NoSandbox()
	}
	if ok, why := h.Sandboxed(); !ok {
		slog.Warn("git runs without its sandbox (docs/GIT.md)", "why", why)
	}
}

// gitNoSandbox says why git runs without its sandbox, "" when it has it.
func (s *Server) gitNoSandbox() string {
	if s.git == nil {
		return ""
	}
	_, why := s.git.Sandboxed()
	return why
}
