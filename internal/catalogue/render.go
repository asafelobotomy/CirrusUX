package catalogue

import (
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Host is what the server says about itself when an app is installed.
type Host struct {
	AppsDir    string         // /srv/cirrusux/apps
	TZ         string         // IANA zone for {{tz}}
	UID, GID   int            // the apps' own user, for {{uid}}, {{gid}} and RunAsUser
	Groups     map[string]int // host group name → gid, for devices' HostGroups
	MediaRoots []string       // folders media may be chosen from
	// Places are other folders apps may keep their data or cache in, each on
	// a disk root chose (places.go).
	Places []string
	// BindAddress publishes ports on one address only (a LAN or tailnet
	// address, or 127.0.0.1); empty publishes on all of them.
	BindAddress string
	// TailnetName is this server's name on the tailnet, for {{url:name}};
	// "" when it has none.
	TailnetName string
	// AppArmor is how Podman's containers get along with the server's
	// AppArmor: "" where it's off, AppProfile where setup's profile is
	// loaded, NoAppProfile where it isn't.
	AppArmor string
	// Names are what this server is called on the network and the tailnet,
	// for {{hosts}}.
	Names []string
	// Secrets are this app's generated secrets, by name, for
	// {{secret:name}}. Only the root helper has them; without one, its
	// place shows masked.
	Secrets map[string]string
}

// AppProfile is the AppArmor profile apps run with under Podman
// (deploy/host/files/cirrusux-app.apparmor), and NoAppProfile says the
// server has AppArmor but not that.
const (
	AppProfile   = "cirrusux-app"
	NoAppProfile = "missing"
)

// Options are the owner's choices on the app's page. Every key must name a
// port, volume, variable or device of the app.
type Options struct {
	Ports   map[string]int    `json:"ports,omitempty"`   // port name → host port
	Media   map[string]string `json:"media,omitempty"`   // media volume name → host folder
	Env     map[string]string `json:"env,omitempty"`     // env name → one of its choices
	Devices map[string]bool   `json:"devices,omitempty"` // optional device path → on
	Places  map[string]string `json:"places,omitempty"`  // data or cache volume name → one of Host.Places
	Tailnet int               `json:"tailnet,omitempty"` // HTTPS port on the tailnet for the main port; 0: none
	Local   bool              `json:"local,omitempty"`   // the main port is for the server itself only
}

// Empty reports whether nothing was chosen.
func (o Options) Empty() bool {
	return len(o.Ports) == 0 && len(o.Media) == 0 && len(o.Env) == 0 && len(o.Devices) == 0 && len(o.Places) == 0 && o.Tailnet == 0 && !o.Local
}

// ParseOptions reads options sent by the panel: one JSON object, unknown
// fields and anything after it refused.
func ParseOptions(s string) (Options, error) {
	var o Options
	dec := json.NewDecoder(strings.NewReader(s))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&o); err != nil {
		return o, err
	}
	if dec.More() {
		return o, fmt.Errorf("unexpected data after the options")
	}
	if _, err := dec.Token(); err != io.EOF {
		return o, fmt.Errorf("unexpected data after the options")
	}
	return o, nil
}

// Plan is a definition with the owner's choices applied: exactly what runs.
type Plan struct {
	App      App
	Name     string // container name: the app's id
	Env      [][2]string
	Ports    []PortMap
	Mounts   []Mount
	Devices  []string
	GroupAdd []int
	User     string
	Labels   [][2]string
	Services []Box // the containers beside the main one
	// Files are written before the first start, where they aren't there.
	Files []SeedFile
	// Network is the one it shares with other apps (network.go), or "".
	Network  string
	AppArmor string // Host.AppArmor
	// Secrets: a variable holds a generated secret, so the files this plan
	// is written to are for root only.
	Secrets bool
	// SecretValues are those secrets by name, for the root helper, which
	// keeps them out of the files.
	SecretValues map[string]string `json:"-"`
}

type PortMap struct {
	Name            string // the definition's name for it
	Bind            string // address to publish on; empty: all
	Host, Container int
	Protocol        string
}

// publish is "[addr:]host:container/proto" for compose and Quadlet alike.
func (pm PortMap) publish() string {
	s := fmt.Sprintf("%d:%d/%s", pm.Host, pm.Container, pm.Protocol)
	if pm.Bind == "" {
		return s
	}
	if strings.Contains(pm.Bind, ":") {
		return "[" + pm.Bind + "]:" + s
	}
	return pm.Bind + ":" + s
}

type Mount struct {
	Host, Container string
	ReadOnly        bool
	// Media: one of the owner's folders, not the app's own.
	Media bool
}

// Host folders: no spaces or shell-special characters, so they mean the
// same thing in YAML, systemd units and the job that creates them.
var hostPathRe = regexp.MustCompile(`^/[A-Za-z0-9._/@+-]*$`)

