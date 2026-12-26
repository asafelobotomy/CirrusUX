package gateway

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/access"
	"cirrusux/internal/mcp"
	"cirrusux/internal/redact"
)

// Commands from connected apps run over SSH with the terminal's key
// (terminal.go), as the one account the owner picked. So they can do what
// that account can, sshd lets them in as it would anyone, and nothing new
// on the server accepts commands. They need CIRRUS_TERMINAL=on, an account
// that accepts the key, and a host key somebody has already checked.

const (
	commandWait    = 50 * time.Second // unless the model says; apps give up after a minute
	commandWaitMax = 10 * time.Minute
	commandsAtOnce = 4
	commandShown   = 32 << 10 // of the output, from its start and from its end
	commandLogged  = 300
)

// runningCommands are what connected apps have going, so that cutting an
// app off stops them.
type runningCommands struct {
	mu   sync.Mutex
	next int
	by   map[int]runningCommand
}

type runningCommand struct {
	app  string
	stop context.CancelCauseFunc
}

var errCutOff = errors.New("the owner disconnected the app, so the command was stopped")

func (c *runningCommands) add(app string, stop context.CancelCauseFunc) (done func(), ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.by) >= commandsAtOnce {
		return nil, false
	}
	if c.by == nil {
		c.by = map[int]runningCommand{}
	}
	c.next++
	id := c.next
	c.by[id] = runningCommand{app, stop}
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.by, id)
	}, true
}

// stopCommands stops what an app has running, or every app ("").
func (s *Server) stopCommands(app string) {
	s.running.mu.Lock()
	defer s.running.mu.Unlock()
	for _, c := range s.running.by {
		if app == "" || c.app == app {
			c.stop(errCutOff)
		}
	}
}

func (s *Server) commandTool(app MCPApp) mcp.Tool {
	about := "Run a shell command on the server and get its output and exit code. There is no terminal, so nothing can ask a question part-way: use flags such as -y, and sudo -n."
	if acc := s.mcp.read().Account; acc != "" {
		about += " It runs as the account " + acc + ", starting in its home folder."
	}
	return mcp.Tool{Name: "run_command", Title: "Run a command", Destructive: true,
		Description: about + " For something long, start it in the background (nohup, systemd-run) and look at it later.",
		Params: schema(map[string]any{
			"command":         map[string]any{"type": "string", "description": "What to run, as typed in a shell"},
			"stdin":           map[string]any{"type": "string", "description": "Text to give it as input, such as a file's content for: cat > file"},
			"timeout_seconds": map[string]any{"type": "integer", "minimum": 1, "maximum": int(commandWaitMax.Seconds()), "description": "When to give up; 50 if left out"},
		}, "command"),
		Run: func(ctx context.Context, raw json.RawMessage) (string, error) {
			var q struct {
				Command string `json:"command"`
				Stdin   string `json:"stdin"`
				Timeout int    `json:"timeout_seconds"`
			}
			if json.Unmarshal(raw, &q) != nil || strings.TrimSpace(q.Command) == "" || strings.ContainsRune(q.Command, 0) || len(q.Command) > 90<<10 {
				return "", mcp.ErrArgs
			}
			wait := commandWait
			if q.Timeout > 0 {
				wait = min(time.Duration(q.Timeout)*time.Second, commandWaitMax)
			}
			account := s.mcp.read().Account
			if err := s.commandsReady(account); err != nil {
				return "", err
			}
			// Written down before it runs, whatever comes of it.
			s.record(AuditEntry{Who: app.Owner, What: "Ran a command as " + account + by(app) + ": " + logLine(q.Command)})
			out, err := s.sshRun(ctx, app.ID, account, q.Command, q.Stdin, wait)
			return redact.Secrets(out), err
		}}
}

// logLine is a command as the log keeps it: one line, no secrets, not
// endless.
func logLine(cmd string) string {
	r := []rune(strings.Join(strings.Fields(redact.Secrets(cmd)), " "))
	if len(r) > commandLogged {
		return string(r[:commandLogged]) + "…"
	}
	return string(r)
}

