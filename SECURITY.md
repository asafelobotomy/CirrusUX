# Security

CirrusUX runs with real power over a server: it starts and stops
containers, installs updates and, through a few fixed sudo rules, acts as
root. Security reports are welcome and taken seriously.

## Reporting a problem

Please don't open a public issue. Use GitHub's private reporting instead:
the repository's **Security** tab → **Report a vulnerability**. Say what
you found, how to reproduce it, and which version (`cirrusux-gateway
-version`) and setup (single or split) you saw it on.

You'll get an answer within a week. Fixes go into a new release, and the
changelog credits you unless you'd rather it didn't.

## Supported versions

Before 1.0.0, only the latest release gets fixes.

## What CirrusUX promises

These are design rules; a way around any of them is a security problem:

- Secrets never reach the browser, URLs or logs, and the router password
  never reaches the panel at all.
- Secrets are never stored unencrypted. docs/SECRETS.md says where the keys
  are, and what this can't stop: someone who is root on the running server.
- A page of another site can't act as the person signed in, or load
  anything of the panel's: requests a browser marks as cross-site are
  refused, and changes also need the panel's own header.
- The panel is reachable only from the LAN and the tailnet by default,
  and answers only on names it knows (`CIRRUS_HOSTS`), so a DNS-rebinding
  page can't reach it through a local browser.
- With the panel on its socket (`CIRRUS_SOCKET`, set up with Tailscale
  by `cirrusux-setup`), only the front end is believed about who is
  signed in: other programs on the machine reach only the agent's routes.
- The agent's token travels only over HTTPS, or to this machine or a
  Tailscale address.
- Every change is confirmed by a person; the assistant only proposes.
- The gateway reaches the server's root only through the helper's fixed
  sudoers lines, and the helper checks every argument it's given.
- Containers are reached through a filter that allows a fixed list of
  Docker API calls.
- Git runs in a sandbox that reaches one repository and nothing else of
  the gateway's, so a hostile push or import stays in its repository
  (docs/GIT.md "What a hostile repository can reach").
- Images are pinned by digest; `:latest` is refused.
- Nothing is sent anywhere without being asked, and nothing installs
  itself: no telemetry, no automatic updates. The one thing looked up
  unasked is which CirrusUX release is the latest: the gateway asks
  GitHub once a day (`CIRRUS_UPDATE_CHECK=off` stops it) and sends
  nothing but the request.
- A CirrusUX release is installed only if it is signed with the release
  key (below), whether from `install.sh` or from the panel.
- An app from CirrusStore runs only if root on the server trusts its
  source (below), and the root helper has checked its signature itself.

## Parts you switch on

Four parts give the panel more reach than the rest. Each is off until you
turn it on, and each can be left out for good:

- **Accounts** (`ACCESS=yes`, and the `CIRRUS_ACCOUNTS` sudoers rules).
  Whoever can use the panel can then add and remove SSH keys for any
  person's account, lock and unlock accounts, and remove accounts the
  panel made. It makes no new ones. Adding a key to an administrator's
  account is a way to log in as that administrator, so treat panel access
  as you would a login on the server. The helper refuses root and system
  accounts, and won't lock or remove the last administrator who can log in. To let the panel read
  accounts but not change them, delete `CIRRUS_ACCOUNTS` from the last
  line of `/etc/sudoers.d/cirrusux`.
- **Network changes** (`NETWORK_EDIT=yes`, and the `CIRRUS_NETWORK`
  rules). The panel can set the server's DNS servers and whether it takes
  DNS and subnet routes from Tailscale. Whoever sets DNS decides where
  the server's lookups go. Every change undoes itself after two minutes
  unless it is kept. Delete `CIRRUS_NETWORK` from that sudoers line to
  keep the Network page read-only.
- **Terminal** (`CIRRUS_TERMINAL=on` on the gateway). The gateway runs
  OpenSSH's own `ssh` and `sftp`, and sshd does the signing in, as for
  any other client. Both run in a sandbox on the gateway (Landlock and
  seccomp), so a session is a shell on the server and nothing on the
  gateway: `sftp`'s commands for "this machine" (`!command`, `lls`, `get`,
  `put`) can't run a program there or read or write its files, the
  panel's keys among them. Without Landlock (before Linux 5.19) `sftp`
  isn't offered. The gateway has a key of its own; an account that
  accepts it (on the Accounts page) can be logged in to by anyone who can
  use the panel, without a password, so accept it only for accounts you'd
  give those people anyway. Everything typed passes through the gateway,
  so a compromised gateway could read a session while it is open. A
  session goes on for up to 30 idle minutes after its page is closed, and
  the same person can open it again from any device they sign in on; end it
  to close it at once. Text pasted into it loses its escape codes, so it
  can't run by itself in a shell that waits for Enter, and programs can't
  read the browser's clipboard.
