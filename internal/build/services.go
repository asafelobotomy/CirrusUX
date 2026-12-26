package build

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Services are programs a step's tests talk to, such as a database: each
// runs in a container of its own beside the step, from before its first
// command until after its last. They share the step's network, so the step
// reaches them at localhost or by name, and nothing else can.

// MaxServices is how many a step may have.
const MaxServices = 5

// Service is one of a step's services.
type Service struct {
	Name  string            `json:"name"`
	Image string            `json:"image"`
	Env   map[string]string `json:"env,omitempty"`
	// Args are given to the image's own start command.
	Args []string `json:"args,omitempty"`
	// Ready is a command run inside the service until it succeeds; the
	// step starts after that.
	Ready string `json:"ready,omitempty"`
	// Root runs it as root inside its container, as Step.Root.
	Root bool `json:"root,omitempty"`
}

func readServices(where string, v any) ([]Service, error) {
	if v == nil {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%s: services: write a list, each starting with - name:", where)
	}
	var out []Service
	for i, x := range list {
		at := fmt.Sprintf("%s: service %d", where, i+1)
		m, ok := x.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: write name: and image:", at)
		}
		if err := onlyKeys(m, at, "name", "image", "env", "args", "ready", "root"); err != nil {
			return nil, err
		}
		var s Service
		var err error
		for _, f := range []struct {
			key  string
			to   *string
			need bool
		}{{"name", &s.Name, true}, {"image", &s.Image, true}, {"ready", &s.Ready, false}} {
			t, ok := m[f.key].(string)
			if !ok && (f.need || m[f.key] != nil) {
				return nil, fmt.Errorf("%s: %s: write it as text", at, f.key)
			}
			*f.to = t
		}
		if s.Args, err = textList(m["args"], at+": args: write a list, one per line"); err != nil {
			return nil, err
		}
		if s.Env, err = readEnv(at, m["env"]); err != nil {
			return nil, err
		}
		if s.Root, err = readBool(at, "root", m["root"]); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func checkServices(where string, list []Service) error {
	if len(list) > MaxServices {
		return fmt.Errorf("%s: services: up to %d", where, MaxServices)
	}
	seen := map[string]bool{"localhost": true}
	for i, s := range list {
		at := fmt.Sprintf("%s: service %d", where, i+1)
		if !serviceNameRe.MatchString(s.Name) {
			return fmt.Errorf("%s: name: lower-case letters, digits and -, up to 40", at)
		}
		at = where + ": service " + s.Name
		if seen[s.Name] {
			return fmt.Errorf("%s: the name is taken", at)
		}
		seen[s.Name] = true
		if err := checkImage(at, s.Image); err != nil {
			return err
		}
		if err := checkEnv(at, s.Env); err != nil {
			return err
		}
		if len(s.Args) > MaxCommands {
			return fmt.Errorf("%s: args: up to %d", at, MaxCommands)
		}
		for _, a := range append([]string{s.Ready}, s.Args...) {
			if len(a) > MaxCommandLen || strings.ContainsRune(a, 0) {
				return fmt.Errorf("%s: a command or argument is too long", at)
			}
		}
	}
	return nil
}

// ServiceName is the container of service k of step i.
func ServiceName(job string, i, k int) string {
	return ContainerName(job, i) + "-s" + strconv.Itoa(k+1)
}

// ServiceArgs is the `docker run` or `podman run` that starts service k of
// step i in the background. The first service joins the build network,
// firewall and all; the others and the step join the first one's. Like a
// step, a service is an unprivileged user with no capabilities unless it
// asks for root. Its files are writable, since servers keep state.
//
// Under Podman it goes without no-new-privileges: with it, Debian's
// AppArmor profile stops a container's processes from signalling each
// other, and PostgreSQL never gets ready. A set-user-ID program can then
// make a service root in its own container, but one without capabilities.
func ServiceArgs(runtime string, r Request, i, k int, lim Limits) []string {
	all := r.Pipeline.Steps[i].Services
	s := all[k]
	mem := strconv.Itoa(lim.MemoryMB) + "m"
	args := []string{"run", "--detach", "--name", ServiceName(r.Job, i, k)}
	if k == 0 {
		args = append(args, "--network", Network)
		for _, x := range all {
			args = append(args, "--add-host", x.Name+":127.0.0.1")
		}
	} else {
		args = append(args, "--network", "container:"+ServiceName(r.Job, i, 0))
	}
	user := fmt.Sprintf("%d:%d", UID, UID)
	if s.Root {
		user = "0:0"
	}
	args = append(args, "--cap-drop", "ALL", "--user", user)
	if runtime != "podman" {
		args = append(args, "--security-opt", "no-new-privileges")
	}
	if s.Root {
		for _, c := range rootCaps {
			args = append(args, "--cap-add", c)
		}
	}
	args = append(args, "--memory", mem, "--memory-swap", mem, "--cpus", strconv.Itoa(lim.CPUs),
		"--pids-limit", strconv.Itoa(lim.Pids), "--label", "cirrusux.build="+r.Job)
	for _, e := range slices.Sorted(maps.Keys(s.Env)) {
		args = append(args, "--env", e+"="+s.Env[e])
	}
	return append(append(args, ServiceImage(s.Image)), s.Args...)
}

// ServiceImage is a service's image with its registry. Docker takes a name
// without one to be Docker Hub's; Podman refuses it unless its own list of
// short names has it, which mysql, postgres and redis aren't on.
func ServiceImage(image string) string {
	first, _, path := strings.Cut(image, "/")
	switch {
	case !path:
		return "docker.io/library/" + image
	case strings.ContainsAny(first, ".:") || first == "localhost":
		return image
	}
	return "docker.io/" + image
}
