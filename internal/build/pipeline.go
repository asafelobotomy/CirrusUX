// Package build is CirrusUX's builds: the pipeline file a repository keeps
// in .cirrus/build.yml, the request the agent hands the root helper, the
// status the helper writes while it runs, and unpacking the source. The
// gateway, the agent and the helper each check a pipeline with the same
// code, so what one accepts the others do too (docs/BUILDS.md).
package build

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// File is where a repository keeps its pipeline.
const File = ".cirrus/build.yml"

// A repository can keep more pipelines beside File, each started by hand:
// .cirrus/<name>.yml, such as .cirrus/release.yml.
var pipelineNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

// FileFor is the pipeline file called name; "" and "build" are File.
func FileFor(name string) (string, error) {
	if name == "" {
		name = "build"
	}
	if !pipelineNameRe.MatchString(name) {
		return "", fmt.Errorf("a pipeline's name is lower-case letters, digits, _ and -, as in .cirrus/release.yml")
	}
	return ".cirrus/" + name + ".yml", nil
}

// Limits on a pipeline. The helper has its own, smaller, time limit.
const (
	MaxSteps       = 50
	MaxCommands    = 50
	MaxCommandLen  = 4096
	MaxEnv         = 30
	MaxEnvValueLen = 4096
	MaxBranches    = 20
	MaxSecrets     = 20
	MinSecretLen   = 8
	MaxSecretLen   = 8192
	MaxFileBytes   = 64 << 10
	DefaultMinutes = 30
	MaxMinutes     = 360
	MaxRetries     = 5
)

// Pipeline is a checked pipeline file. It is also what travels, as JSON,
// from the gateway to the helper.
type Pipeline struct {
	Minutes int    `json:"minutes"`
	Steps   []Step `json:"steps"`
	// Branches limits which branches a push starts a build for: a name, or
	// a name ending in * for a prefix. Empty means every branch. Pressing
	// Run build ignores it.
	Branches []string `json:"branches,omitempty"`
	// Cache names a per-repository folder that survives between builds,
	// at /cache in every step. "" is none.
	Cache string `json:"cache,omitempty"`
	// Artifacts are the files to keep when the build ends: paths in the
	// workspace, which may use * and ? (artifacts.go).
	Artifacts []string `json:"artifacts,omitempty"`
	// Release, if set, publishes a passed build of a tag (release.go).
	Release *Release `json:"release,omitempty"`
	// Aur are the kept folders that hold AUR packages (aur.go).
	Aur []string `json:"aur,omitempty"`
	// PullRequest, if set, proposes the kept files as a change (pull.go).
	PullRequest *PullRequest `json:"pullRequest,omitempty"`
	// Tags are the tags whose push starts a build, as Branches. Empty
	// means none: tags build only where a pipeline asks.
	Tags []string `json:"tags,omitempty"`
	// Git is how much history the workspace's .git folder holds: "",
	// GitShallow or GitFull. Sources are other repositories to put in the
	// workspace (sources.go).
	Git     string   `json:"git,omitempty"`
	Sources []Source `json:"sources,omitempty"`
	// Schedule is when the pipeline builds by itself (schedule.go).
	Schedule []string `json:"schedule,omitempty"`
	// Reports are the test results and coverage to read when the steps
	// are over (reports.go).
	Reports *Reports `json:"reports,omitempty"`
	// Images is "" or ImagesFresh: whether a step uses an image the
	// server already has (images.go).
	Images string `json:"images,omitempty"`
}

