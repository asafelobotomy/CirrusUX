package catalogue

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"cirrusux/internal/version"
)

// ServicesSince is the first CirrusUX that knows services. A definition
// that has any must set minVersion to this or later, as for secrets.
const ServicesSince = "0.16.0"

const (
	maxServices = 8
	maxCommand  = 40
)

// Service is a container an app runs beside its main one, such as its
// database. The app's containers share a network of their own, on which a
// service answers under its Name. It publishes no port, sees no media and
// no device, and starts before the main container.
type Service struct {
	Name   string `json:"name"`
	Image  string `json:"image"`
	Tag    string `json:"tag"`
	Digest string `json:"digest"`
	// Command replaces the image's own arguments, one per entry.
	Command []string `json:"command,omitempty"`
	// Volumes are config, cache or data, in the app's own folder; their
	// names are unique across the whole app.
	Volumes []Volume `json:"volumes,omitempty"`
	// Env are fixed values; choices belong to the main container.
	Env       []Env `json:"env,omitempty"`
	RunAsUser bool  `json:"runAsUser,omitempty"`
	// ShmMB is the size of /dev/shm, which PostgreSQL may need larger.
	ShmMB int `json:"shmMB,omitempty"`
}

// ImageRef is the full pinned reference: image:tag@digest.
func (s Service) ImageRef() string { return s.Image + ":" + s.Tag + "@" + s.Digest }

// ImageRefs are every image the app runs, the main one first.
func (a App) ImageRefs() []string {
	refs := []string{a.ImageRef()}
	for _, s := range a.Services {
		if !slices.Contains(refs, s.ImageRef()) {
			refs = append(refs, s.ImageRef())
		}
	}
	return refs
}

// AllVolumes are the volumes of every container.
func (a App) AllVolumes() []Volume {
	out := slices.Clone(a.Volumes)
	for _, s := range a.Services {
		out = append(out, s.Volumes...)
	}
	return out
}

// A service's name is a host name.
var serviceRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)

// checkServices checks them all; vols are the main container's volume names.
func (a App) checkServices(vols map[string]bool) error {
	if len(a.Services) == 0 {
		return nil
	}
	if len(a.Services) > maxServices {
		return fmt.Errorf("at most %d services", maxServices)
	}
	if a.MinVersion == "" || !version.AtLeast(a.MinVersion, ServicesSince) {
		return fmt.Errorf("it has services: set minVersion to %s or later", ServicesSince)
	}
	seen := map[string]bool{a.ID: true} // the main container answers to the app's id
	for _, s := range a.Services {
		bad := func(f string, args ...any) error {
			return fmt.Errorf("service %s: "+f, append([]any{s.Name}, args...)...)
		}
		switch {
		case !serviceRe.MatchString(s.Name) || seen[s.Name]:
			return fmt.Errorf("service name %q: a unique lowercase word, not the app's own id", s.Name)
		case !imageRe.MatchString(s.Image):
			return bad("image %q: registry/name without a tag", s.Image)
		case !ValidPin(s.Tag, s.Digest):
			return bad("an exact tag (never latest) and its sha256 digest")
		case len(s.Command) > maxCommand:
			return bad("at most %d arguments", maxCommand)
		case s.ShmMB < 0 || s.ShmMB > 4096:
			return bad("shmMB: up to 4096")
		}
		seen[s.Name] = true
		for _, c := range s.Command {
			// Compose and systemd would both fill in a $.
			if c == "" || !plainLine(c) || strings.Contains(c, "$") {
				return bad("command: each argument is one line of text without $")
			}
		}
		paths := map[string]bool{}
		for _, v := range s.Volumes {
			switch {
			case !wordRe.MatchString(v.Name) || vols[v.Name]:
				return bad("volume name %q: a lowercase word, unique in the app", v.Name)
			case !insidePathRe.MatchString(v.Path) || path.Clean(v.Path) != v.Path || v.Path == "/" || paths[v.Path]:
				return bad("volume %s: path %q must be a clean, unique absolute path", v.Name, v.Path)
			case !slices.Contains([]string{KindConfig, KindCache, KindData}, v.Kind) || v.Writable:
				return bad("volume %s: kind config, cache or data", v.Name)
			}
			vols[v.Name], paths[v.Path] = true, true
		}
		names := map[string]bool{}
		for _, e := range s.Env {
			switch {
			case !envRe.MatchString(e.Name) || names[e.Name]:
				return bad("env %q: a unique UPPER_CASE name", e.Name)
			case e.Value == "" || len(e.Choices) > 0 || e.Default != "":
				return bad("env %s: a fixed value", e.Name)
			}
			if p, ok := a.checkPlaceholders(e.Value); !ok {
				return bad("env %s: unknown placeholder %s", e.Name, p)
			}
			names[e.Name] = true
		}
	}
	return nil
}

// Box is one container of a plan, as it runs.
type Box struct {
	// Name is the container's name: the app's id, or id.service. An id
	// holds no dot, so the two can't be mixed up.
	Name string
	// Alias is the name it answers to on the app's own network.
	Alias    string
	Image    string
	Command  []string
	Env      [][2]string
	Ports    []PortMap
	Mounts   []Mount
	Devices  []string
	GroupAdd []int
	User     string
	ShmMB    int
	Labels   [][2]string
}

// Boxes are the plan's containers in the order they start: services first,
// the main one last.
func (p Plan) Boxes() []Box {
	return append(slices.Clone(p.Services), Box{Name: p.Name, Alias: p.Name, Image: p.App.ImageRef(), Env: p.Env, Ports: p.Ports, Mounts: p.Mounts,
		Devices: p.Devices, GroupAdd: p.GroupAdd, User: p.User, Labels: p.Labels})
}

// AllMounts are the mounts of every container.
func (p Plan) AllMounts() []Mount {
	var out []Mount
	for _, b := range p.Boxes() {
		out = append(out, b.Mounts...)
	}
	return out
}

// resolveServices turns the app's services into boxes.
func resolveServices(a App, o Options, h Host, vars map[string]string) []Box {
	var out []Box
	for _, s := range a.Services {
		b := Box{Name: a.ID + "." + s.Name, Alias: s.Name, Image: s.ImageRef(), Command: s.Command, ShmMB: s.ShmMB,
			Labels: [][2]string{{"io.cirrusux.app", a.ID}, {"io.cirrusux.service", s.Name}, {"io.cirrusux.version", s.Tag}}}
		for _, v := range s.Volumes {
			b.Mounts = append(b.Mounts, Mount{Host: o.OwnFolder(h, a.ID, v), Container: v.Path})
		}
		for _, e := range s.Env {
			b.Env = append(b.Env, [2]string{e.Name, fill(e.Value, vars, h.Secrets)})
		}
		if s.RunAsUser {
			b.User = vars["uid"] + ":" + vars["gid"]
		}
		out = append(out, b)
	}
	return out
}

// ValidImage reports whether s names an image with its registry, without a
// tag.
func ValidImage(s string) bool { return imageRe.MatchString(s) && !strings.Contains(s, "..") }

// ValidTag reports whether t is an exact version, never latest.
func ValidTag(t string) bool { return tagRe.MatchString(t) && t != "latest" }
