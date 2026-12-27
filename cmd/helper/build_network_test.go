package main

import (
	"context"
	"io"
	"sync"
	"testing"
	"time"
)

// Builds that start together on a new server make their network once.
func TestBuildsMakeTheirNetworkOnce(t *testing.T) {
	var mu sync.Mutex
	made, asked := false, 0
	fakeBuild(t, func([]string) int { return 0 })
	buildCmd = func(_ context.Context, _ io.Writer, _ string, args ...string) (int, error) {
		mu.Lock()
		there := made
		mu.Unlock()
		time.Sleep(20 * time.Millisecond) // as long as the runtime takes
		mu.Lock()
		defer mu.Unlock()
		if args[1] == "inspect" {
			return map[bool]int{true: 0, false: 1}[there], nil
		}
		asked++
		if made {
			return 1, nil
		}
		made = true
		return 0, nil
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b := &builder{c: testConf, log: io.Discard}
			if err := b.network(t.Context()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if asked != 1 {
		t.Errorf("the network was created %d times", asked)
	}
}
