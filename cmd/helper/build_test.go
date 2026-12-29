package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/fsutil"
)

const testJob = "0123456789abcdef"

func testRequest(t *testing.T) build.Request {
	t.Helper()
	p, err := build.Parse([]byte("steps:\n  - name: test\n    image: golang:1.25\n    commands:\n      - go test ./...\n  - name: lint\n    image: alpine:3\n    commands:\n      - echo ok\n"))
	if err != nil {
		t.Fatal(err)
	}
	return build.Request{Job: testJob, Repo: "notes", Ref: "main", Commit: strings.Repeat("a", 40), Pipeline: p}
}

func sourceGz(t *testing.T) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	tw.WriteHeader(&tar.Header{Name: "main.go", Typeflag: tar.TypeReg, Mode: 0o644, Size: 12})
	tw.Write([]byte("package main"))
	tw.Close()
	zw.Close()
	return buf.Bytes()
}

// imagesHere: the fake runtime already has every image a step asks for.
var imagesHere bool

// fakeBuild sets up a build folder as build-job leaves it, and records the
// commands the build runs. exit says what each command returns.
func fakeBuild(t *testing.T, exit func(args []string) int) (dir string, calls *[]string) {
	t.Helper()
	buildsDir = t.TempDir()
	t.Cleanup(func() { buildsDir = "/var/lib/cirrusux/builds" })
	buildSecretsDir = t.TempDir()
	t.Cleanup(func() { buildSecretsDir = "/run/cirrusux-builds" })
	oldLocks := buildLocksDir
	buildLocksDir = t.TempDir()
	t.Cleanup(func() { buildLocksDir = oldLocks })
	dir = filepath.Join(buildsDir, testJob)
	os.Mkdir(dir, 0o755)
	if err := fsutil.WriteJSON(filepath.Join(dir, "request.json"), testRequest(t), 0o600); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "source.tar.gz"), sourceGz(t), 0o600)
	var list []string
	old, oldChown := buildCmd, chownTree
	t.Cleanup(func() { buildCmd, chownTree = old, oldChown })
	chownTree = func(string, int, int) error { return nil }
	buildCmd = func(ctx context.Context, out io.Writer, name string, args ...string) (int, error) {
		if args[0] == "ps" {
			return 0, nil // the look for containers left behind: none
		}
		if args[0] == "image" && !imagesHere {
			return 1, nil // the look for the step's image: not here, so it is pulled
		}
		line := append([]string{name}, args...)
		list = append(list, strings.Join(line, " "))
		fmt.Fprintf(out, "ran %s\n", name)
		return exit(line), nil
	}
	appArmorOn = func() bool { return false }
	return dir, &list
}

func readStatus(t *testing.T, dir string) build.Status {
	t.Helper()
	var st build.Status
	b, err := os.ReadFile(filepath.Join(dir, "status.json"))
	if err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(b, &st)
	return st
}

var testConf = conf{ContainerRuntime: "podman", Build: buildConf{On: true}}

func TestBuildRunPasses(t *testing.T) {
	dir, calls := fakeBuild(t, func(a []string) int {
		if a[1] == "network" && a[2] == "inspect" {
			return 1 // not there yet: created
		}
		return 0
	})
	if _, err := buildRun(testConf, testJob); err != nil {
		t.Fatal(err)
	}
	st := readStatus(t, dir)
	if st.State != build.Passed || st.Steps[0].State != build.Passed || st.Steps[1].State != build.Passed || st.Finished == nil {
		t.Fatalf("%+v", st)
	}
	all := strings.Join(*calls, "\n")
	for _, want := range []string{"nft -f " + filepath.Join(dir, "firewall.nft"), "podman network create", "podman pull golang:1.25",
		"podman run --rm --name cirrusux-build-" + testJob + "-1 --network cirrusux-build --cap-drop ALL"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in\n%s", want, all)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "closed")); !os.IsNotExist(err) {
		t.Error("workspace left behind")
	}
	if log, _ := os.ReadFile(filepath.Join(dir, "log")); !strings.Contains(string(log), "Step 2 of 2: lint") {
		t.Errorf("log: %s", log)
	}
}

func TestBuildRunStopsAtFailedStep(t *testing.T) {
	dir, calls := fakeBuild(t, func(a []string) int {
		if a[1] == "run" && strings.Contains(strings.Join(a, " "), "-1 ") {
			return 2
		}
		return 0
	})
	buildRun(testConf, testJob)
	st := readStatus(t, dir)
	if st.State != build.Failed || st.Steps[0].State != build.Failed || *st.Steps[0].Exit != 2 || st.Steps[1].State != build.Skipped {
		t.Fatalf("%+v", st)
	}
	if strings.Contains(strings.Join(*calls, "\n"), "alpine") {
		t.Error("ran the step after the one that failed")
	}
}

