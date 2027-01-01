package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/appjob"
	"cirrusux/internal/catalogue"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/selfupgrade"
	"cirrusux/internal/snapshot"
	"cirrusux/internal/store"
)

// Phase 2: the agent asks the gateway for work over its own outbound
// connection, so the server still opens no port. Each command is checked again
// here against the agent's own fixed list, whatever the gateway sent.

type command struct {
	ID     string            `json:"id"`
	Action string            `json:"action"`
	Args   map[string]string `json:"args"`
	// Secret is a key an action needs (backupAction). Never log it.
	Secret string `json:"secret,omitempty"`
}

type result struct {
	ID     string   `json:"id"`
	OK     bool     `json:"ok"`
	Output []string `json:"output"`
	Error  string   `json:"error,omitempty"`
}

func (a *Agent) endpoint(name string) string {
	return strings.TrimSuffix(a.cfg.GatewayURL, "/snapshot") + "/" + name
}

func (a *Agent) commandLoop(ctx context.Context) {
	for ctx.Err() == nil {
		cmd, err := a.nextCommand(ctx)
		if err != nil {
			slog.Debug("command poll", "err", err)
			sleepCtx(ctx, 15*time.Second)
			continue
		}
		if cmd == nil {
			continue // the gateway's poll window ended with no work
		}
		if slow(*cmd) {
			go a.handle(ctx, *cmd)
			continue
		}
		a.handle(ctx, *cmd)
	}
}

func (a *Agent) nextCommand(ctx context.Context) (*command, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.endpoint("commands"), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.Token)
	resp, err := a.poll.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent:
		return nil, nil
	case http.StatusOK:
		var c command
		return &c, json.NewDecoder(resp.Body).Decode(&c)
	default:
		return nil, fmt.Errorf("gateway: %s", resp.Status)
	}
}

// resultRetries spaces out reports of a result. The action has already
// run, so it must reach the gateway's audit log. These tries outlast a
// gateway restart; the gateway takes late answers for an hour.
var resultRetries = []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second, 20 * time.Second, 30 * time.Second}

var errRefused = errors.New("gateway refused the result")

func (a *Agent) report(ctx context.Context, res result) {
	for i := 0; ; i++ {
		err := a.postResult(ctx, res)
		if err == nil {
			return
		}
		if errors.Is(err, errRefused) && len(res.Output) > 0 {
			// Too long or otherwise not to its liking, and no better the next
			// time. How it ended matters more than what it printed.
			res.Output = []string{"(the output couldn't be sent)"}
			continue
		}
		if i == len(resultRetries) || ctx.Err() != nil {
			slog.Error("reporting result failed; the action ran but isn't logged", "action", res.ID, "err", err)
			return
		}
		slog.Warn("reporting result, will retry", "err", err)
		sleepCtx(ctx, resultRetries[i])
	}
}

func (a *Agent) postResult(ctx context.Context, res result) error {
	body, _ := json.Marshal(res)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.endpoint("results"), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusRequestEntityTooLarge {
		return fmt.Errorf("%w: %s", errRefused, resp.Status)
	}
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("gateway: %s", resp.Status)
	}
	return nil
}

var containerVerbs = map[string]string{"container_start": "start", "container_stop": "stop", "container_restart": "restart"}

// fixedActions are the actions execute() runs by name; the container verbs
// come on top. Actions() reports both, and execute() refuses anything else, so
// what the agent says it can do and what it does stay one list.
var fixedActions = []string{"stay_awake", "allow_sleep", "backup_run", "egress_report", "storage_scan",
	"archive_delete", "os_check", "os_upgrade", "logs", "app_install", "app_remove", "app_update", "app_configure", "app_password", "vault_show", "vault_forget",
	"self_upgrade", "self_rollback", "build_run", "build_cancel", "ssh_key_add", "ssh_key_remove", "account_lock", "account_unlock",
	"account_create", "account_remove", "net_dns_set", "net_tailscale_set", "net_confirm", "net_revert", "sleep_now", "transfers",
	"files_places", "files_list", "files_folder", "files_move", "files_permit", "files_delete", "files_restore", "files_purge", "files_get", "files_put", "files_copy", "files_part", "files_thumb", "files_sizes",
	"setup_apply", "tailscale_signin", "av_run", "backup_copy_set", "backup_copy_off", "backup_copy_now", "backup_check", "app_restore", "passwords_set", "passwords_off", "passwords_now",
	"passwords_signin", "passwords_progress", "passwords_choose", "passwords_cancel", "image_look"}

// Actions is every action this agent runs, sorted. It goes in each snapshot.
func Actions() []string {
	out := slices.Clone(fixedActions)
	for a := range containerVerbs {
		out = append(out, a)
	}
	slices.Sort(out)
	return out
}

