package build

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// How a step's container runs. None of this comes from the pipeline: a
// pipeline names an image and commands, and the rest is fixed here.
const (
	// Network is the container network every build step joins: not the
	// host's, and kept off the local network by Firewall.
	Network = "cirrusux-build"
	// Bridge is that network's interface on the host, which the firewall
	// rules match.
	Bridge = "cirrusbuild0"
	// DefaultSubnet is the network's addresses unless BUILD_SUBNET says
	// otherwise.
	DefaultSubnet = "10.231.0.0/24"
	// UID runs every step: not root, and no user the host has.
	UID = 65532
	// Workspace is where the source is, inside each step.
	Workspace = "/workspace"
	// CacheMount is where a pipeline's cache folder is, in each step.
	CacheMount = "/cache"
	// SecretsMount is where a step's secrets are, one read-only file each,
	// until the step's script has put them in its environment.
	SecretsMount = "/run/cirrus-secrets"
	// Home is the steps' home folder, inside the workspace so that caches
	// (Go's, npm's) carry on to later steps.
	Home = Workspace + "/.cirrus-home"
)

// Limits are the helper's own settings for each step's container.
type Limits struct {
	MemoryMB int
	CPUs     int
	Pids     int
	// Modules is the host's kernel modules folder, if it has one, for
	// privileged steps to load modules from.
	Modules string
	// AppArmor is the profile steps run with; "" is the runtime's own.
	AppArmor string
}

// ContainerName is a step's container: one per step, removed after it.
func ContainerName(job string, step int) string {
	return "cirrusux-build-" + job + "-" + strconv.Itoa(step+1)
}

// RunArgs is the argument list for `docker run` or `podman run` (the same
// for both) for step i of a build, with the source at workspace on the
// host. secrets is the host folder holding the step's secrets as files, or
// "" when it has none.
//
// Nothing a pipeline or a secret names ever reaches the runtime client's
// own environment: the client runs as root on the host, and a name like
// LD_PRELOAD or CONTAINERS_CONF there would be root's to obey. Secrets go
// in as files, and the step's own shell turns them into variables.
func RunArgs(r Request, i int, workspace, cache, secrets string, lim Limits) []string {
	s := r.Pipeline.Steps[i]
	mem := strconv.Itoa(lim.MemoryMB) + "m"
	network := Network
	if len(s.Services) > 0 {
		network = "container:" + ServiceName(r.Job, i, 0)
	}
	args := []string{"run", "--rm", "--name", ContainerName(r.Job, i), "--network", network}
	args = append(args, userArgs(s, lim)...)
	args = append(args,
		"--tmpfs", "/tmp:rw,exec,nosuid,nodev,size=1g",
		"--memory", mem, "--memory-swap", mem,
		"--cpus", strconv.Itoa(lim.CPUs),
		"--pids-limit", strconv.Itoa(lim.Pids),
		"--mount", "type=bind,src="+workspace+",dst="+Workspace,
		"--workdir", Workspace,
	)
	if cache != "" {
		args = append(args, "--mount", "type=bind,src="+cache+",dst="+CacheMount)
	}
	if secrets != "" {
		args = append(args, "--mount", "type=bind,src="+secrets+",dst="+SecretsMount+",readonly")
	}
	args = append(args,
		"--label", "cirrusux.build="+r.Job)
	env := map[string]string{
		"HOME": Home, "CI": "true",
		"CIRRUS_REPO": r.Repo, "CIRRUS_REF": r.Ref, "CIRRUS_COMMIT": r.Commit,
		"CIRRUS_STEP": s.Name, "CIRRUS_BUILD": r.Job,
	}
	if cache != "" {
		env["CIRRUS_CACHE"] = CacheMount
	}
	maps.Copy(env, s.Env) // Validate keeps the pipeline off CirrusUX's names
	for _, k := range slices.Sorted(maps.Keys(env)) {
		args = append(args, "--env", k+"="+env[k])
	}
	return append(args, "--entrypoint", "/bin/sh", s.Image, "-c", stepScript(s))
}

// rootCaps are what a step that runs as root (root: true) may do: own and
// change files, switch user, and chroot, which package managers need to
// install software. Nothing that reaches the network stack, devices, the
// kernel or other processes outside the container.
var rootCaps = []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "FSETID", "SETGID", "SETUID", "SETFCAP", "SYS_CHROOT", "KILL"}

// userArgs is who a step runs as and what it may do. Most run as UID
// with the image's files read-only and no capabilities. A root step is
// root inside its container only, with rootCaps and files it can change.
// A privileged step is root with the machine's devices and kernel: it can
// load modules, run containers of its own and use user namespaces, and
// nothing here holds it. The helper runs one only for a repository the
// server's owner has named.
func userArgs(s Step, lim Limits) []string {
	confined := []string{"--cap-drop", "ALL", "--security-opt", "no-new-privileges"}
	if lim.AppArmor != "" {
		confined = append(confined, "--security-opt", "apparmor="+lim.AppArmor)
	}
	switch {
	case s.Privileged:
		// A container runtime inside needs storage that isn't the image's
		// own layered files; modprobe needs the host's modules, and the
		// host's /dev shows the devices a module makes once it is loaded.
		args := []string{"--privileged", "--cgroupns", "private", "--user", "0:0", "--volume", "/dev:/dev",
			"--volume", "/var/lib/docker", "--volume", "/var/lib/containers"}
		if lim.Modules != "" {
			args = append(args, "--mount", "type=bind,src="+lim.Modules+",dst=/lib/modules,readonly")
		}
		return args
	case s.Root:
		args := append(confined, "--user", "0:0")
		for _, c := range rootCaps {
			args = append(args, "--cap-add", c)
		}
		return args
	}
	return append(confined, "--user", fmt.Sprintf("%d:%d", UID, UID), "--read-only")
}

