package gateway

import (
	"net"
	"net/http"
	"slices"
	"strings"

	"cirrusux/internal/snapshot"
)

// Cookies don't keep to a port: a browser sends the panel's session cookie
// to every HTTPS address of the same name. Apps with an HTTPS address on
// the tailnet all have the server's name, so while there is one, the panel
// takes no password under that name: an app would get the session. Signing
// in with Tailscale uses no cookie and isn't affected.

// sharesName reports a request to a name that apps answer on as well.
func (s *Server) sharesName(r *http.Request) bool {
	snap := s.store.Snapshot()
	if snap == nil || snap.AppsHost == nil || snap.AppsHost.Tailnet == nil {
		return false
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	name := snap.AppsHost.Tailnet.Name
	return name != "" && strings.EqualFold(strings.TrimSuffix(host, "."), name) &&
		slices.ContainsFunc(snap.Apps, func(a snapshot.App) bool { return a.URL != "" })
}
