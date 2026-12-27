// Package tailnet publishes apps over HTTPS on the owner's tailnet, with
// Tailscale Serve: https://<this server>.<tailnet>.ts.net:<port>/. It never
// uses Funnel, which would open an app to the internet, and touches only the
// ports it was told about, never what somebody set up by hand.
package tailnet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/execx"
)

// Info is what this server can publish with.
type Info struct {
	// Name is the server's name on the tailnet, without a dot at the end.
	Name string `json:"name,omitempty"`
	// Problem is why nothing can be published now, and what to do.
	Problem string `json:"problem,omitempty"`
}

// URL is an app's address on the tailnet, or "" without a name or port.
func (i Info) URL(port int) string {
	if i.Name == "" || port == 0 {
		return ""
	}
	return "https://" + i.Name + ":" + strconv.Itoa(port)
}

// Client runs the tailscale command. Tests replace Run.
type Client struct {
	Run func(ctx context.Context, args ...string) ([]byte, error)
}

// Command is the real Run.
func Command(ctx context.Context, args ...string) ([]byte, error) {
	return execx.Run(ctx, execx.Options{Timeout: 30 * time.Second, MaxOutput: 4 << 20}, "tailscale", args...)
}

// Served is an app on the tailnet: its HTTPS port there, and what answers.
// The zero value is an app that isn't.
type Served struct {
	Port   int
	Target string
}

var (
	errNone = errors.New("Tailscale isn't installed on the server")
	nameRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(\.[a-z0-9][a-z0-9-]*)+$`)
)

func (c Client) run(ctx context.Context, args ...string) ([]byte, error) {
	out, err := c.Run(ctx, args...)
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errNone
	}
	return out, err
}

// Info asks Tailscale who this server is and whether it can have a
// certificate.
func (c Client) Info(ctx context.Context) Info {
	out, err := c.run(ctx, "status", "--json", "--peers=false")
	if errors.Is(err, errNone) {
		return Info{Problem: errNone.Error()}
	}
	var st struct {
		BackendState string
		CertDomains  []string
		Self         *struct{ DNSName string }
	}
	if err != nil || json.Unmarshal(out, &st) != nil || st.BackendState != "Running" || st.Self == nil {
		return Info{Problem: "Tailscale isn't connected on the server: run sudo tailscale up there"}
	}
	name := strings.ToLower(strings.TrimSuffix(st.Self.DNSName, "."))
	if !nameRe.MatchString(name) {
		return Info{Problem: "the server has no name on the tailnet: turn on MagicDNS in Tailscale's admin console, under DNS"}
	}
	if len(st.CertDomains) == 0 {
		return Info{Name: name, Problem: "the tailnet has no HTTPS certificates: turn them on in Tailscale's admin console, under DNS"}
	}
	return Info{Name: name}
}

// config is the part of `tailscale serve status --json` that says who has
// which port.
type config struct {
	TCP map[string]json.RawMessage
	Web map[string]struct {
		Handlers map[string]struct{ Proxy string }
	}
	AllowFunnel map[string]bool
	Foreground  map[string]*config
}

func (c Client) config(ctx context.Context) (config, error) {
	var v config
	out, err := c.run(ctx, "serve", "status", "--json")
	if err != nil {
		return v, err
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return v, fmt.Errorf("tailscale serve status: %w", err)
	}
	return v, nil
}

// at is what a port serves: used says something is there, and target is
// where it goes when that is one plain proxy, as this package sets up.
func (v config) at(port int) (used bool, target string) {
	p := strconv.Itoa(port)
	_, used = v.TCP[p]
	for host, on := range v.AllowFunnel {
		if on && strings.HasSuffix(host, ":"+p) {
			return true, ""
		}
	}
	for _, f := range v.Foreground {
		if f != nil {
			if u, _ := f.at(port); u {
				return true, ""
			}
		}
	}
	sites := 0
	for host, web := range v.Web {
		if !strings.HasSuffix(host, ":"+p) {
			continue
		}
		used = true
		sites++
		if h, ok := web.Handlers["/"]; ok && len(web.Handlers) == 1 {
			target = h.Proxy
		}
	}
	if sites != 1 {
		target = ""
	}
	return used, target
}

// Free reports why a port can't be used for an app, or nil.
func (c Client) Free(ctx context.Context, port int) error {
	v, err := c.config(ctx)
	if err != nil {
		return err
	}
	if used, _ := v.at(port); used {
		return taken(port)
	}
	return nil
}

func taken(port int) error {
	return fmt.Errorf("Tailscale already serves something on port %d: pick another (sudo tailscale serve status shows it)", port)
}

// Change goes from what an app had to what it should have. What it had is
// taken down only if it is still what this package put there.
func (c Client) Change(ctx context.Context, had, want Served) error {
	if had == want {
		return nil
	}
	v, err := c.config(ctx)
	if errors.Is(err, errNone) && want.Port == 0 {
		return nil // nothing serves it any more
	}
	if err != nil {
		return err
	}
	if want.Port != 0 {
		if used, target := v.at(want.Port); used && target != want.Target && (want.Port != had.Port || target != had.Target) {
			return taken(want.Port)
		}
	}
	if had.Port != 0 && had.Port != want.Port {
		if _, target := v.at(had.Port); target == had.Target {
			if _, err := c.run(ctx, "serve", "--https="+strconv.Itoa(had.Port), "off"); err != nil {
				return fmt.Errorf("taking down port %d: %w", had.Port, err)
			}
		}
	}
	if want.Port == 0 {
		return nil
	}
	if _, err := c.run(ctx, "serve", "--bg", "--yes", "--https="+strconv.Itoa(want.Port), want.Target); err != nil {
		return fmt.Errorf("publishing on port %d: %w", want.Port, err)
	}
	if v, err = c.config(ctx); err != nil {
		return err
	}
	if _, target := v.at(want.Port); target != want.Target {
		return fmt.Errorf("Tailscale didn't publish port %d", want.Port)
	}
	return nil
}