func (a *Agent) run(ctx context.Context, c command) result {
	res := result{ID: c.ID, Output: []string{}}
	if a.cfg.DemoFile != "" {
		// Development: the whole flow works, but nothing on this machine changes.
		res.OK, res.Output = true, []string{"demo mode: " + c.Action + " was not run"}
		return res
	}
	out, err := a.execute(ctx, c)
	if out != nil {
		res.Output = out
	}
	res.OK = err == nil
	if err != nil {
		res.Error = err.Error()
	}
	return res
}

func (a *Agent) execute(ctx context.Context, c command) ([]string, error) {
	if _, verb := containerVerbs[c.Action]; !verb && !slices.Contains(fixedActions, c.Action) {
		return nil, fmt.Errorf("unknown action %q", c.Action)
	}
	col := a.collector
	helper := func(sub string, args ...string) ([]string, error) {
		var r helperapi.Result
		err := col.helper(ctx, sub, &r, args...)
		return r.Output, err
	}
	switch c.Action {
	case "stay_awake":
		if !slices.Contains(helperapi.StayAwakeArgs, c.Args["minutes"]) {
			return nil, fmt.Errorf("bad minutes %q", c.Args["minutes"])
		}
		return helper(helperapi.CmdStayAwake, c.Args["minutes"])
	case "allow_sleep":
		return helper(helperapi.CmdAllowSleep)
	case "sleep_now":
		return helper(helperapi.CmdSleepNow)
	case "av_run":
		a.nudgeAwake(ctx)
		return helper(helperapi.CmdAVRun)
	// The panel's setup: the job is the command's own, and the helper checks
	// the packed settings (internal/hostsetup).
	case "setup_apply":
		return helper(helperapi.CmdSetupApply, c.ID, c.Args["settings"])
	case "tailscale_signin":
		return helper(helperapi.CmdTailscaleSignin, c.ID)
	case "transfers":
		return helper(helperapi.CmdTransfers)
	case "backup_run":
		a.nudgeAwake(ctx)
		return helper(helperapi.CmdBackupRun)
	case "backup_copy_set", "backup_copy_off", "backup_copy_now", "backup_check", "app_restore", "passwords_set", "passwords_off", "passwords_now",
		"passwords_signin", "passwords_progress", "passwords_choose", "passwords_cancel":
		return a.backupAction(ctx, c, helper)
	case "egress_report":
		return helper(helperapi.CmdEgressReport)
	case "storage_scan":
		return helper(helperapi.CmdStorageScan)
	case "archive_delete":
		return helper(helperapi.CmdArchiveDelete, c.Args["name"])
	case "os_check":
		return helper(helperapi.CmdOSCheck)
	case "os_upgrade":
		return helper(helperapi.CmdOSUpgrade)
	case "self_upgrade":
		// The helper checks the release tag again; this saves it the call.
		if !selfupgrade.VersionRe.MatchString(c.Args["version"]) {
			return nil, fmt.Errorf("bad version %q", c.Args["version"])
		}
		a.nudgeAwake(ctx)
		return helper(helperapi.CmdSelfUpgrade, c.Args["version"])
	case "self_rollback":
		a.nudgeAwake(ctx)
		return helper(helperapi.CmdSelfRollback)
	case "logs":
		return a.logs(ctx, c.Args["source"], c.Args["lines"])
	case "ssh_key_add", "ssh_key_remove", "account_lock", "account_unlock", "account_create", "account_remove":
		return a.accountAction(ctx, c, helper)
	case "net_dns_set", "net_tailscale_set", "net_confirm", "net_revert":
		return a.netAction(ctx, c, helper)
	case "files_places", "files_list", "files_folder", "files_move", "files_permit", "files_delete", "files_restore", "files_purge", "files_get", "files_put", "files_copy", "files_part", "files_thumb", "files_sizes":
		return a.fileAction(ctx, c, helper)
	case "vault_show", "vault_forget":
		return helper(strings.ReplaceAll(c.Action, "_", "-"), c.Args["app"])
	case "image_look":
		q := helperapi.ImageLook{Image: c.Args["image"], Tag: c.Args["tag"], Newest: c.Args["newest"] == "true"}
		return a.withRequest(ctx, c.ID, q, helperapi.CmdImageLook, helper)
	case "build_run":
		return a.startBuild(ctx, c.Args["run"], helper)
	case "build_cancel":
		if !helperapi.JobRe.MatchString(c.Args["run"]) {
			return nil, fmt.Errorf("bad build %q", c.Args["run"])
		}
		return helper(helperapi.CmdBuildCancel, c.Args["run"])
	case "app_install", "app_remove", "app_update", "app_configure", "app_password":
		if err := writeRequest(c); err != nil {
			return nil, err
		}
		out, err := helper(helperapi.CmdAppJob, c.ID)
		// The helper removes a request it read; one it never got to (sudo
		// refused, a timeout) mustn't wait for a later job.
		os.Remove(filepath.Join(requestsDir, c.ID+".json"))
		return out, err
	}
	if verb, ok := containerVerbs[c.Action]; ok {
		name := c.Args["name"]
		cs, err := col.containers(ctx, false)
		if err != nil {
			return nil, err
		}
		cs = withStopped(cs)
		if !slices.ContainsFunc(cs, func(x snapshot.Container) bool { return x.Name == name }) {
			return nil, fmt.Errorf("no container named %q", name)
		}
		a.nudgeAwake(ctx)
		if verb != "stop" && col.has(helperapi.ModApps) {
			// The runtime takes an app's folders as they are now.
			if _, err := helper(helperapi.CmdAppMedia, name); err != nil {
				return nil, err
			}
		}
		if podmanApp(name) {
			ctx, cancel := context.WithTimeout(ctx, stopTime(name))
			defer cancel()
			var r helperapi.Result
			err := col.helper(ctx, helperapi.CmdAppService, &r, verb, name)
			return r.Output, err
		}
		return col.containerAction(ctx, name, verb)
	}
	return nil, fmt.Errorf("unknown action %q", c.Action)
}

