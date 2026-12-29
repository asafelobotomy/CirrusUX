package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/build"
	"cirrusux/internal/fsutil"
)

// An image the server has is used without asking the registry, unless the
// pipeline says images: fresh; then a registry that is away doesn't stop
// the build.
func TestBuildUsesImagesItHas(t *testing.T) {
	imagesHere = true
	t.Cleanup(func() { imagesHere = false })
	pullFails := func(a []string) int {
		if a[1] == "pull" {
			return 1
		}
		return 0
	}
	dir, calls := fakeBuild(t, pullFails)
	if _, err := buildRun(testConf, testJob); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(*calls, "\n")
	if st := readStatus(t, dir); st.State != build.Passed || strings.Contains(all, " pull ") || !strings.Contains(all, "podman image inspect --format {{.Id}} golang:1.25") {
		t.Fatalf("%+v\n%s", st, all)
	}
	if log, _ := os.ReadFile(filepath.Join(dir, "log")); !strings.Contains(string(log), "Using the image golang:1.25 that is already on the server") {
		t.Errorf("log: %s", log)
	}

	dir, calls = fakeBuild(t, pullFails)
	req := testRequest(t)
	req.Pipeline.Images = build.ImagesFresh
	if err := fsutil.WriteJSON(filepath.Join(dir, "request.json"), req, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := buildRun(testConf, testJob); err != nil {
		t.Fatal(err)
	}
	all = strings.Join(*calls, "\n")
	if st := readStatus(t, dir); st.State != build.Passed || !strings.Contains(all, "podman pull golang:1.25") {
		t.Fatalf("images: fresh: %+v\n%s", st, all)
	}
	if log, _ := os.ReadFile(filepath.Join(dir, "log")); !strings.Contains(string(log), "Couldn't pull golang:1.25: using the copy") {
		t.Errorf("log: %s", log)
	}

	// Without the image, a failed pull fails the step.
	imagesHere = false
	dir, _ = fakeBuild(t, pullFails)
	buildRun(testConf, testJob)
	if st := readStatus(t, dir); st.State != build.Failed || !strings.Contains(st.Error, "couldn't pull golang:1.25") {
		t.Fatalf("no image: %+v", st)
	}
}
