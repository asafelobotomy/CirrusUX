package appjob

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"cirrusux/internal/catalogue"
)

// Exec runs a command; progress, if set, gets each output line. Tests
// replace it.
type Exec func(ctx context.Context, progress func(string), name string, args ...string) error

// RunCommand is the real Exec.
func RunCommand(ctx context.Context, progress func(string), name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	var last []string
	done := make(chan struct{})
	go func() {
		defer close(done)
		// Drain whatever is left, so a line too long to scan can't leave
		// the command blocked writing to a pipe nobody reads.
		defer io.Copy(io.Discard, pr)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			last = append(last, line)
			if len(last) > 5 {
				last = last[1:]
			}
			if progress != nil {
				progress(line)
			}
		}
	}()
	err := cmd.Run()
	pw.Close()
	<-done
	if err != nil {
		return fmt.Errorf("%s: %v: %s", name, err, strings.Join(last, " / "))
	}
	return nil
}

// Docker runs apps with docker compose; the compose file lives in the
// app's folder, so the app is one `docker compose -p <id>` project.
type Docker struct{ Exec Exec }

func (Docker) Name() string { return "docker" }

func (d Docker) Pull(ctx context.Context, ref string, progress func(string)) error {
	return d.Exec(ctx, progress, "docker", "pull", ref)
}

func (d Docker) Up(ctx context.Context, p catalogue.Plan, appDir string) error {
	file := filepath.Join(appDir, "compose.yml")
	if err := os.MkdirAll(appDir, 0o750); err != nil {
		return err
	}
	if err := writePlan(file, p.Compose(), planMode(p)); err != nil {
		return err
	}
	if p.Network != "" {
		// Shared with other apps, so no one app's compose project owns it.
		if d.Exec(ctx, nil, "docker", "network", "inspect", p.Network) != nil {
			if err := d.Exec(ctx, nil, "docker", "network", "create", p.Network); err != nil && d.Exec(ctx, nil, "docker", "network", "inspect", p.Network) != nil {
				return err
			}
		}
	}
	return d.Exec(ctx, nil, "docker", "compose", "-p", p.Name, "-f", file, "up", "-d", "--remove-orphans")
}

func (d Docker) RemoveImage(ctx context.Context, ref string) error {
	return d.Exec(ctx, nil, "docker", "image", "rm", ref)
}

func (d Docker) Down(ctx context.Context, appID, appDir string) error {
	file := filepath.Join(appDir, "compose.yml")
	if _, err := os.Stat(file); err != nil {
		return nil // never got that far
	}
	return d.Exec(ctx, nil, "docker", "compose", "-p", appID, "-f", file, "down")
}

func (d Docker) Stop(ctx context.Context, appID, appDir string) error {
	file := filepath.Join(appDir, "compose.yml")
	if _, err := os.Stat(file); err != nil {
		return nil // never got that far
	}
	return d.Exec(ctx, nil, "docker", "compose", "-p", appID, "-f", file, "stop")
}

// writePlan writes a compose file or a unit with exactly mode, also over a
// file that was there with another one.
func writePlan(path, content string, mode os.FileMode) error {
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}

// CopyTree copies a folder, keeping owners, modes and times (cp -a).
func CopyTree(src, dst string) error {
	if out, err := exec.Command("cp", "-a", "--", src, dst).CombinedOutput(); err != nil {
		return fmt.Errorf("cp: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
