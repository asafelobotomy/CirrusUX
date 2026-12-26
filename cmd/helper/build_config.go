package main

import (
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"

	"cirrusux/internal/build"
	"cirrusux/internal/helperapi"
)

// buildConf is the builds module's settings in helper.env. Builds use the
// app store's container runtime (CONTAINER_RUNTIME).
type buildConf struct {
	On         bool
	Subnet     string
	MemoryMB   int
	CPUs       int
	MaxMinutes int
	CacheMB    int
	Parallel   int
	// Root lets a pipeline's steps ask to run as root in their container.
	Root bool
	// Privileged names the repositories whose steps may ask for the whole
	// machine (privileged: true).
	Privileged []string
	// ArtifactsMB is the most a build's kept files may add up to.
	ArtifactsMB int
}

// hostModules is where the kernel's modules are, for privileged steps.
const hostModules = "/lib/modules"

// Defaults for a step's container and a build's length.
const (
	defaultBuildMemoryMB = 2048
	defaultBuildCPUs     = 2
	defaultBuildMinutes  = 60
	defaultBuildCacheMB  = 5120
	defaultBuildParallel = 2
	defaultArtifactsMB   = 256
	buildPids            = 1024
)

func (b buildConf) limits() build.Limits {
	l := build.Limits{MemoryMB: b.MemoryMB, CPUs: b.CPUs, Pids: buildPids}
	if l.MemoryMB == 0 {
		l.MemoryMB = defaultBuildMemoryMB
	}
	if l.CPUs == 0 {
		l.CPUs = defaultBuildCPUs
	}
	if fi, err := os.Stat(hostModules); err == nil && fi.IsDir() {
		l.Modules = hostModules
	}
	return l
}

func (b buildConf) subnet() string {
	if b.Subnet == "" {
		return build.DefaultSubnet
	}
	return b.Subnet
}

func (b buildConf) cacheMB() int {
	if b.CacheMB == 0 {
		return defaultBuildCacheMB
	}
	return b.CacheMB
}

func (b buildConf) artifactBytes() int64 {
	if b.ArtifactsMB == 0 {
		return defaultArtifactsMB << 20
	}
	return int64(b.ArtifactsMB) << 20
}

// maxParallel is how many builds run at once; the rest wait their turn.
func (b buildConf) maxParallel() int {
	if b.Parallel == 0 {
		return defaultBuildParallel
	}
	return b.Parallel
}

func (b buildConf) maxMinutes() int {
	if b.MaxMinutes == 0 {
		return defaultBuildMinutes
	}
	return b.MaxMinutes
}

// shown is the limits as the panel shows them.
func (b buildConf) shown() *helperapi.BuildLimits {
	l := b.limits()
	return &helperapi.BuildLimits{MemoryMB: l.MemoryMB, CPUs: l.CPUs, Minutes: b.maxMinutes(), Parallel: b.maxParallel(),
		CacheMB: b.cacheMB(), ArtifactsMB: int(b.artifactBytes() >> 20), Root: b.Root}
}

func init() {
	keys["BUILDS"] = func(c *conf, v string) error {
		if v != "yes" && v != "no" {
			return fmt.Errorf("yes or no")
		}
		c.Build.On = v == "yes"
		return nil
	}
	keys["BUILD_ROOT"] = func(c *conf, v string) error {
		if v != "yes" && v != "no" {
			return fmt.Errorf("yes or no")
		}
		c.Build.Root = v == "yes"
		return nil
	}
	keys["BUILD_PRIVILEGED"] = func(c *conf, v string) error {
		c.Build.Privileged = nil
		for _, name := range strings.Split(v, ",") {
			if name = strings.TrimSpace(name); name == "" {
				continue
			}
			if !build.RepoName(name) {
				return fmt.Errorf("repository names with commas between, such as uq,kyko")
			}
			c.Build.Privileged = append(c.Build.Privileged, name)
		}
		return nil
	}
	keys["BUILD_ARTIFACTS_MB"] = number(1, 1024, func(c *conf) *int { return &c.Build.ArtifactsMB })
	keys["BUILD_SUBNET"] = func(c *conf, v string) error {
		p, err := netip.ParsePrefix(v)
		if err != nil || !p.Addr().Is4() || p.Bits() < 16 || p.Bits() > 28 || p.Masked() != p {
			return fmt.Errorf("an IPv4 network such as %s", build.DefaultSubnet)
		}
		c.Build.Subnet = v
		return nil
	}
	keys["BUILD_MEMORY_MB"] = number(256, 1<<20, func(c *conf) *int { return &c.Build.MemoryMB })
	keys["BUILD_CPUS"] = number(1, 256, func(c *conf) *int { return &c.Build.CPUs })
	keys["BUILD_CACHE_MB"] = number(64, 1<<22, func(c *conf) *int { return &c.Build.CacheMB })
	keys["BUILD_MAX_PARALLEL"] = number(1, 16, func(c *conf) *int { return &c.Build.Parallel })
	keys["BUILD_MAX_MINUTES"] = number(1, build.MaxMinutes, func(c *conf) *int { return &c.Build.MaxMinutes })
}

func number(lo, hi int, field func(*conf) *int) func(*conf, string) error {
	return func(c *conf, v string) error {
		n, err := strconv.Atoi(v)
		if err != nil || n < lo || n > hi {
			return fmt.Errorf("a whole number from %d to %d", lo, hi)
		}
		*field(c) = n
		return nil
	}
}