func TestBuildRunNeedsFirewall(t *testing.T) {
	dir, calls := fakeBuild(t, func(a []string) int {
		if a[0] == "nft" {
			return 1
		}
		return 0
	})
	buildRun(testConf, testJob)
	st := readStatus(t, dir)
	if st.State != build.Failed || !strings.Contains(st.Error, "firewall") {
		t.Fatalf("%+v", st)
	}
	for _, c := range *calls {
		if strings.Contains(c, " run ") || strings.Contains(c, " pull ") {
			t.Fatalf("ran %q without the firewall", c)
		}
	}
}

func TestCappedLog(t *testing.T) {
	var buf bytes.Buffer
	l := &cappedLog{w: &buf, left: 10}
	l.Write([]byte("12345678"))
	l.Write([]byte("abcdef"))
	l.Write([]byte("more"))
	if !strings.HasPrefix(buf.String(), "12345678ab\n[The log is cut") || strings.Contains(buf.String(), "more") {
		t.Fatalf("%q", buf.String())
	}
}

func TestBuildSettings(t *testing.T) {
	var c conf
	for k, v := range map[string]string{"BUILDS": "yes", "BUILD_SUBNET": "10.99.0.0/24", "BUILD_MEMORY_MB": "4096", "BUILD_CPUS": "4", "BUILD_MAX_MINUTES": "90"} {
		if err := keys[k](&c, v); err != nil {
			t.Fatalf("%s=%s: %v", k, v, err)
		}
	}
	if !c.Build.On || c.Build.subnet() != "10.99.0.0/24" || c.Build.limits().MemoryMB != 4096 || c.Build.maxMinutes() != 90 {
		t.Fatalf("%+v", c.Build)
	}
	for k, v := range map[string]string{"BUILDS": "1", "BUILD_SUBNET": "10.99.0.1/24", "BUILD_MEMORY_MB": "12", "BUILD_CPUS": "x"} {
		if keys[k](&c, v) == nil {
			t.Errorf("%s=%s accepted", k, v)
		}
	}
	c = conf{Build: buildConf{On: true}}
	if c.features().Modules != nil && containsStr(c.features().Modules, "builds") {
		t.Error("builds without a container runtime")
	}
	c.ContainerRuntime = "docker"
	if !containsStr(c.features().Modules, "builds") {
		t.Error("builds module missing")
	}
}

func containsStr(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func TestPruneBuilds(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "00000000aaaaaaaa")
	fresh := filepath.Join(dir, "00000000bbbbbbbb")
	os.Mkdir(old, 0o755)
	os.Mkdir(fresh, 0o755)
	past := time.Now().Add(-8 * 24 * time.Hour)
	os.Chtimes(old, past, past)
	pruneBuilds(dir, 7*24*time.Hour, time.Now())
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("old build kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Error("fresh build removed")
	}
}

const secretPipeline = "cache: v1\nsteps:\n  - name: test\n    image: golang:1.25\n    commands:\n      - go test ./...\n  - name: deploy\n    image: alpine:3\n    secrets:\n      - DEPLOY_TOKEN\n    commands:\n      - ./deploy.sh\n"

