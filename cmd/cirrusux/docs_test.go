package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// docs/CLI.md's download example names the release this is (make bump
// rewrites it).
func TestDownloadExampleIsThisVersion(t *testing.T) {
	v, err := os.ReadFile("../../VERSION")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile("../../docs/CLI.md")
	if err != nil {
		t.Fatal(err)
	}
	now := "v" + strings.TrimSpace(string(v))
	for _, want := range []string{"\nv=" + now + " f=", "Get-FileHash cirrusux-cli-" + now + "-", "tar -xzf cirrusux-cli-" + now + "-"} {
		if !strings.Contains(string(doc), want) {
			t.Errorf("docs/CLI.md has no %q: scripts/bump-version.sh writes it", strings.TrimSpace(want))
		}
	}
}

// What the server has only begun isn't called done.
func TestFinishSaysStarted(t *testing.T) {
	for label, want := range map[string]string{"Started a system backup (from the command line, laptop)": "Started. It goes on by itself.\n", "Restarted kavita": "Done.\n"} {
		var errs bytes.Buffer
		tl := &tool{out: &bytes.Buffer{}, err: &errs, flags: flags{}}
		if err := tl.finish(outcome{State: "done", Label: label}, nil); err != nil || errs.String() != want {
			t.Errorf("%s: %q %v, want %q", label, errs.String(), err, want)
		}
	}
}
