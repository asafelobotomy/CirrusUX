package gateway

import (
	"crypto/ed25519"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"cirrusux/internal/fsutil"
	"cirrusux/internal/sshsig"
)

// The key the terminal and connected apps' commands sign in with. It is
// stored locked (sealed.go), and ssh never gets it: it asks an agent in
// this process to sign, over a socket only this user can open.

const terminalKeyName = "cirrusux-terminal"

func (s *Server) terminalKeyFile() string { return filepath.Join(s.termDir(), "id_ed25519") }
func (s *Server) terminalPubFile() string { return s.terminalKeyFile() + ".pub" }

// terminalKey is the public half; the key is made the first time it's
// needed.
func (s *Server) terminalKey() (string, error) {
	t := &s.terms
	t.keyMu.Lock()
	defer t.keyMu.Unlock()
	if t.key == nil {
		key, err := s.loadTerminalKey()
		if err != nil {
			return "", err
		}
		t.key = key
	}
	b, err := os.ReadFile(s.terminalPubFile())
	return strings.TrimSpace(string(b)), err
}

func (s *Server) loadTerminalKey() (ed25519.PrivateKey, error) {
	raw, err := s.box.ReadFile(s.terminalKeyFile(), secretTerminalKey)
	if err == nil {
		return sshsig.ParsePrivateKey(raw)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	key, err := sshsig.NewPrivateKey()
	if err != nil {
		return nil, err
	}
	name := terminalKeyName + "@" + s.cfg.GatewayName
	if err := os.MkdirAll(s.termDir(), 0o700); err != nil {
		return nil, err
	}
	pub := sshsig.PublicKey(key.Public().(ed25519.PublicKey)) + " " + name + "\n"
	if err := fsutil.WriteFile(s.terminalPubFile(), []byte(pub), 0o644); err != nil {
		return nil, err
	}
	return key, s.box.WriteFile(s.terminalKeyFile(), secretTerminalKey, sshsig.MarshalPrivateKey(key, name))
}

// keyOptions are ssh's options to sign in with the key and no other. The
// agent runs from the first time on; terminalKey comes before this.
func (s *Server) keyOptions() []string {
	t := &s.terms
	t.keyMu.Lock()
	defer t.keyMu.Unlock()
	if _, err := os.Stat(t.agent); t.key != nil && err != nil { // not started, or its folder was tidied away
		if t.agentEnd != nil {
			t.agentEnd()
		}
		if sock, end, err := sshsig.Agent(t.key); err == nil {
			t.agent, t.agentEnd = sock, end
		}
	}
	agent := t.agent
	if agent == "" {
		agent = "none" // ssh then says it couldn't sign in
	}
	return []string{"-i", s.terminalPubFile(), "-o", "IdentitiesOnly=yes", "-o", "IdentityAgent=" + agent}
}

// endAgent stops the agent when the gateway stops.
func (s *Server) endAgent() {
	t := &s.terms
	t.keyMu.Lock()
	defer t.keyMu.Unlock()
	if t.agentEnd != nil {
		t.agentEnd()
		t.agent, t.agentEnd = "", nil
	}
}
