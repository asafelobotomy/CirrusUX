package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/execx"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/helperapi"
)

// Builds (docs/BUILDS.md). The agent leaves <job>.json (the request) and
// <job>.tar.gz (the source) in its requests folder; build-job checks the
// request again, moves both into a folder of root's own, and starts the
// build as a job of its own (build-run). Each step then runs in a fresh
// container with fixed settings: no privileges, its own network kept off
// the local one, limits on memory, CPU and processes.

// buildsDir is helperapi.BuildsDir; tests point it elsewhere.
var buildsDir = helperapi.BuildsDir

// buildSecretsDir is where builds' secrets are while they are needed: in
// memory, for root only, so they are never on a disk.
var buildSecretsDir = "/run/cirrusux-builds"

func secretsFile(job string) string { return filepath.Join(buildSecretsDir, job+".json") }

// buildCacheDir is helperapi.BuildCacheDir; tests point it elsewhere.
var buildCacheDir = helperapi.BuildCacheDir

const maxSourceGz = 1 << 30

func buildCommand(ctx context.Context, c conf, sub, job string) (helperapi.Result, error) {
	switch sub {
	case helperapi.CmdBuildJob:
		return buildJob(ctx, c, job)
	case helperapi.CmdBuildCancel:
		return buildCancel(ctx, job)
	case helperapi.CmdBuildSweep:
		sweepBuild(c, job)
		return helperapi.Result{Output: []string{"build " + job + ": cleaned up"}}, nil
	}
	return buildRun(c, job)
}

func buildJob(ctx context.Context, c conf, job string) (helperapi.Result, error) {
	raw, err := readAgentFile(helperapi.RequestsDir, job+".json", 8<<20)
	if err != nil {
		return helperapi.Result{}, err
	}
	req, err := build.ParseRequest(raw)
	if err != nil {
		removeAgentFile(helperapi.RequestsDir, job+".tar.gz")
		return helperapi.Result{}, err
	}
	if req.Job != job {
		removeAgentFile(helperapi.RequestsDir, job+".tar.gz")
		return helperapi.Result{}, errors.New("the request is for another build")
	}
	if req.Pipeline.Minutes > c.Build.maxMinutes() {
		removeAgentFile(helperapi.RequestsDir, job+".tar.gz")
		return helperapi.Result{}, fmt.Errorf("the pipeline asks for %d minutes; this server allows up to %d (BUILD_MAX_MINUTES)", req.Pipeline.Minutes, c.Build.maxMinutes())
	}
	if err := rootAllowed(c, req); err != nil {
		removeAgentFile(helperapi.RequestsDir, job+".tar.gz")
		return helperapi.Result{}, err
	}
	pruneBuilds(buildsDir, 7*24*time.Hour, time.Now())
	if err := os.MkdirAll(buildsDir, 0o755); err != nil {
		return helperapi.Result{}, err
	}
	// A build's log shows what its commands printed: not for other accounts.
	servicesOnly(buildsDir)
	dir := filepath.Join(buildsDir, job)
	if err := os.Mkdir(dir, 0o755); err != nil {
		removeAgentFile(helperapi.RequestsDir, job+".tar.gz")
		return helperapi.Result{}, fmt.Errorf("build %s: %v", job, err)
	}
	if err := copyAgentFile(helperapi.RequestsDir, job+".tar.gz", filepath.Join(dir, "source.tar.gz"), maxSourceGz); err != nil {
		os.RemoveAll(dir)
		return helperapi.Result{}, err
	}
	// The secrets go in a file of their own, in memory, which the build
	// reads and removes before its first step; the request that stays for
	// the week has none.
	if len(req.Secrets) > 0 {
		err := os.MkdirAll(buildSecretsDir, 0o700)
		if err == nil {
			err = fsutil.WriteJSON(secretsFile(job), req.Secrets, 0o600)
		}
		if err != nil {
			os.RemoveAll(dir)
			return helperapi.Result{}, err
		}
		req.Secrets = nil
	}
	if err := fsutil.WriteJSON(filepath.Join(dir, "request.json"), req, 0o600); err != nil {
		os.RemoveAll(dir)
		return helperapi.Result{}, err
	}
	pruneCaches(buildCacheDir, cacheKeepDays*24*time.Hour, time.Now())
	saveBuildStatus(dir, build.NewStatus(req, time.Now()))
	// The pipeline's own limit, the longest wait for a turn, and some slack.
	props := []string{"RuntimeMaxSec=" + strconv.Itoa(req.Pipeline.Minutes+int(buildMaxWait.Minutes())+15) + "min", "KillMode=mixed", "TimeoutStopSec=60"}
	unit, err := launchJob(ctx, job, props, helperapi.CmdBuildRun, job)
	if err != nil {
		os.Remove(secretsFile(job))
		st := build.NewStatus(req, time.Now())
		finishStatus(&st, build.Failed, err.Error())
		saveBuildStatus(dir, st)
		return helperapi.Result{}, err
	}
	return helperapi.Result{Output: []string{"build " + job + ": started as " + unit}}, nil
}

