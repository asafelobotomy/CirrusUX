package gateway

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/people"
	"cirrusux/internal/seal"
	"cirrusux/internal/snapshot"
)

// The CirrusUX Vault (docs/SECRETS.md): every secret CirrusUX keeps, in one
// list. They stay where they are, each locked with the key of the part that
// uses it, so the panel can name root's but never open them. No route gives
// a value back, but for one: the password made for signing in to an app,
// which root's helper gives out a single time.

// The kinds of secret the gateway keeps, besides helperapi's.
const (
	vaultBuild   = "build"    // a repository's build secret
	vaultGitHub  = "github"   // a token for copies to GitHub
	vaultModel   = "model"    // a language model's key
	vaultWebhook = "webhook"  // a webhook's address or signing secret
	vaultNotices = "notices"  // the address notices go to
	vaultTwoStep = "two-step" // for codes from an authenticator
	vaultKey     = "key"      // a key CirrusUX made for itself
	vaultOther   = "other"
)

// VaultItem is one line of the Vault.
type VaultItem struct {
	helperapi.VaultSecret
	// Lost: it was locked with another key and can't be used.
	Lost bool `json:"lost,omitempty"`
}

func (s *Server) vaultRoutes(api routes) {
	api.HandleFunc("GET /api/vault", s.getVault)
	api.HandleFunc("POST /api/vault/apps/{app}/show", s.showLogin)
}

func (s *Server) getVault(w http.ResponseWriter, _ *http.Request) {
	items, err := s.ownSecrets()
	if err != nil {
		slog.Error("vault", "err", err)
		http.Error(w, "Some stored secrets couldn't be listed. The panel's log says which.", http.StatusInternalServerError)
		return
	}
	snap := s.store.Snapshot()
	if snap != nil {
		for _, v := range snap.Vault {
			items = append(items, VaultItem{VaultSecret: v})
		}
	}
	writeJSON(w, map[string]any{
		"secrets": items,
		"server":  snap != nil && snap.Vault != nil, // false: the server hasn't said what it keeps
		"locks":   s.box.Ready(),
	})
}

// ownSecrets are the gateway's. They are found by the name each is locked
// under, wherever it is, so a store that is added later is listed too.
func (s *Server) ownSecrets() ([]VaultItem, error) {
	lost := s.box.Lost()
	out := []VaultItem{}
	for _, dir := range []string{"", "terminal", "local-tls", "aur"} {
		files, err := os.ReadDir(filepath.Join(s.cfg.DataDir, dir))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			// Logs and other growing files (.jsonl) hold none.
			if ext := filepath.Ext(f.Name()); !f.Type().IsRegular() || ext != "" && ext != ".json" && ext != ".pem" {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(s.cfg.DataDir, dir, f.Name()))
			if err != nil {
				return nil, err
			}
			for _, name := range seal.Names(string(raw)) {
				out = append(out, VaultItem{VaultSecret: s.describe(name), Lost: slices.Contains(lost, name)})
			}
		}
	}
	for _, n := range seal.EnvNames {
		if v := os.Getenv(n); seal.SecretSetting(n, v) || seal.Sealed(v) {
			out = append(out, VaultItem{VaultSecret: helperapi.VaultSecret{Kind: helperapi.VaultSetting, Name: n, For: "gateway.env"}})
		}
	}
	return out, nil
}

// describe says what a secret of the gateway's is, from its name.
func (s *Server) describe(name string) helperapi.VaultSecret {
	kind, rest, _ := strings.Cut(name, "/")
	first, last, _ := strings.Cut(rest, "/")
	switch kind {
	case "build":
		return helperapi.VaultSecret{Kind: vaultBuild, Name: last, For: first}
	case "git":
		return helperapi.VaultSecret{Kind: vaultGitHub, Name: "token", For: last} // git/token, git/own/<repo>
	case "model":
		v := helperapi.VaultSecret{Kind: vaultModel, Name: "key", For: first}
		for _, c := range s.models.read().Conns {
			if c.ID == first {
				v.For, v.Made = c.Name, &c.Added
			}
		}
		return v
	case "webhook":
		return helperapi.VaultSecret{Kind: vaultWebhook, Name: last, For: s.webhookRepo(first)}
	case "notices":
		return helperapi.VaultSecret{Kind: vaultNotices, Name: rest}
	case "two-step":
		return helperapi.VaultSecret{Kind: vaultTwoStep, Name: "code", For: rest}
	case "mcp", secretBuildKey, secretTerminalKey, secretLocalTLS, aurKeyName:
		return helperapi.VaultSecret{Kind: vaultKey, Name: kind}
	}
	return helperapi.VaultSecret{Kind: vaultOther, Name: name}
}

func (s *Server) webhookRepo(id string) string {
	if s.webhooks == nil {
		return ""
	}
	s.webhooks.mu.Lock()
	defer s.webhooks.mu.Unlock()
	for repo, list := range s.webhooks.f.Repos {
		if slices.ContainsFunc(list, func(h Webhook) bool { return h.ID == id }) {
			return repo
		}
	}
	return ""
}

