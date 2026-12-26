package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"cirrusux/internal/build"
)

// Builds take turns. At most BUILD_MAX_PARALLEL run at once, so a burst of
// pushes can't take every core and all the memory, and only one build at a
// time uses a cache folder, so two never write the same cache together.
// A build that has to wait says so in its log and starts when it can.

// buildLocksDir holds the lock files. It is under /run, so nothing stale
// outlives a reboot; tests point it elsewhere.
var buildLocksDir = "/run/cirrusux-builds"

// buildMaxWait is how long a build waits for its turn before it gives up.
// The build's own time limit starts once it has its turn.
const buildMaxWait = time.Hour

// buildWaitPoll is how often a waiting build looks again.
var buildWaitPoll = 2 * time.Second

// waitTurn blocks until the build may run and returns what ends its turn.
// The locks are flocks on open files: they go with the process, however it
// ends, so a build that crashes can't keep others out.
func waitTurn(ctx context.Context, parallel int, r build.Request, logf func(string, ...any)) (func(), error) {
	none := func() {}
	if err := os.MkdirAll(buildLocksDir, 0o700); err != nil {
		return none, err
	}
	deadline := time.Now().Add(buildMaxWait)
	var held []*os.File
	release := func() {
		for _, f := range held {
			f.Close()
		}
	}
	take := func(why string, names ...string) error {
		said := false
		for {
			for _, n := range names {
				f, err := tryLock(filepath.Join(buildLocksDir, n))
				if err != nil {
					return err
				}
				if f != nil {
					held = append(held, f)
					return nil
				}
			}
			if !said {
				said = true
				logf("Waiting: %s.\n", why)
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("waited %s for other builds to finish, so this one didn't run", buildMaxWait)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(buildWaitPoll):
			}
		}
	}
	// The cache first, then a slot: a build waiting for its cache doesn't
	// hold up others, and the fixed order means no two can block each other.
	if r.CacheKey != "" {
		if err := take("another build is using this repository's "+r.CacheKey+" cache", "cache-"+r.Repo+"@"+r.CacheKey); err != nil {
			release()
			return none, err
		}
	}
	slots := make([]string, parallel)
	for i := range slots {
		slots[i] = "slot-" + strconv.Itoa(i+1)
	}
	why := fmt.Sprintf("this server runs %d builds at a time (BUILD_MAX_PARALLEL)", parallel)
	if parallel == 1 {
		why = "this server runs one build at a time (BUILD_MAX_PARALLEL)"
	}
	if err := take(why, slots...); err != nil {
		release()
		return none, err
	}
	return release, nil
}

// tryLock takes the lock file at path if nobody holds it: the open file,
// or nil when it is held.
func tryLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		return f, nil
	}
	f.Close()
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return nil, nil
	}
	return nil, err
}