// buildCancel stops a running build. Its job sees the signal, removes the
// step's container and records the build as cancelled.
func buildCancel(ctx context.Context, job string) (helperapi.Result, error) {
	if fi, err := os.Lstat(filepath.Join(buildsDir, job)); err != nil || !fi.IsDir() {
		return helperapi.Result{}, fmt.Errorf("no build %s on this server", job)
	}
	if endLost(ctx, job) {
		if err := startSweep(ctx, job); err != nil {
			return helperapi.Result{}, fmt.Errorf("build %s had already ended, but its containers and files are still there: %v", job, err)
		}
		return helperapi.Result{Output: []string{"build " + job + ": had already ended"}}, nil
	}
	out, err := execx.Run(ctx, execx.Options{Combined: true}, "systemctl", "stop", "--no-block", "cirrusux-job-"+job+".service")
	if err != nil {
		return helperapi.Result{}, fmt.Errorf("stopping build %s: %v: %s", job, err, out)
	}
	return helperapi.Result{Output: []string{"build " + job + ": stopping"}}, nil
}

// cacheKeepDays is how long a cache folder nothing has used stays.
const cacheKeepDays = 30

// pruneCaches removes cache folders no build has used for keep.
func pruneCaches(root string, keep time.Duration, now time.Time) {
	repos, _ := os.ReadDir(root)
	for _, r := range repos {
		keys, _ := os.ReadDir(filepath.Join(root, r.Name()))
		left := len(keys)
		for _, k := range keys {
			if fi, err := k.Info(); err == nil && k.IsDir() && now.Sub(fi.ModTime()) > keep {
				os.RemoveAll(filepath.Join(root, r.Name(), k.Name()))
				left--
			}
		}
		if left == 0 && r.IsDir() {
			os.Remove(filepath.Join(root, r.Name()))
		}
	}
}

// prepareCache makes the cache folder for a build and returns its path. A
// folder over the limit is emptied first, which the log says.
func prepareCache(r build.Request, limitMB int, log func(string, ...any)) (string, error) {
	if r.CacheKey == "" {
		return "", nil
	}
	dir := build.CacheDir(buildCacheDir, r.Repo, r.CacheKey)
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return "", err
	}
	if n := dirBytes(dir); n > int64(limitMB)<<20 {
		log("The cache is %d MB, over the %d MB limit, so it starts empty.\n", n>>20, limitMB)
		if err := os.RemoveAll(dir); err != nil {
			return "", err
		}
	}
	if err := os.Mkdir(dir, 0o755); err != nil && !os.IsExist(err) {
		return "", err
	}
	if err := os.Chmod(dir, 0o755); err != nil { // the repository's folder is closed
		return "", err
	}
	if err := chownTree(dir, build.UID, build.UID); err != nil {
		return "", err
	}
	now := time.Now()
	_ = os.Chtimes(dir, now, now)
	log("Cache %s: %d MB\n", r.CacheKey, dirBytes(dir)>>20)
	return dir, nil
}

