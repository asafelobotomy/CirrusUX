package main

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"cirrusux/internal/build"
)

func waitSetup(t *testing.T) {
	t.Helper()
	oldDir, oldPoll := buildLocksDir, buildWaitPoll
	buildLocksDir, buildWaitPoll = t.TempDir(), 5*time.Millisecond
	t.Cleanup(func() { buildLocksDir, buildWaitPoll = oldDir, oldPoll })
}

// No more builds than the limit run at once; the rest start as turns end.
func TestBuildsTakeTurns(t *testing.T) {
	waitSetup(t)
	var mu sync.Mutex
	running, most, waited := 0, 0, 0
	logf := func(f string, _ ...any) {
		if strings.HasPrefix(f, "Waiting") {
			mu.Lock()
			waited++
			mu.Unlock()
		}
	}
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			done, err := waitTurn(context.Background(), 2, build.Request{Repo: "notes", Job: strings.Repeat("a", 8+i)}, logf)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			running++
			most = max(most, running)
			mu.Unlock()
			time.Sleep(20 * time.Millisecond)
			mu.Lock()
			running--
			mu.Unlock()
			done()
		}()
	}
	wg.Wait()
	if most != 2 {
		t.Errorf("%d builds ran at once, want 2", most)
	}
	if waited == 0 {
		t.Error("no build said it was waiting")
	}
}

// Two builds never share a cache folder, even with slots to spare, and a
// build with another cache isn't held up.
func TestOneBuildPerCache(t *testing.T) {
	waitSetup(t)
	quiet := func(string, ...any) {}
	first, err := waitTurn(context.Background(), 4, build.Request{Repo: "notes", CacheKey: "manual-v1"}, quiet)
	if err != nil {
		t.Fatal(err)
	}
	other, err := waitTurn(context.Background(), 4, build.Request{Repo: "notes", CacheKey: "push-v1"}, quiet)
	if err != nil {
		t.Fatalf("another cache had to wait: %v", err)
	}
	other()

	var said string
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	if _, err := waitTurn(ctx, 4, build.Request{Repo: "notes", CacheKey: "manual-v1"}, func(f string, a ...any) { said = a[0].(string) }); err != context.DeadlineExceeded {
		t.Fatalf("a second build got the same cache: %v", err)
	}
	if !strings.Contains(said, "manual-v1 cache") {
		t.Errorf("the wait wasn't explained: %q", said)
	}
	first()
	again, err := waitTurn(context.Background(), 4, build.Request{Repo: "notes", CacheKey: "manual-v1"}, quiet)
	if err != nil {
		t.Fatalf("the cache wasn't free after its build ended: %v", err)
	}
	again()
}

// A cancelled build stops waiting and leaves nothing held.
func TestWaitingBuildCanBeCancelled(t *testing.T) {
	waitSetup(t)
	quiet := func(string, ...any) {}
	hold, _ := waitTurn(context.Background(), 1, build.Request{Repo: "notes"}, quiet)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(20 * time.Millisecond); cancel() }()
	if _, err := waitTurn(ctx, 1, build.Request{Repo: "notes", CacheKey: "manual-v1"}, quiet); err != context.Canceled {
		t.Fatalf("got %v", err)
	}
	hold()
	// The cancelled build took the cache lock before it waited for a slot.
	free, err := waitTurn(context.Background(), 1, build.Request{Repo: "other", CacheKey: "manual-v1"}, quiet)
	if err != nil {
		t.Fatal(err)
	}
	free()
	back, err := waitTurn(context.Background(), 1, build.Request{Repo: "notes", CacheKey: "manual-v1"}, quiet)
	if err != nil {
		t.Fatalf("the cancelled build kept its cache: %v", err)
	}
	back()
}
