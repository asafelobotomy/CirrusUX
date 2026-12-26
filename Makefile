# CirrusUX. Go uses only the standard library; the UI is built first
# because the gateway embeds it.

GO      ?= go
BIN     := bin
# VERSION is the single source of the version number (see `make bump`).
VERSION := $(shell cat VERSION)
# A CirrusUX build has no .git folder; it gives the commit as CIRRUS_COMMIT.
COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || printf '%.7s\n' "$${CIRRUS_COMMIT:-unknown}")
STAMP   := -X cirrusux/internal/version.Version=$(VERSION) -X cirrusux/internal/version.Commit=$(COMMIT)
LDFLAGS := -s -w $(STAMP)

# Development only: a fixed token for the local gateway and agent.
DEV_TOKEN := dev-only-token-not-a-secret-0123456789

.PHONY: all web web-stub build build-go test test-go test-web lint ci release-local test-host dev-gateway dev-agent store-site bump clean

all: build

web:
	cd web && npm ci && npm run build

# go vet/test/run need web/dist, which the gateway embeds. Without a UI build
# (a fresh clone) they get a placeholder page; `make web` replaces it.
web-stub:
	@test -f web/dist/index.html || { mkdir -p web/dist && printf '<!doctype html><title>CirrusUX</title><p>UI not built: run <code>make web</code>.</p>\n' > web/dist/index.html; }

# name:package of each binary. build-go builds Go only, for when the UI is
# already built (CI); build does both.
define newline


endef
BINARIES := cirrusux-gateway:gateway cirrusux-agent:agent cirrusux-helper:helper \
	cirrusux-dockerfilter:dockerfilter cirrusux-idle:idle cirrusstore:cirrusstore

build: web build-go

build-go:
	mkdir -p $(BIN)
	$(foreach b,$(BINARIES),CGO_ENABLED=0 $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN)/$(word 1,$(subst :, ,$(b))) ./cmd/$(word 2,$(subst :, ,$(b)))$(newline))

# test is both halves; each also runs alone, as a step of .cirrus/build.yml
# does in an image that has only Go or only Node.
test: test-go test-web

test-go: web-stub
	scripts/check-file-length.sh
	test -z "$$(gofmt -l .)" || { gofmt -l .; echo "run gofmt -w ."; exit 1; }
	$(GO) vet ./...
	$(GO) test ./...

test-web:
	cd web && npm run check && npm test

# Deeper checks than vet: staticcheck (staticcheck.conf), and deadcode for
# functions nothing reaches, tests included. Both are fetched at a pinned
# version, so this needs the network the first time; CI runs it.
STATICCHECK ?= honnef.co/go/tools/cmd/staticcheck@v0.8.2
DEADCODE    ?= golang.org/x/tools/cmd/deadcode@v0.54.0
lint: web-stub
	$(GO) run $(STATICCHECK) ./...
	scripts/check-deadcode.sh $(GO) $(DEADCODE)

# Everything .github/workflows/test.yml runs, in its order, for when CI
# can't: the UI build, tests, lint, the race detector, known
# vulnerabilities, the host scripts and a build. It needs the network (npm,
# the pinned tools) and what test-host needs.
GOVULNCHECK ?= golang.org/x/vuln/cmd/govulncheck@v1.9.0
ci: web test lint
	$(GO) test -race ./...
	$(GO) run $(GOVULNCHECK) ./...
	cd web && npm audit --omit=dev --audit-level=high
	$(MAKE) test-host
	$(MAKE) build-go
	@echo "ci: everything passed"

# Builds a release here when the release workflow can't (see the script).
# make release-local V=x.y.z            builds into dist/, publishes nothing
# make release-local V=x.y.z PUBLISH=1  also creates the GitHub release
release-local:
	@test -n "$(V)" || { echo "usage: make release-local V=x.y.z [PUBLISH=1]"; exit 1; }
	scripts/release-local.sh v$(V) $(if $(PUBLISH),--publish)

# The host setup scripts: shellcheck, then each module in a private user
# namespace (never as real root). The firewall test needs nft.
test-host:
	deploy/host/tests/run.sh

# Local run without a server or Tailscale: the gateway in dev mode and an
# agent pushing the recorded demo snapshot. Open http://127.0.0.1:8064
# (run `make web` first for the real UI).
# SETUP=single runs the single setup instead.
SETUP ?= split

dev-gateway: web-stub
	CIRRUS_DEV=1 CIRRUS_DATA_DIR=.dev-data CIRRUS_AGENT_TOKEN=$(DEV_TOKEN) CIRRUS_SETUP=$(SETUP) \
	CIRRUS_SERVER_NAME=homeserver $(GO) run -ldflags '$(STAMP)' ./cmd/gateway

dev-agent:
	CIRRUS_AGENT_TOKEN=$(DEV_TOKEN) $(GO) run -ldflags '$(STAMP)' ./cmd/agent -gateway http://127.0.0.1:8064/agent/snapshot -demo deploy/dev/demo-snapshot.json -interval 1m

# The official CirrusStore catalogue from the built-in apps, signed with the
# offline key: make store-site KEY=/media/offline/cirrusstore.key [OUT=site]
OUT ?= site
store-site:
	@test -n "$(KEY)" || { echo "usage: make store-site KEY=cirrusstore.key [OUT=site]"; exit 2; }
	$(GO) run ./cmd/cirrusstore sign -key $(KEY) -dir $(OUT) internal/catalogue/apps/*.json
	$(GO) run ./cmd/cirrusstore index -key $(KEY) -dir $(OUT)

# make bump V=0.2.0 — writes the version everywhere; doesn't commit or tag.
bump:
	@test -n "$(V)" || { echo "usage: make bump V=x.y.z"; exit 2; }
	scripts/bump-version.sh $(V)

clean:
	rm -rf $(BIN) .dev-data web/dist
