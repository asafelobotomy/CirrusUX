# CirrusUX

Self-hosting web panel (power state and wake, services, backups, security, assistant) with a Go backend (standard library only) and a Svelte 5 UI in `web/`.

## Commands
Full build, test, local-run and release steps are in `CONTRIBUTING.md`. For agents:
- Build the UI first (the gateway embeds `web/dist`): `make web`. A fresh clone gets a placeholder `web/dist` from `make web-stub`, which `make test` runs itself.
- Test everything CI runs: `make test`. Also `go test -race ./...` (CI), `make lint` (CI: staticcheck and deadcode, needs the network once), and `make test-host` (needs `shellcheck`, `nft`, user namespaces). The test fails on unformatted files: `gofmt -w .`.
- `make ci` runs every check: nothing runs on GitHub, so run it before a merge. `make release-local V=x.y.z` builds a release into `dist/` from the tag; `PUBLISH=1 NOTES=file` also creates the GitHub release, which is the maintainer's step, not an agent's.
- Run locally with demo data, two terminals: `make dev-gateway` (http://127.0.0.1:8064) and `make dev-agent`.
- The official CirrusStore catalogue is signed in its own repository, `asafelobotomy/cirrusstore` (`scripts/sign.sh`, with the offline key); never sign it from here.
- `scripts/sign-release.sh vX.Y.Z` signs a published release with the release key, which an SSH agent holds (CONTRIBUTING.md, Releases). A release installs nowhere until it is signed.
- `scripts/verify-release.sh vX.Y.Z` checks a release's signature and checksums as `install.sh` does; it needs no key. Never read, export or commit the release key's private half.

## Layout
- `cmd/`: `gateway`, `agent`, `helper` (root via sudo), `dockerfilter`, `idle`, `cirrusstore`, `cirrusux` (the command line tool, docs/CLI.md; standard library only, and it must build for macOS and Windows). `internal/`: the Go packages (`gateway`, `agent`, `helperapi`, `catalogue` with `apps/*.json`, `store`, `assistant`, `idle`, `githost` (Git hosting, docs/GIT.md; every failure has a code in `codes.go` and `codes.json`, and `UPDATE_DOCS=1 go test ./internal/githost -run TestCodesDoc` rewrites docs/GIT-ERRORS.md; git only ever runs through `Host.exec…`, in the sandbox of `sandbox.go`, and a command that needs another folder or the network says so with `execBox`), `confine` (that sandbox: Landlock and seccomp), `build` (builds, docs/BUILDS.md), `mcp` (the protocol for connected apps, docs/MCP.md), ...).
- `web/`: Svelte UI (`src`, `tests`, `icons`; `web/embed.go` embeds `dist`). `deploy/`: `server`, `gateway`, `host` (`cirrusux-setup` and tests), `dev` (demo snapshot), `profiles` (git-ignored except `example`). `docs/`: INSTALL, CONFIG, PEOPLE, FILES, CHAT, APPS, GIT, GIT-ERRORS, ROADMAP (the status table).

## Conventions
- **No real install yet, so no backward compatibility.** Until the maintainer confirms CirrusUX runs on real hardware, write no migrations, no readers or fallbacks for older formats, settings or releases, and no upgrade steps for servers already set up. Change a format outright and remove what the old one needed. Exceptions that aren't about old installs: `upgrade` and `rollback`, the protocol and actions check between a gateway and an agent (`internal/gateway/compat.go`), and other people's software (older Tailscale, runit, MCP revisions).
- Go uses only the standard library: no new Go modules. New npm packages need a good reason and an exact pinned version.
- No source file over 400 lines, comments and blanks included (`scripts/check-file-length.sh`); split by what the parts do.
- Catalogue images are pinned by tag and digest, never `:latest`. A new field in an app definition goes through the checks in `internal/catalogue/text.go` (one plain line, plain paths) and into `text_test.go`'s full definition.
- No secrets and no personal details (real addresses, MACs, host names) in the repo; use `homeserver`, `192.0.2.x`, `aa:bb:cc:dd:ee:ff`.
- Anything that changes the server is confirmed by a person, logged, and undoable where possible. Nothing runs by itself that phones out, with five exceptions: the gateway asks GitHub once a day which CirrusUX release is the latest (`CIRRUS_UPDATE_CHECK=off` stops it; installing a release is still a confirmed action), and it copies a repository to GitHub, and publishes the releases its pipelines ask for there, once a person has set that copying up for it, which is itself confirmed and logged (docs/GIT.md, docs/BUILDS.md); it posts notices of what went wrong to an address a person saved, once they have confirmed it (docs/NOTICES.md); the server sends its encrypted backups to a second place a person chose and confirmed; and it reads Proton Pass, with Proton's own tool, once a person has signed it in and chosen the vaults, or given it a token (both docs/BACKUPS.md).
- The one exception to being confirmed by a person each time is a connected app (MCP, docs/MCP.md) the owner gave full access: its tools act at once, logged with its name. Don't offer it accounts, SSH keys, network settings, CirrusUX's own upgrades or deleting backups as tools.
- The command line tool asks before each change too, but its person can answer beforehand with `--yes`, so scripts work. What can't be undone needs the name in `--confirm` besides. A new route is closed to it until it has a line in `cliNeeds`, and a new action needs one in `actionAbouts`; tests check both. Keep who signs in, and any kind of key, `cliNever`.
- Anything secret that is stored (a token, key or password) goes through `internal/seal`, never into a file as it is, and never into a temporary file outside `/run`; what only has to be recognised is kept as a hash. A new store on the gateway uses `readSealed` and `writeSealed`, root's side uses `rootBox`. Say so in docs/SECRETS.md's table.
- A key a person types for one action (a backup's age key, a bucket's secret) goes in the action's `secret`, never in `args`: args are logged and shown. The helper gets it in a request file in /run, never on a command line.
- Plain English in UI and docs, short: `docs/WORDING.md` has the limits, the word list and when to use a tip (`Info`). Add tests for new behaviour, especially root-run code. AGPL-3.0-or-later.
- Versions: `VERSION` is the source. Bump with `make bump V=x.y.z` (writes `VERSION`, `web/package.json`, and a dated CHANGELOG section from `[Unreleased]`); it does not commit or tag. Then commit, tag and push as in CONTRIBUTING.md. Record changes under `## [Unreleased]` in `CHANGELOG.md`.

- A new `/api/` route or action needs a line in `internal/gateway/may.go` saying who may use it (a test checks); without one it is for owners only.

## Gotchas
- `bin/`, `web/dist/`, `web/node_modules/`, `.dev-data/` and `.claude/` are git-ignored. CI uses Go from `go.mod` and Node 26.
- `make test-host` runs host modules in a private user namespace, never as real root.
