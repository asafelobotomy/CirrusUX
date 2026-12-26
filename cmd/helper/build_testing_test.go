package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/fsutil"
)

// testingBuild runs a pipeline with fake containers. run gets each
// command and the workspace, and returns its exit code.
func testingBuild(t *testing.T, pipeline string, run func(line, workspace string) int) (build.Status, string, []string) {
	t.Helper()
	servicePoll = time.Millisecond
	t.Cleanup(func() { servicePoll = time.Second })
	p, err := build.Parse([]byte(pipeline))
	if err != nil {
		t.Fatal(err)
	}
	var dir string
	dir, calls := fakeBuild(t, func(a []string) int { return run(strings.Join(a, " "), filepath.Join(dir, "closed", "workspace")) })
	req := build.Request{Job: testJob, Repo: "notes", Ref: "main", Commit: strings.Repeat("a", 40), Pipeline: p}
	if err := fsutil.WriteJSON(filepath.Join(dir, "request.json"), req, 0o600); err != nil {
		t.Fatal(err)
	}
	buildRun(testConf, testJob)
	log, _ := os.ReadFile(filepath.Join(dir, "log"))
	return readStatus(t, dir), string(log), *calls
}

func isStep(line string) bool { return strings.Contains(line, " run --rm ") }

func TestBuildStepRetries(t *testing.T) {
	const p = "steps:\n  - name: test\n    image: a\n    retries: 2\n    commands:\n      - id\n"
	tries := 0
	st, log, _ := testingBuild(t, p, func(line, _ string) int {
		if isStep(line) {
			if tries++; tries < 3 {
				return 1
			}
		}
		return 0
	})
	if st.State != build.Passed || st.Steps[0].Tries != 3 || *st.Steps[0].Exit != 0 || !strings.Contains(log, "Trying again (3 of 3)") {
		t.Fatalf("%+v %s", st, log)
	}
	tries = -10
	st, _, _ = testingBuild(t, p, func(line, _ string) int {
		if isStep(line) {
			tries++
			return 7
		}
		return 0
	})
	if st.State != build.Failed || tries != -7 || *st.Steps[0].Exit != 7 {
		t.Fatalf("%d tries: %+v", tries+10, st)
	}
}

func TestBuildMatrixRunsEveryVariant(t *testing.T) {
	st, _, _ := testingBuild(t, "steps:\n  - name: test\n    image: a:{V}\n    matrix:\n      V:\n        - one\n        - two\n    commands:\n      - id\n  - name: pack\n    image: a\n    commands:\n      - id\n", func(line, _ string) int {
		if isStep(line) && strings.Contains(line, "a:one") {
			return 1
		}
		return 0
	})
	if st.State != build.Failed || st.Steps[0].State != build.Failed || st.Steps[1].State != build.Passed || st.Steps[2].State != build.Skipped {
		t.Fatalf("%+v", st)
	}
	if !strings.Contains(st.Error, "test-one") {
		t.Errorf("error %q", st.Error)
	}
}

const servicesPipeline = "steps:\n  - name: test\n    image: a\n    services:\n      - name: db\n        image: pg\n        ready: up\n      - name: kv\n        image: kv\n    commands:\n      - id\n"

func TestBuildServices(t *testing.T) {
	asked := 0
	st, _, calls := testingBuild(t, servicesPipeline, func(line, _ string) int {
		if strings.Contains(line, " exec ") {
			if asked++; asked < 3 {
				return 1
			}
		}
		return 0
	})
	if st.State != build.Passed || asked != 3 {
		t.Fatalf("%d %+v", asked, st)
	}
	n := len(calls)
	if !strings.HasSuffix(calls[n-2], "rm -f -v cirrusux-build-"+testJob+"-1-s2") || !strings.HasSuffix(calls[n-1], "rm -f -v cirrusux-build-"+testJob+"-1-s1") {
		t.Errorf("services weren't removed: %v", calls[n-2:])
	}

	// One that dies says so, with what it printed, and the step never runs.
	st, log, calls := testingBuild(t, servicesPipeline, func(line, _ string) int {
		if strings.Contains(line, " top ") {
			return 1
		}
		return 0
	})
	if st.State != build.Failed || !strings.Contains(st.Error, "service db stopped by itself") || !strings.Contains(log, "last lines of service db") {
		t.Fatalf("%+v %s", st, log)
	}
	for _, c := range calls {
		if isStep(c) {
			t.Error("the step ran without its service")
		}
	}
}

func TestServiceAsRootNeedsTheServersLeave(t *testing.T) {
	st, _, _ := testingBuild(t, strings.Replace(servicesPipeline, "ready: up", "root: true", 1), func(string, string) int { return 0 })
	if st.State != build.Failed || !strings.Contains(st.Error, "BUILD_ROOT") {
		t.Fatalf("%+v", st)
	}
}

func TestBuildReportsAndMinimumCoverage(t *testing.T) {
	const p = "reports:\n  tests: r.json\n  coverage: c.out\n  min_coverage: 60\nsteps:\n  - name: test\n    image: a\n    commands:\n      - id\n"
	leave := func(covered string) func(string, string) int {
		return func(line, ws string) int {
			if isStep(line) {
				os.WriteFile(ws+"/r.json", []byte(`{"Action":"pass","Package":"m","Test":"TestA"}`), 0o644)
				os.WriteFile(ws+"/c.out", []byte("mode: set\na.go:1.1,2.2 1 "+covered+"\nb.go:1.1,2.2 1 1\n"), 0o644)
			}
			return 0
		}
	}
	st, log, _ := testingBuild(t, p, leave("1"))
	if st.State != build.Passed || st.Reports == nil || st.Reports.Tests.Total != 1 || st.Reports.Coverage.Percent() != 100 || !strings.Contains(log, "Tests: 1 ran") {
		t.Fatalf("%+v %s", st, log)
	}
	st, _, _ = testingBuild(t, p, leave("0"))
	if st.State != build.Failed || !strings.Contains(st.Error, "Coverage is 50.0%, under the 60%") || st.Steps[0].State != build.Passed {
		t.Fatalf("%+v", st)
	}
}

func TestStepTimeLimit(t *testing.T) {
	fakeBuild(t, func([]string) int { return 0 })
	b := &builder{c: testConf, req: build.Request{Job: testJob, Pipeline: build.Pipeline{Steps: []build.Step{{Name: "slow", Image: "a", Minutes: 1}}}}, dir: t.TempDir(), log: io.Discard}
	buildCmd = func(ctx context.Context, _ io.Writer, _ string, args ...string) (int, error) {
		if at, ok := ctx.Deadline(); args[0] == "run" && (!ok || time.Until(at) > time.Minute) {
			t.Error("the step has no time limit of its own")
		}
		return 0, nil
	}
	if err := b.tryStep(t.Context(), 0, b.req.Pipeline.Steps[0]); err != nil {
		t.Fatal(err)
	}
}
