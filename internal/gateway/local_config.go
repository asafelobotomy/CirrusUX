package gateway

import (
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
)

// LocalConfig is the panel's own address on the local network (local.go):
// HTTPS with a password of its own, for when there's no Tailscale or
// reverse proxy in front. Off unless Listen is set.
type LocalConfig struct {
	Listen string // e.g. ":8443"; "" leaves it off
	// User is the name signed-in people get in the audit log.
	User string
	// Allow are the addresses that may open it at all; others get 403.
	Allow []netip.Prefix
	// Cert and Key are a certificate of your own (PEM files). Without
	// them the gateway makes a self-signed one in its data folder.
	Cert, Key string
}

// On reports whether the local address is set.
func (l LocalConfig) On() bool { return l.Listen != "" }

// localPrivate are the networks a home LAN or a tailnet uses: loopback,
// RFC 1918, link-local, Tailscale's 100.64.0.0/10 and IPv6 unique local.
const localPrivate = "127.0.0.0/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,169.254.0.0/16,fe80::/10,100.64.0.0/10,fc00::/7"

func (c *Config) localFromEnv() error {
	l := LocalConfig{
		Listen: strings.TrimSpace(os.Getenv("CIRRUS_LOCAL_LISTEN")),
		User:   env("CIRRUS_LOCAL_USER", "local"),
		Cert:   os.Getenv("CIRRUS_LOCAL_TLS_CERT"),
		Key:    os.Getenv("CIRRUS_LOCAL_TLS_KEY"),
	}
	if strings.EqualFold(l.Listen, "off") {
		l.Listen = ""
	}
	if l.Listen != "" {
		if _, port, err := net.SplitHostPort(l.Listen); err != nil || port == "" || port == "0" {
			return fmt.Errorf("CIRRUS_LOCAL_LISTEN must be an address and port, e.g. :8443 or 192.0.2.10:8443, not %q", l.Listen)
		}
		if l.Listen == c.Listen {
			return fmt.Errorf("CIRRUS_LOCAL_LISTEN must differ from CIRRUS_LISTEN (%s)", c.Listen)
		}
	}
	if (l.Cert == "") != (l.Key == "") {
		return fmt.Errorf("CIRRUS_LOCAL_TLS_CERT and CIRRUS_LOCAL_TLS_KEY go together: set both or neither")
	}
	if strings.ContainsAny(l.User, " \t\r\n") || len(l.User) > 64 {
		return fmt.Errorf("CIRRUS_LOCAL_USER must be one word of up to 64 characters")
	}
	l.User = strings.ToLower(l.User)
	var err error
	if l.Allow, err = parsePrefixes(env("CIRRUS_LOCAL_ALLOW", localPrivate)); err != nil {
		return fmt.Errorf("CIRRUS_LOCAL_ALLOW: %w", err)
	}
	c.Local = l
	return nil
}
