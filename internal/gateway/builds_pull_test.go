package gateway

import (
	"strings"
	"testing"

	"cirrusux/internal/build"
	"cirrusux/internal/githost"
)

const updatePipeline = "schedule:\n  - weekly mon 03:00\nartifacts:\n  - go.mod\n  - web\npull_request:\n  title: Newer packages\n  files:\n    - go.mod\n" + testPipeline

func goMod(version string) string {
	return "module notes\n\nrequire (\n\texample.org/a v" + version + "\n\texample.org/b v2.0.0\n)\n"
}

func TestBuildOpensAPullRequest(t *testing.T) {
	p := newPushRepo(t)
	p.wake()
	p.push("main", map[string]string{build.File: testPipeline, ".cirrus/updates.yml": updatePipeline, "go.mod": goMod("1.0.0"), "a.txt": "a"})
	p.setBuildSettings("yes", "no")
	run := func(ref string, files map[string]string) PullResult {
		t.Helper()
		b := p.finishByHand(ref, "updates", pack(t, files))
		var got BuildRun
		waitFor(t, "the pull request's answer", func() bool { got, _ = p.s.builds.get(b.ID); return got.Pull != nil })
		return *got.Pull
	}
	pull := func(n int) githost.Pull {
		t.Helper()
		got, err := p.s.git.Pull(t.Context(), "notes", n)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	tip := func() string {
		refs, _ := p.s.git.Refs(t.Context(), "notes")
		return refs["refs/heads/cirrus/updates"]
	}

	if r := run("main", map[string]string{"go.mod": goMod("1.0.0")}); r != (PullResult{}) || tip() != "" {
		t.Fatalf("nothing newer: %+v", r)
	}

	// Only the files pull_request: names are changed, and the branch builds.
	before := len(p.builds())
	if r := run("main", map[string]string{"go.mod": goMod("1.1.0"), "web/x.js": "x"}); r.Number != 1 || r.Error != "" {
		t.Fatalf("the first: %+v", r)
	}
	one := pull(1)
	if one.Title != "Newer packages" || one.Head != "cirrus/updates" || one.Base != "main" || one.HeadSHA != tip() ||
		!strings.Contains(one.Body, "| `example.org/a` | `1.0.0` | `1.1.0` |") || strings.Contains(one.Body, "example.org/b") {
		t.Fatalf("the pull request: %+v", one)
	}
	c, err := p.s.git.PullChanges(t.Context(), "notes", one)
	if err != nil || len(c.Files) != 1 {
		t.Fatalf("what it changes: %+v %v", c, err)
	}
	waitFor(t, "the branch's own build", func() bool { return len(p.builds()) == before+2 })

	// The same again changes nothing; newer ones move the same one forward.
	if r := run("main", map[string]string{"go.mod": goMod("1.1.0")}); r.Number != 1 || tip() != one.HeadSHA {
		t.Fatalf("the same again: %+v", r)
	}
	p.push("main", map[string]string{"a.txt": "b"})
	if r := run("main", map[string]string{"go.mod": goMod("1.2.0")}); r.Number != 1 || r.Error != "" {
		t.Fatalf("newer ones: %+v", r)
	}
	two := pull(1)
	if two.HeadSHA != tip() || !strings.Contains(two.Body, "`1.2.0`") {
		t.Fatalf("brought up to date: %+v", two)
	}
	for _, e := range two.Events {
		if e.Kind == "rewritten" {
			t.Fatal("the branch was rewritten")
		}
	}
	if c, err := p.s.git.PullChanges(t.Context(), "notes", two); err != nil || len(c.Files) != 1 {
		t.Fatalf("what it changes after main moved on: %+v %v", c, err)
	}

	// Closed, the same versions stay turned down; newer ones are a new one.
	if _, err := p.s.git.ClosePull(t.Context(), "notes", 1, "me"); err != nil {
		t.Fatal(err)
	}
	p.push("main", map[string]string{"a.txt": "c"})
	if r := run("main", map[string]string{"go.mod": goMod("1.2.0")}); r != (PullResult{}) {
		t.Fatalf("turned down versions came back: %+v", r)
	}
	if r := run("main", map[string]string{"go.mod": goMod("1.3.0")}); r.Number != 2 {
		t.Fatalf("newer than those turned down: %+v", r)
	}

	// A branch somebody added to is left alone, as is every other branch.
	runGit(t, p.work, "fetch", "-q", "origin")
	runGit(t, p.work, "checkout", "-q", "-b", "mine", "origin/cirrus/updates")
	p.push("cirrus/updates", map[string]string{"fix.txt": "x"})
	mine := tip()
	if r := run("main", map[string]string{"go.mod": goMod("1.4.0")}); r.Number != 0 || !strings.Contains(r.Error, "somebody else") || tip() != mine {
		t.Fatalf("over a person's commit: %+v", r)
	}
	if r := run("cirrus/updates", map[string]string{"go.mod": goMod("1.5.0")}); !strings.Contains(r.Error, "only a build of main") {
		t.Fatalf("from another branch: %+v", r)
	}
}

func TestBuildCantProposePipelines(t *testing.T) {
	p := newPushRepo(t)
	p.push("main", map[string]string{"a.txt": "a"})
	head := runGit(t, p.work, "rev-parse", "HEAD")
	for _, bad := range []string{".cirrus/build.yml", ".github/workflows/x.yml", "a/../.cirrus/build.yml", "../x", "/x", ".git/config", "a.txt/b"} {
		in := githost.Proposal{Branch: "cirrus/updates", Message: "x", Commit: head, Files: map[string][]byte{bad: []byte("x")}}
		if sha, err := p.s.git.Propose(t.Context(), "notes", in); err == nil || sha != "" {
			t.Errorf("%s was proposed", bad)
		}
	}
	if refs, _ := p.s.git.Refs(t.Context(), "notes"); refs["refs/heads/cirrus/updates"] != "" {
		t.Error("a refused proposal left a branch")
	}
}
