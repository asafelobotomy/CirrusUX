package build

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPipelineRootAndArtifacts(t *testing.T) {
	p, err := Parse([]byte("artifacts:\n  - dist/\n  - build/*.tar.gz\nsteps:\n  - name: deps\n    image: archlinux:latest\n    root: true\n    commands:\n      - pacman -Syu --noconfirm cmake\n  - name: test\n    image: archlinux:latest\n    commands:\n      - ctest\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !p.Steps[0].Root || p.Steps[1].Root || !slices.Equal(p.Artifacts, []string{"dist/", "build/*.tar.gz"}) {
		t.Fatalf("%+v", p)
	}
	for _, bad := range []string{"/etc/passwd", "../other", "a/../../b", "dist//x", "a[b]", "", "x\ny"} {
		if err := checkArtifacts([]string{bad}); err == nil {
			t.Errorf("artifacts %q was accepted", bad)
		}
	}
	if _, err := Parse([]byte("steps:\n  - name: a\n    image: alpine:3\n    root: yes\n    commands:\n      - id\n")); err == nil {
		t.Error("root: yes was accepted; it is true or false")
	}
}

func TestRootStepArgs(t *testing.T) {
	r := Request{Job: "0123456789abcdef", Repo: "notes", Ref: "main", Commit: strings.Repeat("a", 40),
		Pipeline: Pipeline{Minutes: 5, Steps: []Step{
			{Name: "deps", Image: "archlinux:latest", Commands: []string{"id"}, Root: true},
			{Name: "test", Image: "archlinux:latest", Commands: []string{"id"}},
		}}}
	root := strings.Join(RunArgs(r, 0, "/ws", "", "", Limits{MemoryMB: 512, CPUs: 1, Pids: 64}), " ")
	plain := strings.Join(RunArgs(r, 1, "/ws", "", "", Limits{MemoryMB: 512, CPUs: 1, Pids: 64}), " ")
	for _, want := range []string{"--user 0:0", "--cap-drop ALL", "--cap-add CHOWN", "--security-opt no-new-privileges", "--network " + Network} {
		if !strings.Contains(root, want) {
			t.Errorf("root step: missing %q in %s", want, root)
		}
	}
	// Whatever the step is, it never gets these.
	for _, never := range []string{"--privileged", "SYS_ADMIN", "NET_ADMIN", "NET_RAW", "SYS_PTRACE", "SYS_MODULE", "MKNOD", "--network host", "docker.sock", "--device"} {
		if strings.Contains(root, never) {
			t.Errorf("root step has %q: %s", never, root)
		}
	}
	if strings.Contains(plain, "--cap-add") || !strings.Contains(plain, "--read-only") || !strings.Contains(plain, "--user 65532:65532") {
		t.Errorf("a plain step changed: %s", plain)
	}
}

func TestCollect(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "secret"), []byte("host file"), 0o600)
	write := func(name, body string, mode os.FileMode) {
		p := filepath.Join(ws, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("dist/app", "binary", 0o755)
	write("dist/sub/notes.txt", "notes", 0o644)
	write("build/a.tar.gz", "a", 0o644)
	write("build/b.log", "b", 0o644)
	// What a build could leave to trick root: links out of the workspace.
	os.Symlink(filepath.Join(outside, "secret"), filepath.Join(ws, "dist/link"))
	os.Symlink(outside, filepath.Join(ws, "dist/dirlink"))
	os.Symlink(outside, filepath.Join(ws, "shots"))

	var buf bytes.Buffer
	n, err := Collect(ws, []string{"dist/", "build/*.tar.gz", "shots", "missing", "dist/app"}, &buf, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	zr, _ := gzip.NewReader(&buf)
	tr := tar.NewReader(zr)
	got := map[string]string{}
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		body, _ := io.ReadAll(tr)
		got[h.Name] = string(body)
		if h.Name == "dist/app" && h.Mode != 0o755 {
			t.Errorf("dist/app mode %o", h.Mode)
		}
	}
	want := map[string]string{"dist/app": "binary", "dist/sub/notes.txt": "notes", "build/a.tar.gz": "a"}
	if n != len(want) || len(got) != len(want) {
		t.Fatalf("kept %d: %v", n, got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q", k, got[k])
		}
	}
	if _, err := Collect(ws, []string{"dist"}, io.Discard, 8); !errors.Is(err, ErrArtifactsTooLarge) {
		t.Errorf("over the limit: %v", err)
	}
}