// dirBytes is the size of the files under dir, links not followed.
func dirBytes(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && e.Type().IsRegular() {
			if fi, err := e.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

func saveBuildStatus(dir string, st build.Status) {
	_ = fsutil.WriteJSON(filepath.Join(dir, "status.json"), st, 0o644)
}

func finishStatus(st *build.Status, state, msg string) {
	now := time.Now()
	st.State, st.Error, st.Finished = state, msg, &now
	for i := range st.Steps {
		s := &st.Steps[i]
		switch s.State {
		case build.Waiting:
			s.State = build.Skipped
		case build.Running:
			s.State, s.Finished = state, &now
		}
	}
}

// artifactsKeep is how long a build's kept files stay on the server. The
// gateway has its copy within minutes of the build ending.
const artifactsKeep = 24 * time.Hour

// pruneBuilds removes builds older than keep, with their logs, and the
// kept files of builds older than artifactsKeep.
func pruneBuilds(dir string, keep time.Duration, now time.Time) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		fi, err := e.Info()
		if err != nil || !e.IsDir() || !helperapi.JobRe.MatchString(e.Name()) {
			continue
		}
		switch age := now.Sub(fi.ModTime()); {
		case age > keep:
			os.RemoveAll(filepath.Join(dir, e.Name()))
		case age > artifactsKeep:
			os.Remove(filepath.Join(dir, e.Name(), build.ArtifactsFile))
		}
	}
}

// rootAllowed refuses a pipeline with a root or privileged step on a
// server that hasn't been set to run it.
func rootAllowed(c conf, r build.Request) error {
	for _, s := range r.Pipeline.Steps {
		if s.Privileged && !slices.Contains(c.Build.Privileged, r.Repo) {
			return fmt.Errorf("step %s asks for the whole machine (privileged: true), which this server doesn't allow for %s. To allow it, add %s to BUILD_PRIVILEGED in its helper.env; such a step can do anything root can (docs/BUILDS.md)", s.Name, r.Repo, r.Repo)
		}
		for _, sv := range s.Services {
			if sv.Root && !c.Build.Root {
				return fmt.Errorf("service %s of step %s asks to run as root (root: true), which this server doesn't allow. To allow it, set BUILD_ROOT=yes in its helper.env (docs/BUILDS.md)", sv.Name, s.Name)
			}
		}
		if s.Root && !c.Build.Root {
			return fmt.Errorf("step %s asks to run as root (root: true), which this server doesn't allow. To allow it, set BUILD_ROOT=yes in its helper.env (docs/BUILDS.md)", s.Name)
		}
	}
	return nil
}

// openAgentFile opens name in the agent's folder dir through an os.Root at
// its parent, as readRequest does: the agent owns that folder and could
// swap a file for a link, which the os.Root keeps from leading anywhere
// else. Only a regular file up to limit bytes is read.
func openAgentFile(dir, name string, limit int64) (*os.File, func(), error) {
	root, err := os.OpenRoot(filepath.Dir(dir))
	if err != nil {
		return nil, nil, err
	}
	rel := filepath.Join(filepath.Base(dir), name)
	done := func() { root.Remove(rel); root.Close() }
	f, err := root.OpenFile(rel, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		done()
		return nil, nil, fmt.Errorf("%s: %v", name, err)
	}
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() || fi.Size() > limit {
		f.Close()
		done()
		return nil, nil, fmt.Errorf("%s isn't a regular file of up to %d KB", name, limit>>10)
	}
	return f, func() { f.Close(); done() }, nil
}

func readAgentFile(dir, name string, limit int64) ([]byte, error) {
	f, done, err := openAgentFile(dir, name, limit)
	if err != nil {
		return nil, err
	}
	defer done()
	return io.ReadAll(io.LimitReader(f, limit))
}

func copyAgentFile(dir, name, to string, limit int64) error {
	f, done, err := openAgentFile(dir, name, limit)
	if err != nil {
		return err
	}
	defer done()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, io.LimitReader(f, limit))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

func removeAgentFile(dir, name string) {
	if root, err := os.OpenRoot(filepath.Dir(dir)); err == nil {
		root.Remove(filepath.Join(filepath.Base(dir), name))
		root.Close()
	}
}
