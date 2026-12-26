package agent

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Setup's job can end while a report is being made. A report that says it's
// done must have the pages it switched on, or the panel goes without them
// until the next one.
func TestAReportNeverSaysDoneWithOldPages(t *testing.T) {
	dir := t.TempDir()
	jobs, pages, helper := filepath.Join(dir, "jobs"), filepath.Join(dir, "pages"), filepath.Join(dir, "helper")
	started := time.Now().UTC().Format(time.RFC3339)
	job := func(state string) string {
		return `{"job":"0123456789abcdef","action":"setup","state":"` + state + `","started":"` + started + `"}`
	}
	// The job ends right after this helper has listed the pages.
	script := `#!/bin/sh
case "$1" in
features)
	cat ` + pages + `
	echo '{"modules":["os","files"]}' >` + pages + `
	echo '` + job("done") + `' >` + jobs + `/j.json ;;
setup-status) echo '{"managed":true,"pages":[]}' ;;
*) echo '{}' ;;
esac
`
	for path, text := range map[string]string{pages: `{"modules":["os"]}`, helper: script, filepath.Join(jobs, "j.json"): job("running")} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	c := &Collector{Helper: []string{helper}, JobsDir: jobs, DockerSocket: filepath.Join(dir, "none")}
	for i, want := range []struct {
		state string
		files bool
	}{{"running", false}, {"done", true}} {
		s := c.Collect(t.Context())
		if len(s.Jobs) != 1 {
			t.Fatalf("report %d: jobs %+v, problems %s", i, s.Jobs, strings.Join(s.Errors, "; "))
		}
		if got := s.Jobs[0].State; got != want.state || slices.Contains(s.Features, "files") != want.files {
			t.Errorf("report %d: job %s with pages %v", i, got, s.Features)
		}
	}
}
