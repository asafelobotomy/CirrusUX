package gateway

import (
	"errors"
	"log/slog"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// PanelSettings are the gateway's own settings the panel's setup changes.
// They need no root: what's set here goes before the same setting in
// gateway.env, and an empty one leaves that alone.
type PanelSettings struct {
	// Name is what the panel calls the server. Only a label: waking it,
	// links and the terminal keep using the names in gateway.env.
	Name string `json:"name,omitempty"`
	// UpdateCheck: daily or off, as CIRRUS_UPDATE_CHECK.
	UpdateCheck string `json:"updateCheck,omitempty"`
	// Assistant is what it may see: off, summaries or logs (also the log
	// lines someone picks on the Logs page).
	Assistant string `json:"assistant,omitempty"`
}

var (
	panelNameRe     = regexp.MustCompile(`^[\pL\pN][\pL\pN ._'-]{0,39}$`)
	assistantLevels = []string{"off", "summaries", "logs"}
)

func (p PanelSettings) check() error {
	if p.Name != "" && (!panelNameRe.MatchString(p.Name) || strings.TrimSpace(p.Name) != p.Name) {
		return errors.New("the server's name: up to 40 letters, digits, spaces and . _ ' -")
	}
	if !slices.Contains([]string{"", "daily", "off"}, p.UpdateCheck) {
		return errors.New("check for new versions daily or off")
	}
	if p.Assistant != "" && !slices.Contains(assistantLevels, p.Assistant) {
		return errors.New("the assistant: off, summaries or logs")
	}
	return nil
}

func (s *Server) panelFile() string { return filepath.Join(s.store.dir, "panel-settings.json") }

func (s *Server) loadPanelSettings() {
	var p PanelSettings
	if readFileJSON(s.panelFile(), &p) != nil || p.check() != nil {
		p = PanelSettings{}
	}
	s.panel.Store(&p)
}

// savePanelSettings changes what p sets and keeps the rest.
func (s *Server) savePanelSettings(p PanelSettings) error {
	if err := p.check(); err != nil {
		return err
	}
	now := s.panelSettings()
	if p.Name != "" {
		now.Name = p.Name
	}
	if p.UpdateCheck != "" {
		now.UpdateCheck = p.UpdateCheck
	}
	if p.Assistant != "" {
		now.Assistant = p.Assistant
	}
	if err := writeFileJSON(s.panelFile(), now); err != nil {
		return err
	}
	s.panel.Store(&now)
	return nil
}

func (s *Server) panelSettings() PanelSettings {
	if p := s.panel.Load(); p != nil {
		return *p
	}
	return PanelSettings{}
}

// startAssistantLow has a machine without an assistant start at summaries
// when it gets one: log lines are then a choice. One that has an assistant
// already keeps what it could do before setup existed.
func (s *Server) startAssistantLow() {
	if s.cfg.AssistantEnabled() || s.panelSettings().Assistant != "" {
		return
	}
	if err := s.savePanelSettings(PanelSettings{Assistant: "summaries"}); err != nil {
		slog.Error("save the assistant's level", "err", err)
	}
}

// serverName is what the panel calls the server.
func (s *Server) serverName() string {
	if n := s.panelSettings().Name; n != "" {
		return n
	}
	return s.cfg.ServerName
}

// updateCheck: the daily look for a new CirrusUX release is on.
func (s *Server) updateCheck() bool {
	if v := s.panelSettings().UpdateCheck; v != "" {
		return v == "daily"
	}
	return s.cfg.UpdateCheck
}

// assistantLevel is off without a provider in gateway.env, whatever the
// panel's setting: only the terminal can give it a key.
func (s *Server) assistantLevel() string {
	if !s.cfg.AssistantEnabled() {
		return "off"
	}
	if v := s.panelSettings().Assistant; v != "" {
		return v
	}
	return "logs"
}
