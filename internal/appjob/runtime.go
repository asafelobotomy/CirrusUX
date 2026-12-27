package appjob

import (
	"bufio"
	"cmp"
	"context"
	"errors"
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
type Docker struct {
	Exec Exec
	// RunDir is where the secrets are while the app starts, if not in RunDir.
	RunDir string
}

// compose runs docker compose on the app's file, with a value for every
// secret the file has a place for. Stopping needs no real ones.
func (d Docker) compose(ctx context.Context, id, file string, secrets map[string]string, args ...string) error {
	argv := []string{"compose", "-p", id, "-f", file}
	text, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if names := placesIn(string(text)); len(names) > 0 {
		runDir := cmp.Or(d.RunDir, RunDir)
		values := map[string]string{}
		for n, v := range secrets {
			values[placeName(n)] = v
		}
		var b strings.Builder
		for _, n := range names {
			v := values[n]
			if v == "" && secrets != nil {
				return fmt.Errorf("the secret for %s is missing", n)
			}
			fmt.Fprintf(&b, "%s=%s\n", n, cmp.Or(v, "-"))
		}
		if err := os.MkdirAll(runDir, 0o700); err != nil {
			return err
		}
		f, err := os.CreateTemp(runDir, id+"-*.env") // 0600
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		_, err = f.WriteString(b.String())
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
		argv = append(argv, "--env-file", f.Name())
	}
	return d.Exec(ctx, nil, "docker", append(argv, args...)...)
}

func (Docker) Name() string { return "docker" }

func (d Docker) Pull(ctx context.Context, ref, auth string, progress func(string)) error {
	if auth != "" {
		return d.Exec(ctx, progress, "docker", "--config", auth, "pull", ref)
	}
	return d.Exec(ctx, progress, "docker", "pull", ref)
}

func (d Docker) Up(ctx context.Context, p catalogue.Plan, appDir string) error {
	file := filepath.Join(appDir, "compose.yml")
	if err := os.MkdirAll(appDir, 0o750); err != nil {
		return err
	}
	if err := writePlan(file, lockCompose(p.Compose(), p.SecretValues), planMode(p)); err != nil {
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
	return d.compose(ctx, p.Name, file, p.SecretValues, "up", "-d", "--remove-orphans")
}

func (d Docker) RemoveImage(ctx context.Context, ref string) error {
	return d.Exec(ctx, nil, "docker", "image", "rm", ref)
}

func (d Docker) Down(ctx context.Context, appID, appDir string) error {
	file := filepath.Join(appDir, "compose.yml")
	if _, err := os.Stat(file); err != nil {
		return nil // never got that far
	}
	return d.compose(ctx, appID, file, nil, "down")
}

func (d Docker) Stop(ctx context.Context, appID, appDir string) error {
	file := filepath.Join(appDir, "compose.yml")
	if _, err := os.Stat(file); err != nil {
		return nil // never got that far
	}
	return d.compose(ctx, appID, file, nil, "stop")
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
func CopyTree(ctx context.Context, src, dst string) error {
	if out, err := exec.CommandContext(ctx, "cp", "-a", "--", src, dst).CombinedOutput(); err != nil {
		return fmt.Errorf("cp: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
