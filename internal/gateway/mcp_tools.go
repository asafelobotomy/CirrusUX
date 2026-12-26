package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"cirrusux/internal/mcp"
	"cirrusux/internal/redact"
	"cirrusux/internal/snapshot"
)

// The tools a connected app gets: the same looks at the server as the
// chat's, and with full access the panel's actions and commands
// (mcp_commands.go). Not among them, because they decide who gets in or can
// cut the server off: accounts, SSH keys, network settings, CirrusUX's own
// upgrades, and deleting from the archive.

// mcpTools are the tools for one request.
func (s *Server) mcpTools(app MCPApp) []mcp.Tool {
	a, _ := s.accessNow(app.Owner)
	snap := viewFor(a, s.store.Snapshot())
	view := s.power.View(time.Now(), snap)
	// An app that only looks is told less, as a hosted model is in the
	// chat. One that runs commands would only be confused by masked paths.
	mask := redact.String
	if app.May == mcpFull {
		mask = redact.Secrets
	}
	var out []mcp.Tool
	for _, t := range s.assistantTools(a, snap, view) {
		if t.Proposal {
			continue
		}
		run := t.Run
		out = append(out, mcp.Tool{Name: t.Name, Title: toolTitle(t.Name), Description: t.Description, Params: t.Params, ReadOnly: true,
			Run: func(_ context.Context, args json.RawMessage) (string, error) {
				v, err := run(args)
				if err != nil {
					return "", err
				}
				b, err := json.Marshal(v)
				return mask(string(b)), err
			}})
	}
	out = append(out, s.mcpReportTool(app))
	if app.May == mcpFull {
		out = append(out, s.actionTools(app, snap)...)
		out = append(out, s.commandTool(app))
	}
	return out
}

func toolTitle(name string) string {
	t := strings.ReplaceAll(name, "_", " ")
	return strings.ToUpper(t[:1]) + t[1:]
}

func schema(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

// actionTool is one of the panel's actions as a tool.
type actionTool struct {
	name, action, about string
	params              map[string]any
	readOnly, risky     bool
}

func (s *Server) actionTools(app MCPApp, snap *snapshot.Snapshot) []mcp.Tool {
	container := map[string]any{"type": "string", "description": "The container's name, as the containers tool gives it"}
	named := schema(map[string]any{"name": container}, "name")
	list := []actionTool{
		{name: "keep_awake", action: "stay_awake", about: "Keep the server awake for a while.",
			params: schema(map[string]any{"minutes": map[string]any{"type": "string", "enum": []string{"30", "120", "forever"}}}, "minutes")},
		{name: "allow_sleep", action: "allow_sleep", about: "Let the server sleep when idle again, after keep_awake."},
		{name: "sleep_now", action: "sleep_now", about: "Put the server to sleep now. Everything on it stops answering until it is woken.", risky: true},
		{name: "start_container", action: "container_start", about: "Start a stopped container.", params: named},
		{name: "stop_container", action: "container_stop", about: "Stop a container. The app in it stops working until it is started.", params: named, risky: true},
		{name: "restart_container", action: "container_restart", about: "Restart a container. The app in it is away for a moment.", params: named, risky: true},
		{name: "run_backup", action: "backup_run", about: "Start the system backup now."},
		{name: "run_virus_scan", action: "av_run", about: "Start a virus scan now."},
		{name: "check_os_updates", action: "os_check", about: "Look for updates to the server's operating system.", readOnly: true},
		{name: "install_os_updates", action: "os_upgrade", about: "Install the operating system's updates. This can't be undone, and services may restart.", risky: true},
		{name: "read_logs", action: "logs", about: "Recent log lines of a container or of one of CirrusUX's own units.", readOnly: true,
			params: schema(map[string]any{
				"source": map[string]any{"type": "string", "description": "container:<name>, or unit:cirrusux-<name>.service"},
				"lines":  map[string]any{"type": "integer", "minimum": 1, "maximum": 1000, "description": "How many; 200 if left out"},
			}, "source")},
	}
	var out []mcp.Tool
	if s.power.CanWake() {
		out = append(out, mcp.Tool{Name: "wake_server", Title: "Wake server", Description: "Wake the server when it is asleep. It takes a minute or more: power_status says when it is up.",
			Run: func(context.Context, json.RawMessage) (string, error) {
				if _, err := s.wakeServer(app.Owner, by(app)); err != nil {
					return "", err
				}
				return "The wake is on its way. Ask power_status in a minute.", nil
			}})
	}
	for _, t := range list {
		if s.agentRefuses(t.action, snap) != "" {
			continue // this server doesn't have it
		}
		out = append(out, mcp.Tool{Name: t.name, Title: toolTitle(t.name), Description: t.about, Params: t.params, ReadOnly: t.readOnly, Destructive: t.risky,
			Run: func(ctx context.Context, raw json.RawMessage) (string, error) {
				return s.mcpAct(ctx, app, t.action, raw)
			}})
	}
	return append(out, mcp.Tool{Name: "action_status", Title: "Action status", Description: "How an action started earlier is getting on, by the id its tool gave.", ReadOnly: true,
		Params: schema(map[string]any{"id": map[string]any{"type": "string"}}, "id"),
		Run: func(_ context.Context, raw json.RawMessage) (string, error) {
			var q struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(raw, &q) != nil {
				return "", mcp.ErrArgs
			}
			c, ok := s.queue.Get(q.ID)
			if !ok || c.Who != app.Owner {
				return "", errors.New("no such action, or it was too long ago. changelog_recent may have it")
			}
			return outcome(c)
		}})
}

func by(app MCPApp) string { return " (by the app " + app.Name + ")" }

// mcpActWait is how long an action's answer is waited for before the app
// is told to come back for it: apps give up on a tool after a minute.
const mcpActWait = 40 * time.Second

// mcpAct takes one of the panel's actions for an app.
func (s *Server) mcpAct(ctx context.Context, app MCPApp, action string, raw json.RawMessage) (string, error) {
	var in map[string]any
	if json.Unmarshal(raw, &in) != nil {
		return "", mcp.ErrArgs
	}
	req := ActionReq{Action: action, Args: map[string]string{}}
	for k, v := range in {
		switch v := v.(type) {
		case string:
			req.Args[k] = v
		case float64:
			req.Args[k] = fmt.Sprintf("%.0f", v)
		}
	}
	snap := s.store.Snapshot()
	clean, spec, err := req.Validate(snap)
	if err != nil {
		return "", err
	}
	if a, ok := s.accessNow(app.Owner); !ok || !s.mayAct(a, clean) || spec.local != nil {
		return "", errors.New("that isn't allowed")
	}
	c, _, err := s.enqueue(clean, spec, snap, app.Owner, by(app))
	if err != nil {
		return "", err
	}
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for end := time.Now().Add(mcpActWait); time.Now().Before(end); {
		now, ok := s.queue.Get(c.ID)
		if ok && (now.State == "done" || now.State == "failed") {
			return outcome(now)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-tick.C:
		}
	}
	return "It has started and isn't finished yet. Ask action_status with the id " + c.ID + ".", nil
}

// outcome is an action's answer in words.
func outcome(c Command) (string, error) {
	switch c.State {
	case "failed":
		return redact.Secrets(strings.Join(c.Output, "\n")), errors.New("it failed: " + redact.Secrets(c.Error))
	case "done":
		if len(c.Output) == 0 {
			return "Done.", nil
		}
		return redact.Secrets(strings.Join(c.Output, "\n")), nil
	}
	return "Not finished yet. Ask again with the id " + c.ID + ".", nil
}