// requestsDir is helperapi.RequestsDir; tests point it elsewhere.
var requestsDir = helperapi.RequestsDir

// writeRequest leaves a CirrusStore request for the helper, which checks it
// again in full: the agent can't pass free text to root on the command line.
func writeRequest(c command) error {
	req := appjob.Request{Job: c.ID, Action: strings.TrimPrefix(c.Action, "app_"), App: c.Args["app"]}
	if req.Action == "update" {
		req.Tag, req.Digest, req.WithData = c.Args["tag"], c.Args["digest"], c.Args["data"] == "before"
	}
	// The source and its signed definition go on as they came; the helper
	// verifies the signature itself.
	if req.Action == "install" || req.Action == "update" {
		req.Source = c.Args["store"]
		if signed := c.Args["signed"]; signed != "" {
			var f store.Signed
			if err := json.Unmarshal([]byte(signed), &f); err != nil {
				return fmt.Errorf("app definition: %v", err)
			}
			req.Definition = &f
		}
	}
	if opts := c.Args["options"]; opts != "" && (req.Action == "install" || req.Action == "update" || req.Action == "configure") {
		o, err := catalogue.ParseOptions(opts)
		if err != nil {
			return fmt.Errorf("app options: %v", err)
		}
		req.Options = o
	}
	// Built from parsed parts, never by pasting text together, so options
	// can't carry an action or an app of their own.
	clean, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if _, err := appjob.ParseRequest(clean); err != nil {
		return fmt.Errorf("app request: %v", err)
	}
	if err := os.MkdirAll(requestsDir, 0o700); err != nil {
		return err
	}
	tmp := filepath.Join(requestsDir, "."+c.ID)
	if err := os.WriteFile(tmp, clean, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(requestsDir, c.ID+".json"))
}

// nudgeAwake gives an action at least 10 minutes before the server may sleep.
// A failure here doesn't stop the action.
func (a *Agent) nudgeAwake(ctx context.Context) {
	if !a.collector.has(helperapi.ModStayAwake) {
		return // nothing sleeps here
	}
	var r helperapi.Result
	if err := a.collector.helper(ctx, helperapi.CmdNudgeAwake, &r); err != nil {
		slog.Warn("nudge awake", "err", err)
	}
}

func (c *Collector) containerAction(ctx context.Context, name, verb string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://docker/containers/"+url.PathEscape(name)+"/"+verb, nil)
	if err != nil {
		return nil, err
	}
	limit := stopTime(name)
	if verb == "restart" && !storeApp(name) {
		secs, err := c.stopSeconds(ctx, name)
		if err != nil {
			return nil, err
		}
		req.URL.RawQuery = "t=" + strconv.Itoa(secs)
		limit = max(limit, time.Duration(secs+30)*time.Second)
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	req = req.WithContext(ctx)
	resp, err := c.docker().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent:
		return []string{name + ": " + verb + " done"}, nil
	case http.StatusNotModified:
		return []string{name + ": already " + map[string]string{"start": "running", "stop": "stopped"}[verb]}, nil
	default:
		return nil, fmt.Errorf("docker %s %s: %s", verb, name, resp.Status)
	}
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
