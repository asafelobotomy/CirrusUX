package catalogue

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// The files a plan is written to: one compose file for Docker, or Quadlet
// units for Podman.

// q quotes a YAML scalar. A JSON string is a valid YAML double-quoted one.
func q(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// Compose renders the plan as a Docker compose file. Compose gives the
// containers a network of their own, where each answers to its key here.
func (p Plan) Compose() string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	w("# Written by CirrusUX (app store): %s %s. Change it through the panel;", oneLine(p.App.Name), p.App.Tag)
	w("# edits here are replaced on the next update.")
	w("services:")
	for _, x := range p.Boxes() {
		w("  %s:", x.Alias)
		w("    image: %s", q(x.Image))
		w("    container_name: %s", q(x.Name))
		w("    restart: unless-stopped")
		// Nothing in it gains rights it didn't start with (a set-user-ID
		// program, say, in a folder it can write).
		w("    security_opt:")
		w("      - no-new-privileges:true")
		// Docker's usual log grows without end; this kind is rotated. Podman's
		// goes to the journal, which has a limit of its own.
		w("    logging:")
		w("      driver: local")
		if p.App.StopSeconds > 0 {
			w("    stop_grace_period: %ds", p.App.StopSeconds)
		}
		if x.Name == p.Name && len(p.Services) > 0 {
			w("    depends_on:")
			for _, s := range p.Services {
				w("      - %s", s.Alias)
			}
		}
		if len(x.Command) > 0 {
			w("    command:")
			for _, c := range x.Command {
				w("      - %s", q(c))
			}
		}
		if p.shares(x) {
			w("    hostname: %s", q(p.Name))
			w("    networks:")
			if len(p.Services) > 0 {
				w("      - default")
			}
			w("      - shared")
		}
		if x.User != "" {
			w("    user: %s", q(x.User))
		}
		if x.ShmMB > 0 {
			w("    shm_size: %dm", x.ShmMB)
		}
		if len(x.Env) > 0 {
			w("    environment:")
			for _, e := range x.Env {
				w("      %s: %s", e[0], q(strings.ReplaceAll(e[1], "$", "$$"))) // compose fills in a single $
			}
		}
		if len(x.Ports) > 0 {
			w("    ports:")
			for _, pm := range x.Ports {
				w("      - %s", q(pm.publish()))
			}
		}
		if len(x.Mounts) > 0 {
			w("    volumes:")
			for _, m := range x.Mounts {
				w("      - %s", q(m.Host+":"+m.Container+ro(m.ReadOnly)))
			}
		}
		if len(x.Devices) > 0 {
			w("    devices:")
			for _, d := range x.Devices {
				w("      - %s", q(d+":"+d))
			}
		}
		if len(x.GroupAdd) > 0 {
			w("    group_add:")
			for _, g := range x.GroupAdd {
				w("      - %s", q(strconv.Itoa(g)))
			}
		}
		w("    labels:")
		for _, l := range x.Labels {
			w("      %s: %s", l[0], q(l[1]))
		}
	}
	if p.Network != "" {
		w("networks:")
		w("  shared:")
		w("    name: %s", q(p.Network))
		w("    external: true")
	}
	return b.String()
}

// UnitFile is one Quadlet file, for /etc/containers/systemd.
type UnitFile struct{ Name, Text string }

// QuadletName is the main container's unit file; systemd turns it into
// <name>.service.
func (p Plan) QuadletName() string { return "cirrusux-" + p.Name + ".container" }

// NetworkName is the network an app with services has to itself. Its unit
// file has a dot more, so its service can't be another app's.
func (p Plan) NetworkName() string { return "cirrusux-" + p.Name }

// apart ends a network's unit. Podman passes traffic between its networks
// unless they say not to, so an app could reach another network's by address.
const apart = "\nOptions=isolate=true\n"

// Units are the plan's Quadlet files, the main container's last. Starting
// or stopping that one starts or stops the services with it.
func (p Plan) Units() []UnitFile {
	var out []UnitFile
	head := func() string {
		return fmt.Sprintf("# Written by CirrusUX (app store): %s %s. Change it through the panel;\n# edits here are replaced on the next update.\n", oneLine(p.App.Name), p.App.Tag)
	}
	if len(p.Services) > 0 {
		out = append(out, UnitFile{p.NetworkName() + ".net.network", head() + "[Network]\nNetworkName=" + p.NetworkName() + apart})
	}
	if p.Network != "" {
		// The same text whichever app writes it: it belongs to all of them.
		out = append(out, UnitFile{p.Network + ".network", "# Written by CirrusUX (app store): the network some apps share.\n[Network]\nNetworkName=" + p.Network + apart})
	}
	for _, x := range p.Boxes() {
		out = append(out, UnitFile{"cirrusux-" + x.Name + ".container", head() + p.unit(x)})
	}
	return out
}

