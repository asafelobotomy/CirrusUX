package gateway

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"

	"cirrusux/internal/build"
)

func (p *pushRepo) tag(name string) {
	p.t.Helper()
	runGit(p.t, p.work, "tag", "-a", "-m", name, name)
	runGit(p.t, p.work, "push", "-q", "origin", name)
}

func TestTagsBuildOnlyWhereAPipelineAsks(t *testing.T) {
	p := newPushRepo(t)
	p.setBuildSettings("yes", "no")
	release := "tags:\n  - v*\n" + testPipeline
	nightly := "branches:\n  - nightly\n" + testPipeline
	p.push("main", map[string]string{build.File: testPipeline, ".cirrus/release.yml": release, ".cirrus/nightly.yml": nightly, ".cirrus/notes.txt": "x"})
	waitFor(t, "the branch's build", func() bool { return len(p.builds()) == 1 })
	settle()
	if b := p.builds(); len(b) != 1 || b[0].Ref != "main" || b[0].File != "" {
		t.Fatalf("a push to main: %+v", b)
	}

	// A tag the release pipeline names builds under it, and only it.
	p.tag("v1.0.0")
	waitFor(t, "the tag's build", func() bool { return len(p.builds()) == 2 })
	settle()
	list := p.builds()
	if len(list) != 2 || list[0].Ref != "v1.0.0" || list[0].File != "release" || !list[0].Auto {
		t.Fatalf("a v tag: %+v", list[0])
	}
	if head := runGit(t, p.work, "rev-parse", "HEAD"); list[0].Commit != head {
		t.Errorf("the tag's build is of %s, want the commit %s", list[0].Commit, head)
	}
	// A tag nothing names builds nothing.
	p.tag("try-1")
	settle()
	if n := len(p.builds()); n != 2 {
		t.Fatalf("%d builds after a tag no pipeline names", n)
	}
	// Another pipeline builds a branch only when it names it: nightly gets
	// build.yml's build and nightly.yml's.
	p.push("nightly", map[string]string{"a.txt": "x"})
	waitFor(t, "both builds of nightly", func() bool { return len(p.builds()) == 4 })
	files := map[string]bool{}
	for _, b := range p.builds()[:2] {
		if b.Ref != "nightly" {
			t.Errorf("unexpected build %+v", b)
		}
		files[b.File] = true
	}
	if !files[""] || !files["nightly"] {
		t.Errorf("pipelines built for nightly: %v", files)
	}
}

func TestBuildSourceWithHistoryAndAnotherRepository(t *testing.T) {
	pipeline := "git: true\nsources:\n  - repo: kit\n    path: deps/kit\n" + testPipeline
	s, h, sha := buildServer(t, pipeline)

	// The other repository has to be here before a build can start.
	w := do(h, "POST", "/api/git/repos/notes/builds", `{"ref":"main"}`, actor)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "no repository called kit") {
		t.Fatalf("a missing source: %d %s", w.Code, w.Body)
	}
	if err := s.git.Create(t.Context(), "kit", ""); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	runGit(t, work, "clone", "-q", s.git.Dir+"/kit.git", ".")
	writeFile(t, work+"/check.sh", "echo kit")
	runGit(t, work, "add", "-A")
	runGit(t, work, "commit", "-q", "-m", "Kit")
	runGit(t, work, "push", "-q", "origin", "HEAD:main")

	w = do(h, "POST", "/api/git/repos/notes/builds", `{"ref":"main"}`, actor)
	var run BuildRun
	json.Unmarshal(w.Body.Bytes(), &run)
	if w.Code != http.StatusAccepted {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	w = do(h, "GET", "/agent/builds/"+run.ID+"/source", "", agentHdr)
	if w.Code != http.StatusOK {
		t.Fatalf("source: %d %s", w.Code, w.Body)
	}
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/s.tgz", w.Body.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("tar", "-xzf", dir+"/s.tgz", "-C", dir).CombinedOutput(); err != nil {
		t.Fatalf("tar: %v %s", err, out)
	}
	if b, _ := os.ReadFile(dir + "/deps/kit/check.sh"); string(b) != "echo kit" {
		t.Errorf("the other repository's file: %q", b)
	}
	if got := runGit(t, dir, "rev-parse", "HEAD"); got != sha {
		t.Errorf("HEAD in the source = %s, want %s", got, sha)
	}
}