// ---- An app's password ----

// loginFor is the password made for signing in to an installed app.
func loginFor(snap *snapshot.Snapshot, app string) (helperapi.VaultSecret, bool) {
	if snap != nil {
		for _, v := range snap.Vault {
			if v.Login && v.App == app && !v.Removed {
				return v, true
			}
		}
	}
	return helperapi.VaultSecret{}, false
}

// loginsOnly is a report for the panel's every page: which apps have such a
// password and whether it was shown, and nothing else of the Vault.
func loginsOnly(snap *snapshot.Snapshot) *snapshot.Snapshot {
	if snap == nil || len(snap.Vault) == 0 {
		return snap
	}
	v := *snap
	v.Vault = slices.DeleteFunc(slices.Clone(snap.Vault), func(x helperapi.VaultSecret) bool { return !x.Login })
	return &v
}

func init() {
	// What is kept for an app that was removed, deleted for good.
	actionSpecs["vault_forget"] = actionSpec{
		label: func(a map[string]string) string { return "Deleted the secrets kept for " + appName(a["app"]) },
		check: func(a map[string]string, snap *snapshot.Snapshot) error {
			if snap == nil || !slices.ContainsFunc(snap.Vault, func(v helperapi.VaultSecret) bool { return v.App == a["app"] && v.Removed }) {
				return errors.New("nothing is kept for a removed app called " + a["app"])
			}
			if a["confirm"] != a["app"] {
				return errors.New("type the app's id exactly to confirm")
			}
			return nil
		},
	}
	actionSpecs["app_password"] = actionSpec{
		label: func(a map[string]string) string { return "Started giving " + appName(a["app"]) + " a new password" },
		check: func(a map[string]string, snap *snapshot.Snapshot) error {
			if err := checkInstalled(a, snap); err != nil {
				return err
			}
			if _, ok := loginFor(snap, a["app"]); !ok {
				return errors.New("CirrusUX made no password for " + appName(a["app"]))
			}
			return nil
		},
	}
}

// showWait is how long the server has to answer; its helper gives up after
// 30 seconds.
var showWait = 45 * time.Second

// showLogin gives the owner an app's password, the one time there is.
func (s *Server) showLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	app, snap := r.PathValue("app"), s.store.Snapshot()
	if _, ok := loginFor(snap, app); !ok {
		http.Error(w, "CirrusUX made no password for "+appName(app)+".", http.StatusNotFound)
		return
	}
	if msg := s.agentRefuses("vault_show", snap); msg != "" {
		http.Error(w, msg, http.StatusConflict)
		return
	}
	if v := s.power.View(time.Now(), snap); v.State != "awake" {
		http.Error(w, s.serverName()+" isn't awake. Wake it first.", http.StatusConflict)
		return
	}
	// The answer is waited for even if the browser goes away, so that
	// Activity says it was shown.
	user, password, err := s.askLogin(context.WithoutCancel(r.Context()), app, userOf(r))
	if errors.Is(err, errNoAnswer) {
		// It may have been marked as shown all the same, so this is said.
		s.record(AuditEntry{Who: userOf(r), What: "Asked for " + appName(app) + "'s password, which is shown once (no answer)", Result: err.Error(), Area: people.Apps})
	}
	if err != nil {
		http.Error(w, sentence(err.Error()), http.StatusBadGateway)
		return
	}
	s.record(AuditEntry{Who: userOf(r), What: "Showed " + appName(app) + "'s password, the one time it is shown", Area: people.Apps})
	writeJSON(w, map[string]string{"user": user, "password": password})
}

// askLogin has the server give it. The command, with its answer, is gone
// from the queue when this returns.
func (s *Server) askLogin(ctx context.Context, app, who string) (user, password string, err error) {
	ctx, cancel := context.WithTimeout(ctx, showWait)
	defer cancel()
	c := &Command{ActionReq: ActionReq{Action: "vault_show", Args: map[string]string{"app": app}},
		Label: "Showed a password", Who: who, ReadOnly: true, private: true}
	s.queue.Add(c)
	defer s.queue.Drop(c.ID)
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		now, ok := s.queue.Get(c.ID)
		switch {
		case !ok:
			return "", "", errNoAnswer
		case now.State == "failed":
			return "", "", errors.New(now.Error)
		case now.State == "done":
			if len(now.Output) != 2 || now.Output[1] == "" {
				return "", "", errNoAnswer
			}
			return now.Output[0], now.Output[1], nil
		}
		select {
		case <-ctx.Done():
			return "", "", errNoAnswer
		case <-tick.C:
		}
	}
}

// errNoAnswer: whether the server marked it as shown isn't known.
var errNoAnswer = errors.New("the server gave no answer. Try again, and if it says the password was shown already, make a new one")