// Quadlet is every unit's text in one, for showing.
func (p Plan) Quadlet() string {
	units := p.Units()
	if len(units) == 1 {
		return units[0].Text
	}
	var b strings.Builder
	for i, u := range units {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "# ---- %s ----\n%s", u.Name, u.Text)
	}
	return b.String()
}

func (p Plan) unit(x Box) string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	main := x.Name == p.Name
	w("[Unit]")
	if main {
		w("Description=%s (CirrusUX app store)", unitValue(p.App.Name))
	} else {
		w("Description=%s: %s (CirrusUX app store)", unitValue(p.App.Name), x.Alias)
		// Stopped and restarted together with the app itself.
		w("PartOf=cirrusux-%s.service", p.Name)
	}
	w("Wants=network-online.target")
	w("After=network-online.target")
	if len(x.Mounts) > 0 {
		// Started once the disks are there, not on the empty folders under them.
		var on []string
		for _, m := range x.Mounts {
			on = append(on, unitValue(m.Host))
		}
		w("RequiresMountsFor=%s", strings.Join(on, " "))
	}
	if main {
		for _, s := range p.Services {
			w("Wants=cirrusux-%s.service", s.Name)
			w("After=cirrusux-%s.service", s.Name)
		}
	}
	w("")
	w("[Container]")
	w("ContainerName=%s", x.Name)
	w("Image=%s", x.Image)
	if len(p.Services) > 0 {
		w("Network=%s.net.network", p.NetworkName())
	}
	if p.shares(x) {
		w("HostName=%s", p.Name)
		w("Network=%s.network", p.Network)
	}
	if len(p.Services) > 0 || p.shares(x) {
		w("PodmanArgs=--network-alias=%s", x.Alias)
	}
	// With NoNewPrivileges, Podman's own AppArmor profile keeps a
	// container's processes from signalling each other: the app can't stop
	// its programs, and is killed at every stop. Ours allows it; without
	// ours, stopping cleanly matters more.
	if p.AppArmor != NoAppProfile {
		w("NoNewPrivileges=true")
	}
	if p.AppArmor == AppProfile {
		w("PodmanArgs=--security-opt=apparmor=%s", AppProfile)
	}
	if len(x.Command) > 0 {
		var args []string
		for _, c := range x.Command {
			args = append(args, unitQuote(c))
		}
		w("Exec=%s", strings.Join(args, " "))
	}
	if x.User != "" {
		w("User=%s", x.User)
	}
	if x.ShmMB > 0 {
		w("PodmanArgs=--shm-size=%dm", x.ShmMB)
	}
	if p.App.StopSeconds > 0 {
		// Podman before 5 makes no service of a unit with StopTimeout=.
		w("PodmanArgs=--stop-timeout=%d", p.App.StopSeconds)
	}
	for _, e := range x.Env {
		// Quadlet copies the value into the service's command line, where
		// systemd fills in ${NAME} and $NAME from its own variables; a
		// doubled $ stays one.
		w("Environment=%s", unitQuote(e[0]+"="+strings.ReplaceAll(e[1], "$", "$$")))
	}
	for _, pm := range x.Ports {
		w("PublishPort=%s", pm.publish())
	}
	for _, m := range x.Mounts {
		w("Volume=%s", unitQuote(m.Host+":"+m.Container+ro(m.ReadOnly)))
	}
	for _, d := range x.Devices {
		w("AddDevice=%s", unitQuote(d))
	}
	for _, g := range x.GroupAdd {
		w("GroupAdd=%d", g)
	}
	for _, l := range x.Labels {
		w("Label=%s", unitQuote(l[0]+"="+l[1]))
	}
	w("")
	w("[Service]")
	if check := mediaCheck(x.Mounts); check != "" {
		w("%s", check)
	}
	w("Restart=always")
	if p.App.StopSeconds > 0 {
		w("TimeoutStopSec=%d", p.App.StopSeconds+stopSpare)
	}
	if main {
		w("")
		w("[Install]")
		w("WantedBy=multi-user.target")
	}
	return b.String()
}

// mediaCheck is the unit's line that looks at the media folders again before
// every start, at boot and after a crash too: apps can write in there, so
// one of them may have become a link out since (appjob.MediaStays). The
// folders hold no character systemd would act on (hostPathRe).
func mediaCheck(mounts []Mount) string {
	var folders []string
	for _, m := range mounts {
		if m.Media {
			folders = append(folders, m.Host)
		}
	}
	if len(folders) == 0 {
		return ""
	}
	return "ExecStartPre=/usr/local/sbin/cirrusux-helper media-check " + strings.Join(folders, " ")
}

func ro(readOnly bool) string {
	if readOnly {
		return ":ro"
	}
	return ""
}

// unitQuote quotes a systemd value when it holds spaces, quotes or
// backslashes; % is doubled, as systemd would expand it.
func unitQuote(s string) string {
	s = strings.ReplaceAll(oneLine(s), "%", "%%")
	if !strings.ContainsAny(s, " \t\"'\\") {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func unitValue(s string) string { return strings.ReplaceAll(oneLine(s), "%", "%%") }
