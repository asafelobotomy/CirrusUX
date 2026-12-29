package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"time"

	"cirrusux/internal/build"
)

// One step of a build: its services, its tries, its own time limit.

// serviceWait is how long a step's services have to be ready.
const serviceWait = 2 * time.Minute

// servicePoll is how often that is asked; tests shorten it.
var servicePoll = time.Second

// stepError is a step that failed, with its exit code (-1 without one).
type stepError struct {
	code int
	msg  string
}

func (e *stepError) Error() string { return e.msg }

func failedStep(format string, a ...any) *stepError {
	return &stepError{code: -1, msg: fmt.Sprintf(format, a...)}
}

// step runs step i, again as often as its retries: allow while it fails.
func (b *builder) step(ctx context.Context, i int, s build.Step) error {
	now := time.Now()
	ss := &b.st.Steps[i]
	ss.State, ss.Started = build.Running, &now
	b.save()
	b.logf("\n── Step %d of %d: %s (%s) ──\n", i+1, len(b.req.Pipeline.Steps), s.Name, s.Image)
	var failed *stepError
	for try := 1; ; try++ {
		if try > 1 {
			ss.Tries = try
			b.save()
			b.logf("\n%s. Trying again (%d of %d).\n", failed.msg, try, s.Retries+1)
		}
		failed = b.tryStep(ctx, i, s)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if failed == nil || try > s.Retries {
			break
		}
	}
	end := time.Now()
	ss.State, ss.Finished = build.Passed, &end
	code := 0
	if failed != nil {
		ss.State, code = build.Failed, failed.code
	}
	if code >= 0 {
		ss.Exit = &code
	}
	b.save()
	if failed != nil {
		return failed
	}
	return nil
}

func (b *builder) tryStep(ctx context.Context, i int, s build.Step) *stepError {
	if s.Minutes > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(s.Minutes)*time.Minute)
		defer cancel()
	}
	err := b.runStep(ctx, i, s)
	if err != nil && s.Minutes > 0 && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return failedStep("Step %s stopped after its time limit (%d min)", s.Name, s.Minutes)
	}
	return err
}

func (b *builder) runStep(ctx context.Context, i int, s build.Step) *stepError {
	if err := b.pull(ctx, s, s.Image); err != nil {
		return err
	}
	if len(s.Services) > 0 {
		defer b.stopServices(i, s)
		if err := b.startServices(ctx, i, s); err != nil {
			return err
		}
	}
	secrets, err := b.stepSecrets(i)
	defer b.dropSecrets(i)
	if err != nil {
		return failedStep("Step %s: couldn't hand over its secrets: %v", s.Name, err)
	}
	lim := b.c.Build.limits()
	lim.AppArmor = b.appArmor
	code, err := b.cmd(ctx, build.RunArgs(b.req, i, b.workspace(), b.cache, secrets, lim)...)
	if ctx.Err() != nil || err != nil {
		// The runtime keeps a container going when its client is stopped.
		b.remove(build.ContainerName(b.req.Job, i))
	}
	if s.Root {
		// What a root step made is root's; later steps, which aren't, get it back.
		if cerr := b.reown(); cerr != nil && err == nil && ctx.Err() == nil {
			return failedStep("Step %s: %v", s.Name, cerr)
		}
	}
	switch {
	case err != nil:
		return failedStep("Step %s: %v", s.Name, err)
	case code == 137:
		return &stepError{code, fmt.Sprintf("Step %s was killed, most likely for using more than its %d MB of memory (BUILD_MEMORY_MB)", s.Name, lim.MemoryMB)}
	case code != 0:
		if len(s.Services) > 0 {
			b.serviceLogs(i, s, len(s.Services))
		}
		return &stepError{code, fmt.Sprintf("Step %s failed (exit code %d)", s.Name, code)}
	}
	return nil
}

// pull makes sure the server has a step's image. One it already has is
// used as it is, without asking the registry, unless the pipeline says
// images: fresh; then a registry that can't be reached still leaves the
// copy that is here to build with.
func (b *builder) pull(ctx context.Context, s build.Step, image string) *stepError {
	have := b.hasImage(ctx, image)
	if have && b.req.Pipeline.Images != build.ImagesFresh {
		b.logf("Using the image %s that is already on the server\n", image)
		return nil
	}
	if code, err := b.cmd(ctx, "pull", image); err != nil || code != 0 {
		if have && ctx.Err() == nil {
			b.logf("Couldn't pull %s: using the copy that is already on the server\n", image)
			return nil
		}
		return failedStep("Step %s: couldn't pull %s", s.Name, image)
	}
	return nil
}