// commandsReady says why no command can run now, if so.
func (s *Server) commandsReady(account string) error {
	switch {
	case !s.cfg.Terminal.On:
		return errors.New("commands need the panel's terminal, which is off (CIRRUS_TERMINAL=on on the gateway)")
	case !access.UserRe.MatchString(account):
		return errors.New("the owner hasn't picked an account for commands yet (in the panel: Settings, Connected apps)")
	case s.power.View(time.Now(), s.store.Snapshot()).State != "awake":
		return errors.New(s.serverName() + " isn't awake. Wake it first.")
	}
	return nil
}

func (s *Server) commandArgv(account, command string) []string {
	if s.mcpCmd != nil {
		return s.mcpCmd(account, command)
	}
	dir := s.termDir()
	return []string{"ssh", "-F", "/dev/null", "-T", "-i", filepath.Join(dir, "id_ed25519"), "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes",
		"-o", "UserKnownHostsFile=" + filepath.Join(dir, "known_hosts"), "-o", "StrictHostKeyChecking=yes", "-o", "LogLevel=ERROR",
		"-o", "ConnectTimeout=10", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3",
		"-p", strconv.Itoa(s.cfg.Terminal.Port), "-l", account, "--", s.cfg.Terminal.Host, command}
}

// sshRun runs a command as an account and returns what it printed. A
// command that fails is an error, with its output beside it.
func (s *Server) sshRun(ctx context.Context, app, account, command, stdin string, wait time.Duration) (string, error) {
	if err := s.commandsReady(account); err != nil {
		return "", err
	}
	if _, err := s.terminalKey(); err != nil {
		return "", fmt.Errorf("the panel couldn't make its key: %v", err)
	}
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	done, ok := s.running.add(app, stop)
	if !ok {
		return "", fmt.Errorf("%d commands are running already: wait for one to end", commandsAtOnce)
	}
	defer done()
	ctx, cancel := context.WithTimeoutCause(ctx, wait, fmt.Errorf("stopped waiting after %s; it may still be running on the server", wait))
	defer cancel()

	cmd := s.sshCommand(ctx, account, startWords(command))
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out groupSeen
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	text := out.String()
	if err == nil {
		return cmp.Or(text, "(no output, exit code 0)"), nil
	}
	if ctx.Err() != nil {
		why := context.Cause(ctx)
		if errors.Is(why, errCutOff) {
			if err := s.endGroup(account, out.group); err != nil {
				s.record(AuditEntry{Who: "CirrusUX", What: "A command of a disconnected app couldn't be stopped and may still be running as " + account + ": " + logLine(command)})
				return text, err
			}
		}
		return text, why
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return text, err
	}
	if exit.ExitCode() == 255 {
		if why := sshProblem(text, account); why != "" {
			return "", errors.New(why)
		}
	}
	return text, fmt.Errorf("exit code %d", exit.ExitCode())
}

// sshProblem puts ssh's own failure, not the command's, in plain words.
func sshProblem(text, account string) string {
	switch {
	case strings.Contains(text, "HOST IDENTIFICATION HAS CHANGED"):
		return "the server's host key isn't the one it had before. If it wasn't reinstalled, find out why before going on"
	case strings.Contains(text, "Host key verification failed"), strings.Contains(text, "host key is known"):
		return "the server's host key hasn't been checked yet: open the panel's Terminal page once as " + account + " and accept it"
	case strings.Contains(text, "Permission denied"):
		return account + " doesn't accept the panel's key yet: add it to that account on the panel's Accounts page"
	}
	return ""
}

// clipped keeps the start and the end of what is written to it.
type clipped struct {
	head, tail []byte
	dropped    int
}

func (c *clipped) Write(p []byte) (int, error) {
	n := len(p)
	if room := commandShown - len(c.head); room > 0 {
		k := min(room, len(p))
		c.head, p = append(c.head, p[:k]...), p[k:]
	}
	c.tail = append(c.tail, p...)
	if over := len(c.tail) - commandShown; over > 0 {
		c.dropped += over
		c.tail = append(c.tail[:0], c.tail[over:]...)
	}
	return n, nil
}

func (c *clipped) String() string {
	var b bytes.Buffer
	b.Write(c.head)
	if c.dropped > 0 {
		fmt.Fprintf(&b, "\n[%d bytes left out here]\n", c.dropped)
	}
	b.Write(c.tail)
	return strings.ToValidUTF8(strings.TrimRight(b.String(), "\n"), "�")
}
