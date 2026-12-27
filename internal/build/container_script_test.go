package build

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runScript runs a step's script with its cgroup files in a folder.
func runScript(t *testing.T, s Step, files map[string]string) (string, string, int) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600)
	}
	cmd := exec.Command("/bin/sh", "-c", strings.ReplaceAll(stepScript(s), "/sys/fs/cgroup", dir))
	out, _ := cmd.CombinedOutput()
	return string(out), dir, cmd.ProcessState.ExitCode()
}

func TestMemoryNote(t *testing.T) {
	const note = "used all its memory"
	oom, fine := map[string]string{"memory.events": "low 0\noom 2\noom_kill 1\n"}, map[string]string{"memory.events": "oom_kill 0\n"}
	fails, passes := Step{Commands: []string{"echo hi", "(exit 3)", "echo never"}}, Step{Commands: []string{"echo hi"}}
	if out, _, code := runScript(t, fails, oom); code != 3 || !strings.Contains(out, note) || strings.Contains(out, "\nnever") {
		t.Errorf("%d %s", code, out)
	}
	for _, c := range []struct {
		s Step
		f map[string]string
	}{{fails, fine}, {fails, nil}, {passes, oom}} {
		if out, _, _ := runScript(t, c.s, c.f); strings.Contains(out, note) {
			t.Errorf("said memory: %s", out)
		}
	}
}

func TestPrivilegedStepsOwnCgroup(t *testing.T) {
	files := map[string]string{"cgroup.controllers": "cpu memory pids\n", "cgroup.subtree_control": "", "cgroup.procs": "1\n"}
	s := Step{Commands: []string{"echo hi"}, Privileged: true}
	out, dir, code := runScript(t, s, files)
	if _, err := os.Stat(filepath.Join(dir, "cirrus-step", "cgroup.procs")); err != nil || code != 0 || !strings.Contains(out, "hi") {
		t.Errorf("%v %d %s", err, code, out)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "cgroup.subtree_control")); string(raw) != "+pids\n" { // each write replaces the last in a plain file
		t.Errorf("%q", raw)
	}
	s.Privileged = false
	if _, dir, _ := runScript(t, s, files); exists(filepath.Join(dir, "cirrus-step")) {
		t.Error("an ordinary step made a cgroup")
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }
