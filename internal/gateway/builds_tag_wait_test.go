package gateway

import (
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/build"
)

// finish ends a build and lets the waiting tags hear of it.
func (p *pushRepo) finish(id, state string) {
	p.t.Helper()
	if _, err := p.s.builds.update(id, func(b *BuildRun) error { b.State = state; return nil }); err != nil {
		p.t.Fatal(err)
	}
	p.s.tagWaitsSoon(p.t.Context(), "notes")
}

func (p *pushRepo) tagAt(tag string) string {
	refs, _ := p.s.git.Refs(p.t.Context(), "notes")
	return refs["refs/tags/"+tag]
}

func (p *pushRepo) told(what string) int {
	n := 0
	for _, e := range p.s.store.RecentAudit(200) {
		if strings.Contains(e.What, what) {
			n++
		}
	}
	return n
}

func versionRepo(t *testing.T) *pushRepo {
	p := newPushRepo(t)
	p.action(`{"action":"git_build_settings","args":{"name":"notes","on_push":"yes","wake":"no","tag_from":"VERSION"}}`)
	p.push("main", map[string]string{build.File: testPipeline, ".cirrus/release.yml": releasePipeline, "VERSION": "1.0.0\n"})
	waitFor(t, "the branch's build", func() bool { return len(p.builds()) == 1 && len(p.s.tagWaits.get("notes")) == 1 })
	return p
}

// A version whose build fails isn't tagged; the fix that passes is.
func TestReleaseTagWaitsForAPassedBuild(t *testing.T) {
	p := versionRepo(t)
	p.finish(p.builds()[0].ID, build.Failed)
	p.s.tagWaitsDue(t.Context())
	if p.tagAt("v1.0.0") != "" || p.told("Held back the tag v1.0.0") != 1 {
		t.Fatalf("a failed commit: tag %q, told %d times", p.tagAt("v1.0.0"), p.told("Held back"))
	}
	// The wait outlives the gateway.
	if got := openTagWaits(filepath.Clean(p.s.tagWaits.path)).get("notes"); len(got) != 1 || got[0].Tag != "v1.0.0" {
		t.Fatalf("saved: %+v", got)
	}
	p.push("main", map[string]string{"fix.txt": "1"})
	fix := p.tip("main")
	waitFor(t, "the fix's build", func() bool { return p.builds()[0].Commit == fix })
	if p.tagAt("v1.0.0") != "" {
		t.Fatal("tagged before the fix was built")
	}
	p.finish(p.builds()[0].ID, build.Passed)
	if p.tagAt("v1.0.0") != fix || len(p.s.tagWaits.get("notes")) != 0 {
		t.Fatalf("after the fix: %q, want %s", p.tagAt("v1.0.0"), fix)
	}
	if b := p.builds()[0]; !b.Tag || b.Ref != "v1.0.0" || b.File != "release" {
		t.Fatalf("the tag's build: %+v", b)
	}
}

// A version that failed and was then replaced is let go.
func TestReleaseTagOfAReplacedVersion(t *testing.T) {
	p := versionRepo(t)
	first := p.builds()[0].ID
	p.push("main", map[string]string{"VERSION": "1.1.0\n"})
	waitFor(t, "the second wait", func() bool { return p.builds()[0].ID != first && p.told("Didn't tag v1.0.0") == 1 })
	p.finish(p.builds()[0].ID, build.Passed)
	if p.tagAt("v1.0.0") != "" || p.tagAt("v1.1.0") != p.tip("main") {
		t.Fatalf("v1.0.0 %q, v1.1.0 %q", p.tagAt("v1.0.0"), p.tagAt("v1.1.0"))
	}
}

// A version merged once its builds passed is tagged, and the tag builds.
func TestReleaseTagOfAWaitingMerge(t *testing.T) {
	p := waitRepo(t, true)
	p.action(`{"action":"git_build_settings","args":{"name":"notes","on_push":"yes","wake":"no","tag_from":"VERSION"}}`)
	p.push("work", map[string]string{"VERSION": "2.0.0\n", ".cirrus/release.yml": releasePipeline})
	settle()
	p.wait("merge")
	sha := p.pull().Wait.SHA
	p.end(p.buildOf(sha).ID, build.Passed)
	if p.tagAt("v2.0.0") != sha {
		t.Fatalf("tag %q, want %s", p.tagAt("v2.0.0"), sha)
	}
	if b := p.builds()[0]; !b.Tag || b.File != "release" {
		t.Fatalf("no build of the tag: %+v", b)
	}
}