// Step runs its commands, in order, in a fresh container of Image, with
// the build's folder at /workspace. Every step sees what earlier steps
// left there.
type Step struct {
	Name     string            `json:"name"`
	Image    string            `json:"image"`
	Commands []string          `json:"commands"`
	Env      map[string]string `json:"env,omitempty"`
	// Secrets are the names of the repository's secrets this step gets, as
	// environment variables. Only a build started by hand has them.
	Secrets []string `json:"secrets,omitempty"`
	// Root runs the step as root inside its container, so it can install
	// packages. Only a server that allows it (BUILD_ROOT=yes) runs one.
	Root bool `json:"root,omitempty"`
	// Privileged gives the step the whole machine: every device and
	// kernel call, as root. Only for a repository the server names in
	// BUILD_PRIVILEGED (container.go).
	Privileged bool `json:"privileged,omitempty"`
	// Always runs the step even when an earlier one failed (not when the
	// build was cancelled or ran out of time). AllowFailure lets the build
	// carry on, and pass, when this step fails.
	Always       bool `json:"always,omitempty"`
	AllowFailure bool `json:"allowFailure,omitempty"`
	// Group is the name of the step a matrix made this one from. When one
	// of a group fails, the rest of it still runs (matrix.go).
	Group string `json:"group,omitempty"`
	// Services run beside the step (services.go).
	Services []Service `json:"services,omitempty"`
	// Minutes is the step's own time limit, 0 for the pipeline's alone.
	// Retries is how many more times a failing step is tried.
	Minutes int `json:"minutes,omitempty"`
	Retries int `json:"retries,omitempty"`
}