// memoryNote says when a step that failed had a program killed for memory:
// the program that started it often says only "Killed".
const memoryNote = `trap 'cirrus_code=$?; if [ "$cirrus_code" != 0 ] && [ -r /sys/fs/cgroup/memory.events ]; then while read -r k n; do if [ "$k" = oom_kill ] && [ "$n" != 0 ]; then echo "A program in this step was stopped because the step used all its memory (BUILD_MEMORY_MB)."; fi; done < /sys/fs/cgroup/memory.events; fi' EXIT
`

// ownCgroup moves a privileged step's shell out of the top of its cgroups
// (v2), which must hold no process before a container inside, such as one
// with systemd, can have groups of its own. Docker's own image does the same.
const ownCgroup = `if [ -f /sys/fs/cgroup/cgroup.controllers ] && mkdir -p /sys/fs/cgroup/cirrus-step 2>/dev/null; then
{ echo $$ > /sys/fs/cgroup/cirrus-step/cgroup.procs; } 2>/dev/null || :
for c in $(cat /sys/fs/cgroup/cgroup.controllers); do { echo "+$c" > /sys/fs/cgroup/cgroup.subtree_control; } 2>/dev/null || :; done
fi
`

func stepScript(s Step) string {
	pre := memoryNote
	if s.Privileged {
		pre += ownCgroup
	}
	return pre + Script(s.Commands, s.Secrets...)
}

// Script runs commands in order and stops at the first that fails, showing
// each before it runs. The step's secrets are read from their files into
// its environment first; their values appear nowhere in the script.
func Script(cmds []string, secrets ...string) string {
	var b strings.Builder
	b.WriteString("set -e\n")
	b.WriteString(secretLines(SecretsMount, secrets))
	for _, c := range cmds {
		b.WriteString("printf '%s\\n' " + shellQuote("$ "+firstLine(c)) + "\n")
		b.WriteString(c + "\n")
	}
	return b.String()
}

func firstLine(s string) string {
	if l, _, more := strings.Cut(strings.TrimSpace(s), "\n"); more {
		return l + " …"
	}
	return strings.TrimSpace(s)
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// NetworkArgs creates the build network for the runtime.
func NetworkArgs(runtime, subnet string) []string {
	if runtime == "podman" {
		return []string{"network", "create", "--subnet", subnet, "--interface-name", Bridge, Network}
	}
	return []string{"network", "create", "--driver", "bridge", "--subnet", subnet,
		"--opt", "com.docker.network.bridge.name=" + Bridge,
		"--opt", "com.docker.network.bridge.enable_icc=false", Network}
}

// localNets are the addresses a build may not reach: this machine, the
// local network, Tailscale and link-local (cloud metadata) addresses.
var localNets = []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
	"172.16.0.0/12", "192.168.0.0/16", "224.0.0.0/4", "240.0.0.0/4"}

// Firewall is the nftables ruleset that keeps build containers off this
// machine and the local network; the internet stays open. It replaces
// itself whole each time (nft -f), so it can be loaded before every build.
// DNS is let through, since containers ask the runtime's resolver or the
// one the host uses, which is often on the local network. A drop in any
// chain is final in nftables, so the runtime's own rules can't undo it.
func Firewall() string {
	nets := strings.Join(localNets, ", ")
	return `table inet cirrusux_build {}
delete table inet cirrusux_build
table inet cirrusux_build {
	chain input {
		type filter hook input priority filter - 5; policy accept;
		iifname "` + Bridge + `" meta l4proto { tcp, udp } th dport 53 accept
		iifname "` + Bridge + `" drop
	}
	chain forward {
		type filter hook forward priority filter - 5; policy accept;
		iifname "` + Bridge + `" meta nfproto ipv6 drop
		iifname "` + Bridge + `" meta l4proto { tcp, udp } th dport 53 accept
		iifname "` + Bridge + `" ip daddr { ` + nets + ` } drop
	}
}
`
}

// secretLines is the shell that exports each named secret from its file
// in dir. Names are checked (SecretNameRe) before they get here, so they
// are safe as file and variable names.
func secretLines(dir string, names []string) string {
	var b strings.Builder
	for _, n := range slices.Sorted(slices.Values(names)) {
		b.WriteString(n + `="$(cat ` + shellQuote(dir+"/"+n) + `)"; export ` + n + "\n")
	}
	return b.String()
}

// CacheDir is a cache folder under root.
func CacheDir(root, repo, key string) string { return root + "/" + repo + "/" + key }