// secretBuild is a build with a secret for its second step and a cache, set
// up as build-job leaves it.
func secretBuild(t *testing.T, exit func([]string) int) (dir string, calls *[]string) {
	t.Helper()
	dir, calls = fakeBuild(t, exit)
	buildCacheDir = t.TempDir()
	t.Cleanup(func() { buildCacheDir = "/var/lib/cirrusux/build-cache" })
	p, err := build.Parse([]byte(secretPipeline))
	if err != nil {
		t.Fatal(err)
	}
	req := testRequest(t)
	req.Pipeline, req.CacheKey = p, "manual-v1"
	if err := fsutil.WriteJSON(filepath.Join(dir, "request.json"), req, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := fsutil.WriteJSON(secretsFile(testJob), map[string]string{"DEPLOY_TOKEN": "tok-abcdef123456"}, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, calls
}

func TestBuildSecretsAreForTheirStepOnly(t *testing.T) {
	dir, calls := secretBuild(t, func(a []string) int {
		if a[1] == "run" && strings.Contains(strings.Join(a, " "), "tok-abcdef123456") {
			t.Errorf("the secret is on a command line: %v", a)
		}
		return 0
	})
	// What the step prints is hidden in the log; the fake step reads its
	// secret as a real one would, from the folder mounted for it, and
	// echoes it.
	old := buildCmd
	secrets := filepath.Join(buildSecretsDir, testJob+"-2")
	var modes []string
	buildCmd = func(ctx context.Context, out io.Writer, name string, args ...string) (int, error) {
		if slices.Contains(args, "type=bind,src="+secrets+",dst=/run/cirrus-secrets,readonly") {
			v, err := os.ReadFile(filepath.Join(secrets, "DEPLOY_TOKEN"))
			if err != nil {
				t.Errorf("the step's secret: %v", err)
			}
			fmt.Fprintf(out, "deploying with %s\n", v)
			di, _ := os.Stat(secrets)
			fi, _ := os.Stat(filepath.Join(secrets, "DEPLOY_TOKEN"))
			modes = append(modes, di.Mode().Perm().String()+" "+fi.Mode().Perm().String())
		}
		return old(ctx, out, name, args...)
	}
	env := os.Environ()
	if _, err := buildRun(testConf, testJob); err != nil {
		t.Fatal(err)
	}
	if st := readStatus(t, dir); st.State != build.Passed {
		t.Fatalf("%+v", st)
	}
	all := strings.Join(*calls, "\n")
	if n := strings.Count(all, "dst=/run/cirrus-secrets"); n != 1 {
		t.Fatalf("secrets reached %d steps, want 1:\n%s", n, all)
	}
	if strings.Index(all, "dst=/run/cirrus-secrets") < strings.Index(all, "golang:1.25 -c") {
		t.Errorf("the secret went to the wrong step:\n%s", all)
	}
	if !slices.Equal(modes, []string{"-r-x------ -r--------"}) {
		t.Errorf("the secrets folder and file modes: %v", modes)
	}
	if left, _ := filepath.Glob(filepath.Join(buildSecretsDir, "*")); len(left) != 0 {
		t.Errorf("secrets left after the build: %v", left)
	}
	if !slices.Equal(env, os.Environ()) {
		t.Error("the build changed the helper's own environment")
	}
	log, _ := os.ReadFile(filepath.Join(dir, "log"))
	if strings.Contains(string(log), "tok-abcdef123456") || !strings.Contains(string(log), "deploying with ***") {
		t.Errorf("log:\n%s", log)
	}
	if _, err := os.Stat(secretsFile(testJob)); !os.IsNotExist(err) {
		t.Error("the secrets file is still there")
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "request.json")); strings.Contains(string(raw), "tok-abcdef123456") {
		t.Error("the stored request has the secret")
	}
	if !strings.Contains(string(log), "Cache manual-v1:") || !strings.Contains(all, "dst=/cache") {
		t.Errorf("no cache:\n%s\n%s", log, all)
	}
}

func TestBuildCacheOverTheLimitStartsEmpty(t *testing.T) {
	dir, _ := secretBuild(t, func([]string) int { return 0 })
	cache := filepath.Join(buildCacheDir, "notes", "manual-v1")
	os.MkdirAll(cache, 0o700)
	os.WriteFile(filepath.Join(cache, "big"), make([]byte, 3<<20), 0o600)
	c := testConf
	c.Build.CacheMB = 1 // below the 64 MB floor the setting allows, to keep the test small
	if _, err := buildRun(c, testJob); err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(filepath.Join(dir, "log"))
	if !strings.Contains(string(log), "over the 1 MB limit, so it starts empty") {
		t.Fatalf("log:\n%s", log)
	}
	if _, err := os.Stat(filepath.Join(cache, "big")); !os.IsNotExist(err) {
		t.Error("the big file is still in the cache")
	}
}

func TestPruneCaches(t *testing.T) {
	root := t.TempDir()
	old, fresh := filepath.Join(root, "a", "manual-default"), filepath.Join(root, "b", "push-default")
	os.MkdirAll(old, 0o700)
	os.MkdirAll(fresh, 0o700)
	past := time.Now().Add(-40 * 24 * time.Hour)
	os.Chtimes(old, past, past)
	pruneCaches(root, 30*24*time.Hour, time.Now())
	if _, err := os.Stat(filepath.Join(root, "a")); !os.IsNotExist(err) {
		t.Error("the unused cache and its empty repository folder stayed")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Error("a recent cache was removed")
	}
}

func TestBuildRefusesSecretsThatDontMatch(t *testing.T) {
	_, calls := secretBuild(t, func([]string) int { return 0 })
	os.WriteFile(secretsFile(testJob), []byte(`{"OTHER":"abcdefghij"}`), 0o600)
	if _, err := buildRun(testConf, testJob); err == nil {
		t.Fatal("ran with the wrong secrets")
	}
	if len(*calls) != 0 {
		t.Fatalf("ran %v", *calls)
	}
}

// While a step runs, its workspace is out of every other account's reach.
func TestWorkspaceIsClosedOff(t *testing.T) {
	var dir string
	seen := false
	dir, _ = fakeBuild(t, func(a []string) int {
		if len(a) > 1 && a[1] == "run" {
			fi, err := os.Stat(filepath.Join(dir, "closed"))
			if err != nil || fi.Mode().Perm() != 0o700 {
				t.Errorf("the folder around the workspace: %v %v", fi, err)
			}
			if !strings.Contains(strings.Join(a, " "), "src="+filepath.Join(dir, "closed", "workspace")+",") {
				t.Error("the step got another folder:", a)
			}
			seen = true
		}
		return 0
	})
	if _, err := buildRun(conf{ContainerRuntime: "docker"}, testJob); err != nil || !seen {
		t.Error(err, seen)
	}
}
