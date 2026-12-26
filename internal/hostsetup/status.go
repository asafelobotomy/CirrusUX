package hostsetup

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/envfile"
)

const (
	// WindowFile says until when the panel may finish setting this machine
	// up. Root writes it: `cirrusux-setup init` on a machine that didn't run
	// CirrusUX before, or `cirrusux-setup panel-setup` whenever the owner
	// asks. An upgrade never does.
	WindowFile = "/var/lib/cirrusux/setup-window"
	// ConfigFile is the machine's settings.
	ConfigFile = "/etc/cirrusux/host.env"
	// maxWindow is the longest a window counts, whatever the file says.
	maxWindow = 8 * 24 * time.Hour
	// ReopenCommand is what to type to open the window again.
	ReopenCommand = "sudo cirrusux-setup panel-setup"
)

// Status is what `setup-status` prints: how the machine is set up now, as
// far as the panel's setup shows or changes it. No secrets.
type Status struct {
	// Managed: there is a host.env, so the panel can change these at all.
	Managed bool   `json:"managed"`
	Role    string `json:"role,omitempty"` // single, server or gateway
	TZ      string `json:"tz,omitempty"`
	// Window is until when the panel may switch pages on and sign in to
	// Tailscale here; nil when closed.
	Window *time.Time `json:"window,omitempty"`

	Sleeps bool `json:"sleeps"` // the sleep module is set up
	Sleep  int  `json:"sleep"`

	Backups bool `json:"backups"`
	// Backup is nil when the schedule is one only the terminal can write;
	// BackupText then says it in systemd's words.
	Backup     *Schedule `json:"backup,omitempty"`
	BackupText string    `json:"backupText,omitempty"`
	Keep       int       `json:"keep"`
	// KeyEnd is the end of the public key backups are encrypted to.
	KeyEnd string `json:"keyEnd,omitempty"`

	Scans bool   `json:"scans"`
	Scan  string `json:"scan,omitempty"` // weekly, monthly, off or custom

	Apps       bool     `json:"apps"`
	MediaRoots []string `json:"mediaRoots,omitempty"`
	Firewall   bool     `json:"firewall"`
	Tailscale  bool     `json:"tailscale"` // the panel is published on the tailnet

	Pages []string `json:"pages"` // the optional pages that are on here
}

// Open reports whether the setup window is open at now.
func (s Status) Open(now time.Time) bool { return s.Window != nil && now.Before(*s.Window) }

// Window reads WindowFile's content: seconds since 1970. Nil when it is
// over, unreadable, or further off than any window setup opens.
func Window(text string, now time.Time) *time.Time {
	n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return nil
	}
	t := time.Unix(n, 0)
	if !now.Before(t) || t.Sub(now) > maxWindow {
		return nil
	}
	return &t
}

// ReadWindow is Window of the file at path.
func ReadWindow(path string, now time.Time) *time.Time {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return Window(string(b), now)
}

// ParseStatus reads host.env's text. Its defaults are the modules' own.
func ParseStatus(text string, window *time.Time) Status {
	m := envfile.Map(text)
	def := func(k, d string) string {
		if m[k] == "" {
			return d
		}
		return m[k]
	}
	mods := strings.Fields(def("HOST_MODULES", "base cirrusux"))
	has := func(name string) bool { return slices.Contains(mods, name) }
	s := Status{Managed: true, Window: window, Role: def("CIRRUS_ROLE", "single"), TZ: m["HOST_TZ"], Pages: []string{},
		Sleeps: has("sleep"), Backups: has("backup"), Apps: has("apps"), Firewall: has("firewall"),
		Tailscale: m["CIRRUS_TAILSCALE_SERVE"] == "yes"}
	if s.Sleeps {
		s.Sleep, _ = strconv.Atoi(def("SLEEP_IDLE_MIN", "30"))
	}
	if s.Backups {
		cal := def("BACKUP_SCHEDULE", "*-*-* 03:30")
		if s.Backup = ParseCalendar(cal); s.Backup == nil {
			s.BackupText = cal
		}
		s.Keep, _ = strconv.Atoi(def("BACKUP_KEEP", "7"))
		if keys := strings.Fields(m["BACKUP_AGE_RECIPIENT"]); len(keys) > 0 && len(keys[0]) > 6 {
			s.KeyEnd = keys[0][len(keys[0])-6:]
		}
	}
	if s.Scans = has("security") && def("SEC_AV", "yes") == "yes"; s.Scans {
		s.Scan = scanOf(m["SEC_AV_SCHEDULE"])
	}
	if s.Apps {
		s.MediaRoots = strings.Fields(def("APPS_MEDIA_ROOTS", "/srv/media"))
	}
	if has("features") {
		on := strings.Fields(m["CIRRUS_FEATURES"])
		for _, p := range PagesFor(s.Role) {
			if slices.Contains(on, p) {
				s.Pages = append(s.Pages, p)
			}
		}
	}
	return s
}

// Allows says whether this machine, as it is now, takes the settings. A
// page can always be switched off, and schedules changed; switching one on
// gives the panel more to do as root, which takes an open window.
func (s Status) Allows(q Settings, now time.Time) error {
	if err := q.Check(); err != nil {
		return err
	}
	if !s.Managed {
		return errors.New("this machine wasn't set up with cirrusux-setup init, so its settings are changed in the terminal")
	}
	switch {
	case q.Sleep != nil && !s.Sleeps:
		return errors.New("this machine doesn't sleep: that needs the sleep module (docs/INSTALL.md)")
	case (q.Backup != nil || q.Keep != nil) && !s.Backups:
		return errors.New("backups aren't set up here: they need an age key first (docs/INSTALL.md)")
	case q.Scan != "" && !s.Scans:
		return errors.New("the virus scan isn't set up here: that needs the security module (docs/INSTALL.md)")
	}
	if q.Pages == nil {
		return nil
	}
	for _, p := range *q.Pages {
		if !slices.Contains(PagesFor(s.Role), p) {
			return fmt.Errorf("the %s page belongs to the other machine", p)
		}
		if !slices.Contains(s.Pages, p) && !s.Open(now) {
			return fmt.Errorf("switching on the %s page needs your go-ahead on this machine: %s", p, ReopenCommand)
		}
	}
	if slices.Contains(*q.Pages, "builds") {
		if !s.Apps {
			return errors.New("builds run in containers: that needs the apps module (docs/BUILDS.md)")
		}
		if s.Role == "single" && !slices.Contains(*q.Pages, "git") {
			return errors.New("builds needs Git hosting, which keeps the repositories")
		}
	}
	return nil
}