- **Builds** (`BUILDS=yes`). Anyone who can push to a repository with
  builds on, or start one, runs their own commands on the server, inside
  a container with no root, no capabilities and a firewalled network
  ([docs/BUILDS.md](docs/BUILDS.md)). The container is the only wall
  between that code and the server, so give push access with that in
  mind.

## CirrusStore's trust model

CirrusStore's online catalogues (the official one, and any third-party
source) are static files signed with Ed25519. The server is the source of
trust:

- **Keys live on the server.** The official public key is built into the
  binaries; third-party keys are in `/etc/cirrusux/store.d/`, written by
  `cirrusux-setup` from `host.env`. The helper refuses files there that
  root doesn't own or others can write. The panel shows each key's
  fingerprint, but it can't add, change or remove a source. It can check
  one before you trust it (the gateway fetches that catalogue once with
  the key you give, verifies it and keeps nothing); the result is a line
  for `host.env`, which root applies.
- **The helper checks again.** The gateway fetches and verifies catalogues
  only for browsing. An install or update hands the helper the exact signed
  envelope, and the helper verifies it against its own keys (signature,
  source name, expiry, serial) before the definition is even parsed. A
  compromised gateway or panel can't install an unsigned app, swap an app
  for another source's, give a built-in app's id to a third-party source, or
  bring back an older definition: the helper remembers the newest one it
  ran from each source, also after the app was removed. (On a server that
  never ran the app, an older definition that hasn't expired would pass.)
- **The signature covers the definition, not later versions.** A signed
  definition pins one image by digest. **Update** then moves the app to a
  newer version of that same image, and the version and its digest come
  from the image's registry at that moment, not from the catalogue. The
  helper holds the image's name, and lets an app go forwards only, or back
  to the one version it ran before; it can't tell a good new version from
  a bad one. Trusting an app means trusting whoever publishes its image.
- **Definitions stay limited.** A signed definition is checked like a
  built-in one: pinned by digest, no privileged mode, host networking,
  capabilities or arbitrary mounts, unknown fields refused, and every text
  and path held to one plain line, so nothing in it can add a setting to
  the file the runtime reads. Its containers can't gain privileges they
  didn't start with (with Podman and AppArmor, only while the profile
  `cirrusux-app` that setup installs is loaded), join only the usual device groups, and share a network
  only with apps of the same source. Trusting a
  source means trusting its publisher to pick sensible images; it doesn't
  give the publisher root.
- **Old files can't come back.** Every file carries a serial and an expiry.
  A serial older than one already seen is refused, and an expired catalogue
  can't be installed from until it's re-signed.
- **Offline first.** Nothing is fetched until the owner presses Check
  for new apps. Built-in apps never need the network, and installed apps keep
  the definition they were installed from.
- **The official signing key is kept offline** by the maintainers. A leaked
  or lost key is a security problem: report it as above. A release then
  replaces the built-in key, and `STORE_OFFICIAL=no` stops trusting the
  official catalogue in the meantime.

Report a way around any of these as a vulnerability.

## How releases are trusted

- **Signed away from GitHub.** Each release's `SHA256SUMS` is signed with
  the release key after the build, and `install.sh` checks that signature
  (with `ssh-keygen`) and then the bundle's checksum before unpacking
  anything. The key's public half is in `install.sh`; the private half is
  held by the maintainers in an SSH agent and never reaches GitHub or its
  build runners. A release or account changed on GitHub can't produce a
  bundle that installs.
- **The panel adds no new way in.** Upgrading from the panel runs
  `cirrusux-setup upgrade` through the root helper, with one argument: a
  release tag, checked against `vX.Y.Z` by the gateway, the agent and the
  helper. The gateway only passes on the release its last check found. The
  download, the signature check and the apply are the same code as at a
  terminal.
- **The first signed release** can't be checked by the copy of
  `install.sh` already on a machine, since that copy predates signing.
  Download `install.sh` afresh for that one upgrade if you want the check.
- A release from before signing began installs only with
  `install.sh --unsigned`, which says so.
