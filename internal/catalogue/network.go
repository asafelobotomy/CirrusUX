package catalogue

import (
	"fmt"
	"slices"

	"cirrusux/internal/version"
)

// How apps reach each other. Every app has a network to itself, so one that
// works with another (Sonarr hands its downloads to qBittorrent) would have
// to go out through the server's own address, which the firewall closes to
// containers. Apps that name the same network are on it together, and
// answer there under their ids: http://qbittorrent:8090.

// NetworkSince is the first CirrusUX that knows a shared network, a port
// that is the same inside, and {{port:name}}. A definition that uses one
// must set minVersion to this or later, as for secrets.
const NetworkSince = "0.16.0"

func (a App) hasPort(name string) bool {
	return slices.ContainsFunc(a.Ports, func(p Port) bool { return p.Name == name })
}

// checkNetwork checks the shared network's name, and that a definition
// using anything this file added says which CirrusUX it needs.
func (a App) checkNetwork() error {
	if a.Network != "" && !wordRe.MatchString(a.Network) {
		return fmt.Errorf("network %q: a lowercase word", a.Network)
	}
	uses := a.Network != "" || slices.ContainsFunc(a.Ports, func(p Port) bool { return p.Same })
	env := slices.Clone(a.Env)
	for _, s := range a.Services {
		env = append(env, s.Env...)
	}
	for _, e := range env {
		for _, m := range placeRe.FindAllStringSubmatch(e.Value, -1) {
			uses = uses || m[1] == "port"
		}
	}
	if uses && (a.MinVersion == "" || !version.AtLeast(a.MinVersion, NetworkSince)) {
		return fmt.Errorf("it uses a shared network, a port that is the same inside or {{port:name}}: set minVersion to %s or later", NetworkSince)
	}
	return nil
}

// shares reports whether a container is on the shared network: only an
// app's main one, never its database.
func (p Plan) shares(x Box) bool { return p.Network != "" && x.Name == p.Name }

// AsAppsUser reports whether the main container touches files as the apps'
// own user: it runs as that user, or is told to switch to it.
func (p Plan) AsAppsUser() bool {
	if p.User != "" {
		return true
	}
	return slices.ContainsFunc(p.App.Env, func(e Env) bool { return e.Value == "{{uid}}" })
}
