package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/build"
	"cirrusux/internal/fsutil"
)

// stepsBuild runs a pipeline whose steps named in fail exit with 1, and
// returns each step's end state by name.
func stepsBuild(t *testing.T, pipeline string, fail ...string) (build.Status, map[string]string, string) {
	t.Helper()
	p, err := build.Parse([]byte(pipeline))
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := fakeBuild(t, func(a []string) int {
		line := strings.Join(a, " ")
		for i, s := range p.Steps {
			for _, f := range fail {
				if s.Name == f && a[1] == "run" && strings.Contains(line, build.ContainerName(testJob, i)+" ") {
					return 1
				}
			}
		}
		return 0
	})
	req := build.Request{Job: testJob, Repo: "notes", Ref: "main", Commit: strings.Repeat("a", 40), Pipeline: p}
	if err := fsutil.WriteJSON(filepath.Join(dir, "request.json"), req, 0o600); err != nil {
		t.Fatal(err)
	}
	buildRun(testConf, testJob)
	st := readStatus(t, dir)
	states := map[string]string{}
	for _, s := range st.Steps {
		states[s.Name] = s.State
	}
	log, _ := os.ReadFile(filepath.Join(dir, "log"))
	return st, states, string(log)
}

const stepsPipeline = `steps:
  - name: lint
    image: alpine:3
    allow_failure: true
    commands:
      - lint
  - name: test
    image: alpine:3
    commands:
      - test
  - name: pack
    image: alpine:3
    commands:
      - pack
  - name: report
    image: alpine:3
    always: true
    commands:
      - report
`

func TestBuildStepAllowedToFail(t *testing.T) {
	st, states, log := stepsBuild(t, stepsPipeline, "lint")
	if st.State != build.Passed || st.Error != "" {
		t.Fatalf("%+v", st)
	}
	if states["lint"] != build.Failed || states["test"] != build.Passed || states["report"] != build.Passed {
		t.Errorf("steps: %v", states)
	}
	if !strings.Contains(log, "lets this step fail") {
		t.Errorf("log: %s", log)
	}
}

func TestBuildStepThatAlwaysRuns(t *testing.T) {
	st, states, _ := stepsBuild(t, stepsPipeline, "test")
	if st.State != build.Failed || !strings.Contains(st.Error, "Step test failed") {
		t.Fatalf("%+v", st)
	}
	if states["pack"] != build.Skipped || states["report"] != build.Passed {
		t.Errorf("steps: %v", states)
	}
	// The first failure is the build's, whatever the later steps do.
	st, states, _ = stepsBuild(t, stepsPipeline, "test", "report")
	if st.State != build.Failed || !strings.Contains(st.Error, "Step test failed") || states["report"] != build.Failed {
		t.Fatalf("%+v %v", st, states)
	}
}

func TestPrivilegedStepNeedsTheRepositoryNamed(t *testing.T) {
	p, err := build.Parse([]byte("steps:\n  - name: gui\n    image: archlinux:latest\n    privileged: true\n    commands:\n      - modprobe vkms\n"))
	if err != nil {
		t.Fatal(err)
	}
	req := build.Request{Job: testJob, Repo: "notes", Ref: "main", Commit: strings.Repeat("a", 40), Pipeline: p}
	c := testConf
	c.Build.Root = true // root steps being allowed doesn't allow this
	if err := rootAllowed(c, req); err == nil || !strings.Contains(err.Error(), "BUILD_PRIVILEGED") {
		t.Fatal(err)
	}
	c.Build.Privileged = []string{"other"}
	if rootAllowed(c, req) == nil {
		t.Fatal("another repository's permission was used")
	}
	c.Build.Privileged = []string{"other", "notes"}
	if err := rootAllowed(c, req); err != nil {
		t.Fatal(err)
	}
	var got conf
	if err := keys["BUILD_PRIVILEGED"](&got, "uq, kyko"); err != nil || len(got.Build.Privileged) != 2 || got.Build.Privileged[1] != "kyko" {
		t.Fatal(got.Build.Privileged, err)
	}
	if keys["BUILD_PRIVILEGED"](&got, "yes please") == nil {
		t.Fatal("took a name with a space")
	}
}