var (
	// A service's name is also a host name.
	serviceNameRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$`)
	stepNameRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,39}$`)
	// An image reference: optional registry host[:port]/, lower-case path,
	// optional :tag, optional @sha256:digest.
	imageRe         = regexp.MustCompile(`^(?:[a-zA-Z0-9][a-zA-Z0-9.-]*(?::[0-9]{1,5})?/)?[a-z0-9]+(?:[._-]+[a-z0-9]+)*(?:/[a-z0-9]+(?:[._-]+[a-z0-9]+)*)*(?::[A-Za-z0-9_][A-Za-z0-9_.-]{0,127})?(?:@sha256:[0-9a-f]{64})?$`)
	branchPatternRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}\*?$`)
	// Secrets are named like environment variables, in capitals.
	SecretNameRe = regexp.MustCompile(`^[A-Z_][A-Z0-9_]{0,63}$`)
	cacheNameRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)
	envKeyRe     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
)

// reservedEnv are set by CirrusUX for every step.
var reservedEnv = []string{"HOME", "CI", "PATH"}

// Parse reads and checks a pipeline file.
func Parse(src []byte) (Pipeline, error) {
	if len(src) > MaxFileBytes {
		return Pipeline{}, fmt.Errorf("the file is over %d KB", MaxFileBytes>>10)
	}
	doc, err := parseYAML(string(src))
	if err != nil {
		return Pipeline{}, err
	}
	top, ok := doc.(map[string]any)
	if !ok {
		return Pipeline{}, fmt.Errorf("the file should start with steps:")
	}
	if err := onlyKeys(top, "the file", "steps", "timeout", "branches", "tags", "cache", "artifacts", "git", "sources", "schedule", "release", "aur", "pull_request", "reports", "images"); err != nil {
		return Pipeline{}, err
	}
	p := Pipeline{Minutes: DefaultMinutes}
	if t, ok := top["timeout"]; ok {
		s, ok := t.(string)
		if !ok {
			return Pipeline{}, fmt.Errorf("timeout: write a length such as 30m or 1h")
		}
		if p.Minutes, err = parseMinutes(s); err != nil {
			return Pipeline{}, err
		}
	}
	if p.Branches, err = textList(top["branches"], "branches: write a list, one branch per line, such as main or release/*"); err != nil {
		return Pipeline{}, err
	}
	if c, ok := top["cache"]; ok && c != nil {
		name, ok := c.(string)
		if !ok {
			return Pipeline{}, fmt.Errorf("cache: write true, or a short name such as v2")
		}
		if name == "true" {
			name = "default"
		}
		p.Cache = name
	}
	if p.Tags, err = textList(top["tags"], "tags: write a list, one tag per line, such as v*"); err != nil {
		return Pipeline{}, err
	}
	if p.Git, err = readGit(top["git"]); err != nil {
		return Pipeline{}, err
	}
	if p.Images, err = readImages(top["images"]); err != nil {
		return Pipeline{}, err
	}
	if p.Sources, err = readSources(top["sources"]); err != nil {
		return Pipeline{}, err
	}
	if p.Schedule, err = textList(top["schedule"], "schedule: write a list of times, one per line; "+scheduleHelp); err != nil {
		return Pipeline{}, err
	}
	if p.Artifacts, err = textList(top["artifacts"], "artifacts: write a list of files or folders, one per line"); err != nil {
		return Pipeline{}, err
	}
	if p.Release, err = readRelease(top["release"]); err != nil {
		return Pipeline{}, err
	}
	if p.Aur, err = textList(top["aur"], aurHelp); err != nil {
		return Pipeline{}, err
	}
	if p.PullRequest, err = readPullRequest(top["pull_request"]); err != nil {
		return Pipeline{}, err
	}
	if p.Reports, err = readReports(top["reports"]); err != nil {
		return Pipeline{}, err
	}
	steps, ok := top["steps"].([]any)
	if !ok {
		return Pipeline{}, fmt.Errorf("steps: write a list of steps, each starting with - name:")
	}
	for i, raw := range steps {
		variants, group, err := expandMatrix(i, raw)
		if err != nil {
			return Pipeline{}, err
		}
		for _, v := range variants {
			st, err := readStep(i, v)
			if err != nil {
				return Pipeline{}, err
			}
			st.Group = group
			p.Steps = append(p.Steps, st)
		}
	}
	return p, p.Validate()
}

// Validate checks a pipeline however it arrived: from the file, or as
// JSON from the gateway.
func (p Pipeline) Validate() error {
	if p.Minutes < 1 || p.Minutes > MaxMinutes {
		return fmt.Errorf("timeout: between 1 minute and %d hours", MaxMinutes/60)
	}
	if len(p.Branches) > MaxBranches {
		return fmt.Errorf("branches: up to %d", MaxBranches)
	}
	for _, b := range p.Branches {
		if !branchPatternRe.MatchString(b) {
			return fmt.Errorf("branches: %q isn't a branch name, or a prefix ending in *", b)
		}
	}
	if len(p.Tags) > MaxBranches {
		return fmt.Errorf("tags: up to %d", MaxBranches)
	}
	for _, t := range p.Tags {
		if !branchPatternRe.MatchString(t) {
			return fmt.Errorf("tags: %q isn't a tag name, or a prefix ending in *", t)
		}
	}
	if err := checkSources(p.Git, p.Sources); err != nil {
		return err
	}
	if err := checkImages(p.Images); err != nil {
		return err
	}
	if err := checkSchedule(p.Schedule); err != nil {
		return err
	}
	if p.Cache != "" && !cacheNameRe.MatchString(p.Cache) {
		return fmt.Errorf("cache: write true, or a name of lower-case letters, digits, . _ and - (up to 32)")
	}
	if err := checkArtifacts(p.Artifacts); err != nil {
		return err
	}
	if err := checkRelease(p.Release, p.Artifacts); err != nil {
		return err
	}
	if err := checkAur(p.Aur, p.Release); err != nil {
		return err
	}
	if err := checkPullRequest(p.PullRequest, p.Artifacts); err != nil {
		return err
	}
	if err := checkReports(p.Reports); err != nil {
		return err
	}
	if len(p.Steps) == 0 {
		return fmt.Errorf("steps: there are none")
	}
	if len(p.Steps) > MaxSteps {
		return fmt.Errorf("steps: up to %d", MaxSteps)
	}
	seen := map[string]bool{}
	for i, s := range p.Steps {
		where := fmt.Sprintf("step %d", i+1)
		if !stepNameRe.MatchString(s.Name) {
			return fmt.Errorf("%s: name: lower-case letters, digits, . _ and -, up to 40", where)
		}
		where = "step " + s.Name
		if seen[s.Name] {
			return fmt.Errorf("%s: two steps have this name", where)
		}
		seen[s.Name] = true
		if err := checkImage(where, s.Image); err != nil {
			return err
		}
		if len(s.Commands) == 0 || len(s.Commands) > MaxCommands {
			return fmt.Errorf("%s: commands: 1 to %d", where, MaxCommands)
		}
		for j, c := range s.Commands {
			if strings.TrimSpace(c) == "" || len(c) > MaxCommandLen || strings.ContainsRune(c, 0) {
				return fmt.Errorf("%s: command %d is empty or too long", where, j+1)
			}
		}
		if err := checkSecretNames(where, s); err != nil {
			return err
		}
		if err := checkEnv(where, s.Env); err != nil {
			return err
		}
		if err := checkServices(where, s.Services); err != nil {
			return err
		}
		if s.Group != "" && !stepNameRe.MatchString(s.Group) {
			return fmt.Errorf("%s: bad matrix name", where)
		}
		if s.Minutes < 0 || s.Minutes > MaxMinutes || s.Retries < 0 || s.Retries > MaxRetries {
			return fmt.Errorf("%s: timeout: up to %d hours, and retries: up to %d", where, MaxMinutes/60, MaxRetries)
		}
	}
	return nil
}

func checkImage(where, image string) error {
	if len(image) > 255 || !imageRe.MatchString(image) {
		return fmt.Errorf("%s: image: %q isn't an image name such as golang:1.25 or docker.io/library/node:24", where, image)
	}
	return nil
}

func checkEnv(where string, env map[string]string) error {
	if len(env) > MaxEnv {
		return fmt.Errorf("%s: env: up to %d", where, MaxEnv)
	}
	for k, v := range env {
		if !envKeyRe.MatchString(k) || ReservedName(k) {
			return fmt.Errorf("%s: env %s: names are letters, digits and _, and HOME, CI, PATH and CIRRUS_… are CirrusUX's", where, k)
		}
		if len(v) > MaxEnvValueLen || strings.ContainsAny(v, "\x00\n\r") {
			return fmt.Errorf("%s: env %s: one line of text, up to %d characters", where, k, MaxEnvValueLen)
		}
	}
	return nil
}

// BuildsOnPush reports whether a push to branch starts a build under this
// pipeline.
func (p Pipeline) BuildsOnPush(branch string) bool {
	return len(p.Branches) == 0 || matchAny(p.Branches, branch)
}

// ReservedName reports whether CirrusUX sets an environment variable
// itself, so neither env: nor secrets: may use it.
func ReservedName(k string) bool {
	return slices.Contains(reservedEnv, k) || strings.HasPrefix(k, "CIRRUS_")
}

func checkSecretNames(where string, s Step) error {
	if len(s.Secrets) > MaxSecrets {
		return fmt.Errorf("%s: secrets: up to %d", where, MaxSecrets)
	}
	for i, n := range s.Secrets {
		switch {
		case !SecretNameRe.MatchString(n) || ReservedName(n):
			return fmt.Errorf("%s: secrets: %q isn't a secret name (capitals, digits and _; not HOME, CI, PATH or CIRRUS_…)", where, n)
		case slices.Contains(s.Secrets[:i], n):
			return fmt.Errorf("%s: secrets: %s is listed twice", where, n)
		}
		if _, clash := s.Env[n]; clash {
			return fmt.Errorf("%s: %s is both an env: value and a secret", where, n)
		}
	}
	return nil
}

// SecretNames is every secret the pipeline's steps ask for, sorted.
func (p Pipeline) SecretNames() []string {
	var all []string
	for _, s := range p.Steps {
		for _, n := range s.Secrets {
			if !slices.Contains(all, n) {
				all = append(all, n)
			}
		}
	}
	slices.Sort(all)
	return all
}
