package gateway

import (
	"cmp"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"
)

// The terminal (CIRRUS_TERMINAL=on): an SSH or SFTP session to the server
// in the browser. The gateway runs OpenSSH's own ssh or sftp in a
// pseudo-terminal and passes the bytes through, so sshd does all the
// signing in (key, password, one-time code) exactly as for any other
// client, and nothing on the server changes to allow it. The gateway
// offers its own key, which an account can accept from the Accounts page.
// The program runs in a sandbox (terminal_sandbox.go), so it is no way into
// the gateway's own files.
//
// Every call needs the panel's sign-in and the X-Cirrus-Request header,
// reads included, so a page on another site can't open or read a session
// even though the sign-in travels with the browser. A session belongs to
// the person who opened it and goes on without a page, so a reload or a lost
// connection doesn't end it (terminal_buffer.go keeps its newest output). It
// ends after terminalIdle with nothing typed and no output reaching an open
// page (or after terminalMaxAge, whatever), and opening and closing one go in
// the audit log.

// TerminalConfig is the terminal's part of the gateway's config.
type TerminalConfig struct {
	On   bool
	Host string // where ssh connects; CIRRUS_SERVER_HOST by default
	Port int
}

var termHostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.:-]{0,252}[A-Za-z0-9])?$`)

// terminalFromEnv reads CIRRUS_TERMINAL, CIRRUS_TERMINAL_HOST and
// CIRRUS_TERMINAL_PORT.
func (c *Config) terminalFromEnv() error {
	switch v := env("CIRRUS_TERMINAL", "off"); v {
	case "on":
		c.Terminal.On = true
	case "off":
	default:
		return fmt.Errorf("CIRRUS_TERMINAL must be on or off, not %q", v)
	}
	c.Terminal.Host = env("CIRRUS_TERMINAL_HOST", c.ServerHost)
	if !termHostRe.MatchString(c.Terminal.Host) {
		return fmt.Errorf("CIRRUS_TERMINAL_HOST must be a host name or address, not %q", c.Terminal.Host)
	}
	c.Terminal.Port = envInt("CIRRUS_TERMINAL_PORT", 22)
	if c.Terminal.Port < 1 || c.Terminal.Port > 65535 {
		return fmt.Errorf("CIRRUS_TERMINAL_PORT must be a port number")
	}
	return nil
}

const (
	terminalIdle     = 30 * time.Minute
	terminalMaxAge   = 12 * time.Hour
	terminalSessions = 4
)

type termSession struct {
	id, owner, user, kind string
	started               time.Time
	cmd                   *exec.Cmd
	pty                   *os.File
	out                   *termBuffer
	mu                    sync.Mutex
	lastActive            time.Time
	why                   string
	done                  chan struct{}
	closeOnce             sync.Once
	// scratch is the session's empty working folder inside its sandbox
	// (terminal_sandbox.go), removed when it ends.
	scratch string
}

type terminals struct {
	mu       sync.Mutex
	sessions map[string]*termSession
	// key is the terminal's, and agent the socket ssh signs with it at
	// (terminal_key.go).
	keyMu    sync.Mutex
	key      ed25519.PrivateKey
	agent    string
	agentEnd func()
	// box is the sandbox ssh and sftp run in (terminal_sandbox.go).
	boxOnce sync.Once
	box     termBox
}

// termDir holds the gateway's terminal key and the server's host key.
// It is absolute: ssh runs from inside it.
func (s *Server) termDir() string {
	d, err := filepath.Abs(filepath.Join(s.cfg.DataDir, "terminal"))
	if err != nil {
		return filepath.Join(s.cfg.DataDir, "terminal")
	}
	return d
}

// terminalArgv is the command a session runs: OpenSSH with no config but
// ours, the gateway's key, and the server's host key kept in our folder.
// A first connection asks about the host key in the terminal itself. With
// a sandbox (b) the programs go by their full paths, and sftp is told which
// ssh to start: the one its walls let it run.
func (s *Server) terminalArgv(kind, user string, b termBox) []string {
	if s.termCmd != nil {
		return s.termCmd(kind, user)
	}
	dir := s.termDir()
	opts := append([]string{"-F", "/dev/null"}, s.keyOptions()...)
	opts = append(opts, "-o", "UserKnownHostsFile="+filepath.Join(dir, "known_hosts"), "-o", "StrictHostKeyChecking=ask",
		"-o", "ServerAliveInterval=30", "-o", "ServerAliveCountMax=4",
		// Says the page shows every color; sshd passes it on if AcceptEnv lists it.
		"-o", "SendEnv=COLORTERM")
	opts = append(opts, noLocalSide...)
	port := strconv.Itoa(s.cfg.Terminal.Port)
	if kind == "sftp" {
		argv := []string{cmp.Or(b.sftp, "sftp")}
		if b.ssh != "" {
			argv = append(argv, "-S", b.ssh)
		}
		return append(append(argv, opts...), "-P", port, "--", user+"@"+s.cfg.Terminal.Host)
	}
	return append(append([]string{cmp.Or(b.ssh, "ssh")}, opts...), "-p", port, "-l", user, "--", s.cfg.Terminal.Host)
}

func (s *Server) startTerminal(owner, user, kind string, cols, rows int) (*termSession, error) {
	t := &s.terms
	if kind == "sftp" {
		if why := s.sftpRefused(); why != "" {
			return nil, errors.New(why)
		}
	}
	var b termBox
	if s.termCmd == nil {
		b = s.termBox()
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.sessions) >= terminalSessions {
		return nil, fmt.Errorf("%d terminals are open already; close one first", terminalSessions)
	}
	if err := os.MkdirAll(s.termDir(), 0o700); err != nil {
		return nil, err
	}
	argv := s.terminalArgv(kind, user, b)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = []string{"TERM=xterm-256color", "COLORTERM=truecolor", "LANG=C.UTF-8", "PATH=/usr/local/bin:/usr/bin:/bin"}
	// Without a sandbox: ssh only (or a test's program), from our folder.
	start, scratch := (*exec.Cmd).Start, ""
	if s.termCmd == nil && b.why == "" {
		var err error
		if start, scratch, err = s.startBoxed(b); err != nil {
			return nil, err
		}
	} else {
		cmd.Dir, cmd.Env = s.termDir(), append(cmd.Env, "HOME="+s.termDir())
	}
	pty, err := startPTY(cmd, clamp(cols, 20, 500, 80), clamp(rows, 5, 200, 24), start)
	if err != nil {
		if scratch != "" {
			os.RemoveAll(scratch)
		}
		return nil, fmt.Errorf("starting %s: %v", filepath.Base(argv[0]), err)
	}
	id := make([]byte, 16)
	rand.Read(id)
	sess := &termSession{id: hex.EncodeToString(id), owner: owner, user: user, kind: kind, started: time.Now(), scratch: scratch,
		cmd: cmd, pty: pty, out: newTermBuffer(), done: make(chan struct{}), lastActive: time.Now()}
	if t.sessions == nil {
		t.sessions = map[string]*termSession{}
		go s.reapTerminals()
	}
	t.sessions[sess.id] = sess
	go s.pumpTerminal(sess)
	return sess, nil
}

func clamp(v, lo, hi, def int) int {
	if v == 0 {
		return def
	}
	return max(lo, min(hi, v))
}

// pumpTerminal copies the session's output into its buffer until the
// program ends; an open page that reads slowly slows the program. It alone
// closes the buffer and records the end.
func (s *Server) pumpTerminal(sess *termSession) {
	buf := make([]byte, 32<<10)
	for {
		n, err := sess.pty.Read(buf)
		if n > 0 {
			sess.out.write(buf[:n], sess.done)
		}
		if err != nil {
			break
		}
	}
	s.stopTerminal(sess, "")
	sess.cmd.Wait()
	if sess.scratch != "" {
		os.RemoveAll(sess.scratch)
	}
	// Gone from the list first: a page that asks again then hears it ended.
	s.terms.mu.Lock()
	delete(s.terms.sessions, sess.id)
	s.terms.mu.Unlock()
	sess.mu.Lock()
	why := sess.why
	sess.mu.Unlock()
	what := fmt.Sprintf("Closed %s to %s as %s after %s", kindName(sess.kind), s.serverName(), sess.user, time.Since(sess.started).Round(time.Second))
	if why != "" {
		sess.out.write([]byte("\r\n[closed: "+why+"]"), sess.done)
		what += " (" + why + ")"
	}
	s.record(AuditEntry{Who: sess.owner, What: what})
	sess.out.close()
}

// stopTerminal ends a session's program once, however it ends; the pump
// then finishes up.
func (s *Server) stopTerminal(sess *termSession, why string) {
	sess.closeOnce.Do(func() {
		sess.mu.Lock()
		sess.why = why
		sess.mu.Unlock()
		close(sess.done)
		if sess.cmd.Process != nil {
			sess.cmd.Process.Kill()
		}
		sess.pty.Close()
	})
}

// touch notes that the session is in use: something was typed, or output
// reached an open page.
func (x *termSession) touch() {
	x.mu.Lock()
	x.lastActive = time.Now()
	x.mu.Unlock()
}

// reapTerminals ends sessions that have been quiet for terminalIdle, and
// any that reach terminalMaxAge.
func (s *Server) reapTerminals() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-s.baseContext().Done():
			s.terms.mu.Lock()
			all := make([]*termSession, 0, len(s.terms.sessions))
			for _, x := range s.terms.sessions {
				all = append(all, x)
			}
			s.terms.mu.Unlock()
			for _, x := range all {
				s.stopTerminal(x, "the gateway stopped")
			}
			return
		case <-t.C:
		}
		s.terms.mu.Lock()
		ending := map[*termSession]string{}
		for _, x := range s.terms.sessions {
			x.mu.Lock()
			switch {
			case time.Since(x.started) > terminalMaxAge:
				ending[x] = "open for 12 hours"
			case time.Since(x.lastActive) > terminalIdle:
				ending[x] = "idle for 30 minutes"
			}
			x.mu.Unlock()
		}
		s.terms.mu.Unlock()
		for x, why := range ending {
			s.stopTerminal(x, why)
		}
	}
}
