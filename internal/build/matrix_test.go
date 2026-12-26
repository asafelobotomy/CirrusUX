package build

import (
	"slices"
	"strings"
	"testing"
)

const matrixPipeline = `reports:
  tests: junit.xml
  coverage:
    - c.xml
  min_coverage: 72.5
steps:
  - name: test
    image: golang:{GO}
    timeout: 10m
    retries: 2
    matrix:
      GO:
        - 1.26
        - 1.27
      DB:
        - "16"
        - "17"
    env:
      CGO_ENABLED: "0"
    services:
      - name: db
        image: postgres:{DB}
        env:
          POSTGRES_PASSWORD: test
        ready: pg_isready -h localhost -U postgres
      - name: cache
        image: redis:8
        args:
          - --save
          - ""
    commands:
      - go test ./...
  - name: after
    image: alpine:3
    commands:
      - "true"
`

func TestMatrixAndServices(t *testing.T) {
	p, err := Parse([]byte(matrixPipeline))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range p.Steps {
		names = append(names, s.Name)
	}
	if want := []string{"test-16-1.26", "test-16-1.27", "test-17-1.26", "test-17-1.27", "after"}; !slices.Equal(names, want) {
		t.Fatalf("steps %v", names)
	}
	s := p.Steps[2]
	if s.Image != "golang:1.26" || s.Env["GO"] != "1.26" || s.Env["DB"] != "17" || s.Env["CGO_ENABLED"] != "0" || s.Services[0].Image != "postgres:17" || s.Group != "test" || s.Minutes != 10 || s.Retries != 2 {
		t.Errorf("%+v", s)
	}
	if p.Steps[4].Group != "" || p.Reports.MinCoverage != 72.5 || p.Reports.Tests[0] != "junit.xml" {
		t.Errorf("%+v %+v", p.Steps[4], p.Reports)
	}

	r := Request{Job: "0123456789abcdef", Repo: "notes", Ref: "main", Commit: strings.Repeat("a", 40), Pipeline: p}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	lim := Limits{MemoryMB: 512, CPUs: 1, Pids: 100}
	first, second := strings.Join(ServiceArgs("docker", r, 2, 0, lim), " "), strings.Join(ServiceArgs("docker", r, 2, 1, lim), " ")
	for _, want := range []string{"--name cirrusux-build-0123456789abcdef-3-s1 ", "--network cirrusux-build ", "--add-host db:127.0.0.1", "--add-host cache:127.0.0.1", "--cap-drop ALL", "--user 65532:65532", "--security-opt no-new-privileges", "--env POSTGRES_PASSWORD=test docker.io/library/postgres:17"} {
		if !strings.Contains(first, want) {
			t.Errorf("missing %q in %s", want, first)
		}
	}
	if !strings.Contains(second, "--network container:cirrusux-build-0123456789abcdef-3-s1 ") || strings.Contains(second, "--add-host") || !strings.HasSuffix(second, "docker.io/library/redis:8 --save ") {
		t.Errorf("second service: %s", second)
	}
	if p := strings.Join(ServiceArgs("podman", r, 2, 0, lim), " "); strings.Contains(p, "no-new-privileges") || !strings.Contains(p, "--cap-drop ALL --user 65532:65532") {
		t.Errorf("under podman: %s", p)
	}
	if step := strings.Join(RunArgs(r, 2, "/w", "", "", lim), " "); !strings.Contains(step, "--network container:cirrusux-build-0123456789abcdef-3-s1 ") {
		t.Errorf("step: %s", step)
	}
}

func TestServiceImage(t *testing.T) {
	for in, want := range map[string]string{
		"redis:8-alpine":            "docker.io/library/redis:8-alpine",
		"bitnami/kafka:4":           "docker.io/bitnami/kafka:4",
		"ghcr.io/me/db:1":           "ghcr.io/me/db:1",
		"registry:5000/db":          "registry:5000/db",
		"localhost/db":              "localhost/db",
		"docker.io/library/redis:8": "docker.io/library/redis:8",
	} {
		if got := ServiceImage(in); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

func TestMatrixNames(t *testing.T) {
	p, err := Parse([]byte("steps:\n  - name: t\n    image: a\n    matrix:\n      V:\n        - x/y\n        - x y\n        - " + strings.Repeat("z", 60) + "\n    commands:\n      - id\n"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Steps[0].Name != "t-x-y" || p.Steps[1].Name != "t-2" || p.Steps[2].Name != "t-3" {
		t.Errorf("%s %s %s", p.Steps[0].Name, p.Steps[1].Name, p.Steps[2].Name)
	}
}

func TestTestingSettingsRefused(t *testing.T) {
	step := "steps:\n  - name: t\n    image: a\n    commands:\n      - id\n"
	many := "    matrix:\n      A:\n" + strings.Repeat("        - x\n", 6) + "      B:\n" + strings.Repeat("        - x\n", 6)
	for in, want := range map[string]string{
		step + "    retries: 9\n":                        "retries",
		step + "    retries: some\n":                     "retries",
		step + "    timeout: soon\n":                     "timeout",
		step + many:                                      "more than 25",
		step + "    matrix:\n      PATH:\n        - x\n": "can't be a variable",
		step + "    env:\n      A: b\n    matrix:\n      A:\n        - x\n": "both",
		step + "    matrix: x\n":                                                                         "matrix",
		step + "    services:\n      - name: db\n":                                                       "image",
		step + "    services:\n      - name: localhost\n        image: a\n":                              "taken",
		step + "    services:\n      - name: a\n        image: a\n        privileged: true\n":            "unknown setting",
		step + "    services:\n      - name: a\n        image: a\n        env:\n          CIRRUS_X: y\n": "CirrusUX's",
		step + "    services:\n      - name: a:1.2.3.4\n        image: a\n":                              "name",
		"reports:\n  min_coverage: 50\n  tests: a\n" + step:                                              "min_coverage",
		"reports:\n  coverage: a\n  min_coverage: 101\n" + step:                                          "min_coverage",
		"reports:\n  coverage: a\n  min_coverage: NaN\n" + step:                                          "min_coverage",
		"reports:\n  tests: ../a\n" + step:                                                               "isn't a file",
		"reports:\n  junk: a\n" + step:                                                                   "unknown setting",
	} {
		if _, err := Parse([]byte(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", in[max(0, len(in)-60):], err, want)
		}
	}
}

func TestStartersParse(t *testing.T) {
	for kind, files := range map[string][]string{
		"go": {"go.mod", "package.json"}, "rust": {"Cargo.toml"}, "node": {"package.json"}, "python": {"requirements.txt"}, "other": {"README.md"},
	} {
		s := StarterFor(files)
		if s.Kind != kind {
			t.Errorf("%v: %s", files, s.Kind)
		}
		if _, err := Parse([]byte(s.Text)); err != nil {
			t.Errorf("%s: %v", kind, err)
		}
	}
	if s := StarterFor([]string{"requirements.txt"}); !strings.Contains(s.Text, "-r requirements.txt") {
		t.Error("requirements.txt isn't installed")
	}
	if s := StarterFor([]string{"package.json", "package-lock.json"}); !strings.Contains(s.Text, "npm ci") {
		t.Error("the lock file isn't used")
	}
}
