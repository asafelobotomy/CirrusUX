package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/build"
	"cirrusux/internal/fsutil"
)

// rootRequest is a build whose first step runs as root and which keeps
// the files in dist.
func rootRequest(t *testing.T, dir string) {
	t.Helper()
	p, err := build.Parse([]byte("artifacts:\n  - main.go\n  - dist\nsteps:\n  - name: deps\n    image: archlinux:latest\n    root: true\n    commands:\n      - pacman -Syu\n  - name: test\n    image: archlinux:latest\n    commands:\n      - make\n"))
	if err != nil {
		t.Fatal(err)
	}
	req := build.Request{Job: testJob, Repo: "notes", Ref: "main", Commit: strings.Repeat("a", 40), Pipeline: p}
	if err := fsutil.WriteJSON(filepath.Join(dir, "request.json"), req, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBuildRootStepNeedsTheServersYes(t *testing.T) {
	dir, calls := fakeBuild(t, func([]string) int { return 0 })
	rootRequest(t, dir)
	buildRun(testConf, testJob)
	st := readStatus(t, dir)
	if st.State != build.Failed || !strings.Contains(st.Error, "BUILD_ROOT=yes") {
		t.Fatalf("%+v", st)
	}
	if len(*calls) != 0 {
		t.Errorf("something ran: %v", *calls)
	}
}

func TestBuildRootStepAndKeptFiles(t *testing.T) {
	dir, calls := fakeBuild(t, func(a []string) int {
		// The second step fails: its files are kept all the same.
		if a[1] == "run" && strings.Contains(strings.Join(a, " "), "-2 ") {
			return 1
		}
		return 0
	})
	rootRequest(t, dir)
	var chowned []string
	chownTree = func(p string, uid, _ int) error {
		if uid != build.UID {
			t.Errorf("chown to %d", uid)
		}
		chowned = append(chowned, filepath.Base(p))
		return nil
	}
	old := agentOwner
	agentOwner = func() (int, int, bool) { return os.Getuid(), os.Getgid(), true }
	t.Cleanup(func() { agentOwner = old })
	c := testConf
	c.Build.Root = true
	buildRun(c, testJob)
	st := readStatus(t, dir)
	if st.State != build.Failed || st.Steps[0].State != build.Passed {
		t.Fatalf("%+v", st)
	}
	all := strings.Join(*calls, "\n")
	if !strings.Contains(all, "-1 --network cirrusux-build --cap-drop ALL --security-opt no-new-privileges --user 0:0 --cap-add CHOWN") {
		t.Errorf("the root step didn't run as root:\n%s", all)
	}
	if !strings.Contains(all, "-2 --network cirrusux-build --cap-drop ALL --security-opt no-new-privileges --user 65532:65532 --read-only") {
		t.Errorf("the step after it isn't a plain one:\n%s", all)
	}
	// Once when the source is unpacked, once after the root step.
	if len(chowned) != 2 {
		t.Errorf("workspace given back %d times, want 2", len(chowned))
	}
	if st.Artifacts == nil || st.Artifacts.Files != 1 {
		t.Fatalf("kept files: %+v", st.Artifacts)
	}
	fi, err := os.Stat(filepath.Join(dir, build.ArtifactsFile))
	if err != nil || fi.Mode().Perm() != 0o600 || fi.Size() != st.Artifacts.Bytes {
		t.Errorf("the pack: %v %v", fi, err)
	}
	if log, _ := os.ReadFile(filepath.Join(dir, "log")); !strings.Contains(string(log), "Kept 1 file ") {
		t.Errorf("log: %s", log)
	}
}

// The real command runner, which every other test replaces: a command
// that works is exit code 0, one that fails is its own code, and one that
// can't start is an error.
func TestBuildCmdExitCodes(t *testing.T) {
	var out bytes.Buffer
	if code, err := buildCmd(t.Context(), &out, nil, "sh", "-c", "echo hello"); code != 0 || err != nil || out.String() != "hello\n" {
		t.Errorf("a command that works: %d %v %q", code, err, out.String())
	}
	if code, err := buildCmd(t.Context(), &out, []string{"CODE=3"}, "sh", "-c", "exit $CODE"); code != 3 || err != nil {
		t.Errorf("a command that fails: %d %v", code, err)
	}
	if code, err := buildCmd(t.Context(), &out, nil, "/nonexistent/cirrusux-test"); code != -1 || err == nil {
		t.Errorf("a command that can't start: %d %v", code, err)
	}
}
