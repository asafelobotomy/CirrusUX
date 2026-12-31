package appjob

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A copy that runs out of time leaves the app running as it was, not
// stopped: the job must end the copy and start the app again itself.
func TestLateCopyStartsTheAppAgain(t *testing.T) {
	e, rt, media := testEnv(t)
	if err := e.Run(context.Background(), navidrome(media)); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(e.Host.AppsDir, "navidrome", "data", "db"), []byte("v1"), 0o644)
	rt.calls = nil
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	e.Copy = func(ctx context.Context, _, _ string) error {
		<-ctx.Done()
		return ctx.Err()
	}
	err := e.Run(ctx, Request{Job: "bbbb1111", Action: "update", App: "navidrome", Tag: "0.67.0", Digest: "sha256:" + strings.Repeat("a", 64)})
	if err == nil || !strings.Contains(err.Error(), "runs on 0.66.0 as before") {
		t.Fatalf("err = %v", err)
	}
	if last := rt.calls[len(rt.calls)-1]; last != "up navidrome 0.66.0" {
		t.Errorf("calls = %v", rt.calls)
	}
	if err := CopyTree(ctx, t.TempDir(), filepath.Join(t.TempDir(), "x")); err == nil {
		t.Error("a copy started after the time was up")
	}
}
