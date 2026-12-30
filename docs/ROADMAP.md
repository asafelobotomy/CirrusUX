# CirrusUX roadmap and status

This is the one place that says where CirrusUX stands. What each release
brought is in [CHANGELOG.md](../CHANGELOG.md).

CirrusUX began as a panel for one server and is now a general self-hosting
panel for any machine, published as a public repository.

- **Any server, not one.** Everything is written for any host from the start.
- **Private setups stay private.** A server's own names, paths and wake method
  live in a profile kept out of the public repo (`deploy/profiles/`).
- **No migration from other panels.** A server is reinstalled from scratch
  with CirrusUX's own tooling, and its apps start clean from the CirrusUX app
  store (D8).
- **Nothing for older installs yet.** CirrusUX has run on test machines only.
  Until it is confirmed to run on real hardware, formats and settings change
  outright: no migrations, and no code for what an earlier release wrote. A
  test machine on an older release is installed afresh.

## 1. Status

Released, up to 0.17.0:

| Part | What | Tried how |
|---|---|---|
| Core | One machine, or a sleeping server with an always-on gateway, from config files alone ([CONFIG.md](CONFIG.md)) | Debian 13 and Ubuntu test machines, amd64 |
| Setup | `cirrusux-setup` and the first-launch wizard: base, network, backup, security, firewall, SSH, sleep, apps ([INSTALL.md](INSTALL.md), [SETUP.md](SETUP.md)) | The same |
| Apps | CirrusStore: install, change, update, go back, remove, on Podman or Docker; several containers, private images, your own images ([APPS.md](APPS.md)) | Every app of the official catalogue on a test machine; Immich itself not |
| Maintenance | App and system updates, logs, storage and archive, backups with a second place and a copy of Proton Pass ([BACKUPS.md](BACKUPS.md)) | Test machines |
| Files | A file manager ([FILES.md](FILES.md)), SFTP and FTPS | Test machines |
| Git and builds | Hosting, pull requests, releases, pipelines, copies to GitHub, AUR packages ([GIT.md](GIT.md), [BUILDS.md](BUILDS.md)) | Test machines; the real AUR not |
| Access | Accounts, network changes that undo themselves, a terminal | Test machines |
| Signing in | One account of the panel's own, for its owner ([PEOPLE.md](PEOPLE.md)). Roles for more people are written and switched off | Test machines |
| Chat and models | A model of your own or a hosted one ([CHAT.md](CHAT.md)) | Stand-in model servers |
| Connected apps | Desktop AI apps over MCP ([MCP.md](MCP.md)) | The official TypeScript and Python clients |
| Command line | `cirrusux` for Linux, macOS and Windows ([CLI.md](CLI.md)) | Linux, and Windows under Wine; a Mac not |
| Stored secrets | Every key and token is locked on the disk ([SECRETS.md](SECRETS.md)) | A test machine; a real security chip not |

Not tried anywhere yet: real hardware, and arm64.

Later, not started: `.deb` packages, passkeys (D11), a wake-on-LAN
proxy on an always-on LAN device, and an AVI re-encode queue.

## 2. Road to 1.0

| # | Step | Who |
|---|---|---|
| 1 | Install on a real server with the public tooling, and watch the idle log for 24 hours: the sleep manager is the riskiest part. The steps are in [INSTALL.md](INSTALL.md) | Maintainer |
| 2 | Confirm that install. From then on, a change that touches stored data or settings brings its own migration | Maintainer |
| 3 | Fix what step 1 finds | Anyone |
| 4 | Try arm64 | Maintainer |
| 5 | Tag 1.0.0 after about a week of quiet running | Maintainer |

### What 1.0 keeps stable

From 1.0.0, these change only in a new major version, or with a migration
that runs by itself and is noted in the changelog:

- **Settings:** the names and meanings of the env-file settings in
  [CONFIG.md](CONFIG.md) and `host.env`. A renamed setting keeps working
  under its old name for at least one minor release.
- **Split setups:** a gateway and an agent one minor version apart work
  together (`snapshot.Protocol`, and the actions list for anything newer).
- **Saved boards and settings:** migrated when their shape changes, never
  reset.
- **CirrusStore:** the definition format, envelopes, signatures and key
  format in [APPS.md](APPS.md). New fields arrive behind `minVersion`.
- **The install layout:** `/opt/cirrusux/releases`, `/opt/cirrusux/current`
  and `/etc/cirrusux`, so `upgrade` and `rollback` keep working across
  releases.

## 3. Defaults for everyone

The design rules every feature follows. The ones marked * can be changed in
the config.

- No secrets in plain text, in the browser, URLs or logs.
- Every change is confirmed, logged and has an undo where one exists.
- Archive instead of delete; deletion is a separate two-step review. Only
  downloaded images go without one: when their app is removed, or when an
  update leaves them unused.
- Pinned image versions; `:latest` is refused.
- No telemetry and no automatic updates; checks run only when asked.
- The assistant only proposes actions; a person confirms every one, and what
  it is sent is redacted.
- Low energy: nothing the panel does keeps a sleeping server awake.
- Reachable on the LAN and the tailnet only.*
- Local time zone shown with its label.*

## 4. Decisions

| # | Decision | Outcome |
|---|---|---|
| D8 | How a server moves off another panel | Full reinstall, Debian included; apps start clean; old app folders archived |
| D9 | Default container runtime for the app store | Podman with Quadlet units (no always-running daemon, containers are systemd units); Docker supported |
| D10 | Licence | AGPL-3.0-or-later: copyleft that also covers hosted use |
| D11 | Sign-in providers | Tailscale, a reverse proxy's trusted header (`CIRRUS_AUTH=tailscale\|header`), a password for the local address (`CIRRUS_LOCAL`), and the owner's own account with a password and an authenticator code. Passkeys: not started, since browsers refuse them on an IP address |
| D12 | Config format | Plain `NAME=value` env files, one per part (gateway, agent, helper): Go's standard library has no TOML reader, and systemd reads env files natively |
