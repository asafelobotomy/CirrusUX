package build

import (
	"strings"
	"testing"
)

const stepText = "steps:\n  - name: t\n    image: alpine:3\n    commands:\n      - true\n"

func TestPipelineGitSourcesTagsAndStepFlags(t *testing.T) {
	p, err := Parse([]byte(`git: true
tags:
  - v*
sources:
  - repo: uq
    ref: v0.3.85
    path: deps/uq
  - repo: kit
    path: kit
steps:
  - name: t
    image: alpine:3
    always: true
    allow_failure: true
    commands:
      - "true"
`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Git != GitShallow || len(p.Sources) != 2 || p.Sources[0] != (Source{Repo: "uq", Ref: "v0.3.85", Path: "deps/uq"}) || p.Sources[1].Ref != "" {
		t.Errorf("%+v", p)
	}
	if !p.Steps[0].Always || !p.Steps[0].AllowFailure {
		t.Errorf("step flags: %+v", p.Steps[0])
	}
	if !p.BuildsOnTag("v1.2.3") || p.BuildsOnTag("nightly") || !p.BuildsOnPush("anything") {
		t.Error("tags: v* should match v1.2.3 only, and every branch still builds")
	}
	if q, _ := Parse([]byte("git: full\n" + stepText)); q.Git != GitFull || q.BuildsOnTag("v1") {
		t.Errorf("git: full, no tags: %+v", q)
	}

	for bad, want := range map[string]string{
		"git: deep\n":                                                      "git:",
		"sources:\n  - repo: uq\n":                                         "path: is needed",
		"sources:\n  - repo: ../x\n    path: a\n":                          "repository's name",
		"sources:\n  - repo: uq\n    path: ../up\n":                        "folder in the workspace",
		"sources:\n  - repo: uq\n    path: /abs\n":                         "folder in the workspace",
		"sources:\n  - repo: uq\n    path: .git/hooks\n":                   "folder in the workspace",
		"sources:\n  - repo: uq\n    path: a\n    ref: v*\n":               "ref:",
		"sources:\n  - repo: uq\n    path: a\n    url: x\n":                "url",
		"sources:\n  - repo: a\n    path: d\n  - repo: b\n    path: d/e\n": "share a folder",
		"tags:\n  - \"bad tag\"\n":                                         "tags:",
	} {
		if _, err := Parse([]byte(bad + stepText)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", bad, err, want)
		}
	}
	if _, err := Parse([]byte("steps:\n  - name: t\n    image: alpine:3\n    always: maybe\n    commands:\n      - true\n")); err == nil {
		t.Error("always: maybe was accepted")
	}
}