// Resolve applies the owner's options to a definition, checking each one.
func Resolve(a App, o Options, h Host) (Plan, error) {
	p := Plan{App: a, Name: a.ID, AppArmor: h.AppArmor}
	bad := func(f string, args ...any) (Plan, error) { return Plan{}, fmt.Errorf(a.ID+": "+f, args...) }

	for k := range o.Ports {
		if !slices.ContainsFunc(a.Ports, func(x Port) bool { return x.Name == k }) {
			return bad("no port named %q", k)
		}
	}
	vars := map[string]string{"tz": h.TZ, "uid": strconv.Itoa(h.UID), "gid": strconv.Itoa(h.GID)}
	if err := o.checkAddress(a); err != nil {
		return bad("%v", err)
	}
	main := a.MainPort()
	vars["url:"+main.Name] = o.address(h)
	used := map[string]bool{}
	for _, port := range a.Ports {
		host := port.Host
		if v, ok := o.Ports[port.Name]; ok {
			host = v
		}
		proto := port.Protocol
		if proto == "" {
			proto = "tcp"
		}
		key := strconv.Itoa(host) + "/" + proto
		if host < 1024 || host > 65535 || used[key] {
			return bad("port %s: host port %d must be 1024–65535 and not used twice", port.Name, host)
		}
		used[key] = true
		inside := port.Container
		if port.Same {
			inside = host
		}
		bind := h.BindAddress
		if o.Local && port.Name == main.Name {
			bind = loopback
		}
		p.Ports = append(p.Ports, PortMap{Name: port.Name, Bind: bind, Host: host, Container: inside, Protocol: proto})
		vars["port:"+port.Name] = strconv.Itoa(host)
	}

	if h.BindAddress != "" {
		if _, err := netip.ParseAddr(h.BindAddress); err != nil {
			return bad("bind address %q isn't an IP address", h.BindAddress)
		}
	}
	if !path.IsAbs(h.AppsDir) || !hostPathRe.MatchString(h.AppsDir) {
		return bad("the apps folder %q isn't a plain absolute path", h.AppsDir)
	}
	for k := range o.Media {
		if !slices.ContainsFunc(a.Volumes, func(v Volume) bool { return v.Name == k && v.Kind == KindMedia }) {
			return bad("no media folder named %q", k)
		}
	}
	if err := o.checkPlaces(a, h); err != nil {
		return bad("%v", err)
	}
	for _, v := range a.Volumes {
		if v.Kind != KindMedia {
			p.Mounts = append(p.Mounts, Mount{Host: o.OwnFolder(h, a.ID, v), Container: v.Path})
			continue
		}
		folder, ok := o.Media[v.Name]
		if !ok {
			return bad("choose a folder for %s", labelOr(v.Label, v.Name))
		}
		if err := mediaFolder(labelOr(v.Label, v.Name), folder, h); err != nil {
			return bad("%v", err)
		}
		p.Mounts = append(p.Mounts, Mount{Host: folder, Container: v.Path, ReadOnly: !v.Writable, Media: true})
	}

	for k := range o.Env {
		if !slices.ContainsFunc(a.Env, func(e Env) bool { return e.Name == k && len(e.Choices) > 0 }) {
			return bad("no choice named %q", k)
		}
	}
	for _, e := range a.Env {
		if len(e.Choices) > 0 {
			v, ok := o.Env[e.Name]
			if !ok {
				v = e.Default
			}
			if !slices.Contains(e.Choices, v) {
				return bad("%s must be one of %s", e.Name, strings.Join(e.Choices, ", "))
			}
			p.Env = append(p.Env, [2]string{e.Name, v})
			continue
		}
		// Only an address the app doesn't have fills in to nothing, and some
		// apps refuse an empty one.
		if v := fill(e.Value, vars, h.Secrets); v != "" {
			p.Env = append(p.Env, [2]string{e.Name, v})
		}
	}

	for k := range o.Devices {
		if !slices.ContainsFunc(a.Devices, func(d Device) bool { return d.Path == k && d.Optional }) {
			return bad("no optional device %q", k)
		}
	}
	for _, d := range a.Devices {
		if d.Optional && !o.Devices[d.Path] {
			continue
		}
		p.Devices = append(p.Devices, d.Path)
		for _, g := range d.HostGroups {
			gid, ok := h.Groups[g]
			if !ok {
				return bad("device %s needs the host group %q, which this server doesn't have", d.Path, g)
			}
			if !slices.Contains(p.GroupAdd, gid) {
				p.GroupAdd = append(p.GroupAdd, gid)
			}
		}
	}

	p.Secrets = len(a.SecretNames()) > 0
	if p.Secrets {
		p.SecretValues = h.Secrets
	}
	p.Services = resolveServices(a, o, h, vars)
	p.Files = a.seeds(o, h, vars)
	if a.Network != "" {
		p.Network = "cirrusux." + a.Network
	}
	if a.RunAsUser {
		p.User = fmt.Sprintf("%d:%d", h.UID, h.GID)
	}
	p.Labels = [][2]string{{"io.cirrusux.app", a.ID}, {"io.cirrusux.version", a.Tag}}
	return p, nil
}

func labelOr(label, name string) string {
	if label != "" {
		return label
	}
	return name
}
