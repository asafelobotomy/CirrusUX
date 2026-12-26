package build

import (
	"slices"
	"strings"
)

// Starter is a first pipeline to begin from, for a repository that has none.
type Starter struct {
	// Kind is what the repository looks like: go, node, python, rust, or
	// other.
	Kind string `json:"kind"`
	File string `json:"file"`
	Text string `json:"text"`
}

// StarterFor picks a pipeline by the names of the files at the top of a
// repository. One it can't tell gets a plain example.
func StarterFor(files []string) Starter {
	has := func(names ...string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return slices.Contains(files, n) })
	}
	out := func(kind, text string) Starter { return Starter{Kind: kind, File: File, Text: text} }
	switch {
	case has("go.mod"):
		return out("go", starterGo)
	case has("Cargo.toml"):
		return out("rust", starterRust)
	case has("package.json"):
		if !has("package-lock.json", "npm-shrinkwrap.json") {
			return out("node", strings.Replace(starterNode, "npm ci", "npm install", 1))
		}
		return out("node", starterNode)
	case has("pyproject.toml", "setup.py", "requirements.txt"):
		install := "/tmp/venv/bin/pip install ."
		if !has("pyproject.toml", "setup.py") {
			install = "/tmp/venv/bin/pip install -r requirements.txt"
		}
		return out("python", strings.Replace(starterPython, "INSTALL", install, 1))
	}
	return out("other", starterOther)
}

const starterGo = `# .cirrus/build.yml
cache: true
reports:
  tests: tests.json
  coverage: cover.out
steps:
  - name: test
    image: golang:1.27
    env:
      GOCACHE: /cache/go-build
      GOPATH: /cache/go
    commands:
      - go vet ./...
      - go test -json -coverprofile=cover.out ./... > tests.json
`

const starterRust = `# .cirrus/build.yml
cache: true
steps:
  - name: test
    image: rust:1
    env:
      CARGO_HOME: /cache/cargo
      CARGO_TARGET_DIR: /cache/target
    commands:
      - cargo test --locked
`

const starterNode = `# .cirrus/build.yml
cache: true
# To see each test's result, have your test runner write JUnit XML and
# name the file here:
#reports:
#  tests: junit.xml
steps:
  - name: test
    image: node:24
    env:
      npm_config_cache: /cache/npm
    commands:
      - npm ci
      - npm test
`

const starterPython = `# .cirrus/build.yml
cache: true
reports:
  tests: junit.xml
  coverage: coverage.xml
steps:
  - name: test
    image: python:3.14
    env:
      PIP_CACHE_DIR: /cache/pip
    commands:
      - python -m venv /tmp/venv
      - INSTALL
      - /tmp/venv/bin/pip install pytest pytest-cov
      - /tmp/venv/bin/python -m pytest --junitxml=junit.xml --cov --cov-report=xml
`

const starterOther = `# .cirrus/build.yml
steps:
  - name: test
    image: debian:13
    commands:
      - make test
`