// hasImage says whether the runtime has an image by that name. Docker and
// Podman both answer `image inspect` with a failure for one they lack.
func (b *builder) hasImage(ctx context.Context, image string) bool {
	code, err := buildCmd(ctx, io.Discard, b.rt(), "image", "inspect", "--format", "{{.Id}}", image)
	return err == nil && code == 0
}

// remove deletes containers and the storage they made, also when the
// build is being stopped.
func (b *builder) remove(names ...string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	buildCmd(ctx, io.Discard, b.rt(), append([]string{"rm", "-f", "-v"}, names...)...)
}

// startServices starts a step's services in order and waits until each is
// ready.
func (b *builder) startServices(ctx context.Context, i int, s build.Step) *stepError {
	for k, sv := range s.Services {
		if err := b.pull(ctx, s, build.ServiceImage(sv.Image)); err != nil {
			return err
		}
		b.logf("Starting service %s (%s)\n", sv.Name, sv.Image)
		if code, err := buildCmd(ctx, b.quiet(), b.rt(), build.ServiceArgs(b.rt(), b.req, i, k, b.c.Build.limits())...); err != nil || code != 0 {
			b.serviceLogs(i, s, k)
			return failedStep("Step %s: couldn't start its service %s", s.Name, sv.Name)
		}
	}
	for k, sv := range s.Services {
		if err := b.awaitService(ctx, i, k, s, sv); err != nil {
			b.serviceLogs(i, s, len(s.Services))
			return err
		}
	}
	return nil
}

func (b *builder) awaitService(ctx context.Context, i, k int, s build.Step, sv build.Service) *stepError {
	name := build.ServiceName(b.req.Job, i, k)
	ctx, cancel := context.WithTimeout(ctx, serviceWait)
	defer cancel()
	var said bytes.Buffer // by the last try
	for {
		// top fails once the container has stopped, and unlike exec needs
		// nothing from the image.
		if code, err := buildCmd(ctx, io.Discard, b.rt(), "top", name); err == nil && code != 0 {
			return failedStep("Step %s: its service %s stopped by itself", s.Name, sv.Name)
		}
		if sv.Ready == "" {
			return nil // being up is all that can be asked
		}
		said.Reset()
		if code, err := buildCmd(ctx, &cappedLog{w: &said, left: 2000}, b.rt(), "exec", name, "/bin/sh", "-c", sv.Ready); err == nil && code == 0 {
			b.logf("Service %s is ready\n", sv.Name)
			return nil
		}
		select {
		case <-ctx.Done():
			b.logf("\nThe last try of ready: in service %s printed:\n%s\n", sv.Name, bytes.TrimSpace(said.Bytes()))
			return failedStep("Step %s: its service %s wasn't ready within %d minutes", s.Name, sv.Name, int(serviceWait.Minutes()))
		case <-time.After(servicePoll):
		}
	}
}

// serviceLogs adds the end of what the first n services printed to the
// build's log.
func (b *builder) serviceLogs(i int, s build.Step, n int) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for k, sv := range s.Services[:n] {
		b.logf("\nThe last lines of service %s:\n", sv.Name)
		b.cmd(ctx, "logs", "--tail", "40", build.ServiceName(b.req.Job, i, k))
	}
}

// stopServices removes a step's services. The first goes last: the others
// use its network.
func (b *builder) stopServices(i int, s build.Step) {
	for k := len(s.Services) - 1; k >= 0; k-- {
		b.remove(build.ServiceName(b.req.Job, i, k))
	}
}

// quiet is the build's log without the container's ID that starting one
// in the background prints.
func (b *builder) quiet() io.Writer { return dropID{b.log} }

var containerIDRe = regexp.MustCompile(`^[0-9a-f]{64}\s*$`)

type dropID struct{ w io.Writer }

func (d dropID) Write(p []byte) (int, error) {
	if containerIDRe.Match(p) {
		return len(p), nil
	}
	return d.w.Write(p)
}
