# CirrusUX

A self-hosting web panel: power state and wake, services, backups, security,
an app store, a file manager, SSH accounts, file transfer, network settings, a
terminal in the browser, Git hosting with builds, and an assistant. It runs on the server itself, or beside a server that
sleeps to save power, answering from the last report while it does.

To install, on a server with Debian 13 (recommended) or Ubuntu 24.04 or 26.04 (setup can install Tailscale and log it in for you; without it, the panel opens straight from your local network with a password of its own):

```bash
curl -fsSLO https://github.com/asafelobotomy/CirrusUX/releases/latest/download/install.sh
less install.sh       # read it first
sudo bash install.sh  # checks the release, then asks a few questions
```

- `docs/INSTALL.md` — installing, in either setup (start here)
- `docs/SECRETS.md` — how stored keys and tokens are encrypted, and the limits
- `docs/SETUP.md` — the setup in the panel, and what it may change
- `docs/CONFIG.md` — every setting and module
- `docs/APPS.md` — writing and publishing apps for CirrusStore
- `docs/PEOPLE.md` — your account for the panel and how you sign in
- `docs/FILES.md` — the file manager and what it may touch
- `docs/MCP.md` — letting the AI app on your own computer use the server
- `docs/CLI.md` — using the server from a terminal or a script
- `docs/CHAT.md` — the chat, and setting up a model of your own or a hosted one
- `docs/GIT.md` — Git hosting in the gateway
- `docs/BUILDS.md` — building and testing those repositories on the server
- `docs/ROADMAP.md` — the status of every phase and what comes next
- `docs/history/` — the original design, how phases 4–6 were built, the Git hosting design and plan, and the November 2026 audit
- `CONTRIBUTING.md` — building, testing, house rules and the release steps
- `web/` — the UI (Svelte 5); runs on sample data when no gateway answers
- `cmd/gateway` — serves the UI, caches reports, wakes a sleeping server, runs the assistant, hosts Git
- `cmd/agent` — on the server: collects a snapshot and pushes it (no listening port)
- `cmd/helper` — on the server, root via sudo: fixed reads plus a few fixed actions, paths from its own config
- `cmd/dockerfilter` — on the server, root: Docker API on a unix socket, reads plus start/stop/restart only
- `cmd/idle` — on the server: the sleep manager that decides when the machine may sleep
- `cmd/cirrusstore` — for publishers: signs a CirrusStore catalogue (`keygen`, `sign`, `index`, `verify`)
- `deploy/server`, `deploy/gateway` — systemd units, sudoers rules, example config
- `internal/catalogue` — the built-in CirrusStore catalogue (`apps/*.json`) and its compose/Quadlet renderers
- `internal/store` — CirrusStore's signed online catalogues: keys, sources, envelopes and their checks
- `internal/idle` — the sleep manager's checks and decisions
- `internal/githost` — Git repositories, smart HTTP and access tokens
- `internal/build` — builds of those repositories: the pipeline file, and the locked-down container each step runs in
- `internal/people` — the panel's own accounts: roles, permissions, sign-in rules
- `internal/files` — the file manager's work and its limits, run by the helper
- `internal/access` — the Accounts and File transfer pages: login accounts, SSH keys and sshd's settings, as read on the server
- `internal/offsite`, `internal/restore` — copies of the backups in a second place, and opening a backup again with the owner's key
- `deploy/host` — `cirrusux-setup`: re-runnable host modules (apps, backup, base, cirrusux, features, firewall, ftps, network, security, sleep, ssh, store) with a check mode
- `deploy/profiles` — your own server's settings; only an example is tracked
- `deploy/dev` — the demo snapshot for local runs
- `scripts/bump-version.sh` — used by `make bump`
- `scripts/make-icons.sh` — renders the app icons in `web/public` from `web/icons/*.svg`

## Develop

Building, testing, running locally with demo data, and making a release are
in [CONTRIBUTING.md](CONTRIBUTING.md). The short version:

```bash
make web && make test
```

`VERSION` holds the version number; releases follow semantic versioning and
are described in `CHANGELOG.md`. The gateway logs its version, `/api/me`
reports it, the agent puts its own in every snapshot, and Settings → About
shows all three with a warning when they differ.

## Licence

CirrusUX is free software under the GNU Affero General Public License,
version 3 or (at your option) any later version; see `LICENSE`. If you run a
changed version for other people over a network, the AGPL asks you to offer
them its source code.
