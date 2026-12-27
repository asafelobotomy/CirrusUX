package idle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

// ServedConns are the connections from the server itself to a port that is
// published on the tailnet: that is Tailscale handing on somebody's request.
// With Podman the connection tracker shows them (ParseConntrack); with
// Docker they end at docker-proxy, and look like the server's own.
func ServedConns(conns []Conn, ports map[int]bool, cfg Config) []Conn {
	var out []Conn
	for _, c := range conns {
		if ports[c.Port] && c.Peer.Unmap().IsLoopback() && (len(cfg.WatchPorts) == 0 || slices.Contains(cfg.WatchPorts, c.Port)) {
			out = append(out, c)
		}
	}
	return out
}

// ServedPorts are the ports of the installed apps that have an HTTPS
// address on the tailnet, from their records (appjob.Record).
func ServedPorts(dir string) map[int]bool {
	out := map[int]bool{}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	for _, f := range files {
		var r struct {
			MainPort int `json:"mainPort"`
			Options  struct {
				Tailnet int `json:"tailnet"`
			} `json:"options"`
		}
		if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &r) == nil && r.Options.Tailnet != 0 {
			out[r.MainPort] = true
		}
	}
	return out
}
