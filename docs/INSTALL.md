# Installing CirrusUX

CirrusUX has four parts: the **gateway** (serves the panel), the **agent**
(reports on the server and runs confirmed actions), the **helper** (root
reads and actions, through one sudoers rule per command line) and the
**Docker filter** (lets the agent see containers and start, stop or restart
them, nothing more).

## Pick a setup

- **single:** everything runs on the server, which stays on. The simplest.
- **split:** the server sleeps when nobody uses it, and the gateway runs on
  a small always-on machine beside it (a Raspberry Pi, a NAS, a router that
  runs Linux). The panel answers from the server's last report while it
  sleeps, and can wake it.

The agent never listens on a port: it pushes reports to the gateway and
fetches actions over its own outbound connection.

## Before you start

- **The server:** Debian 13 (recommended), or Ubuntu 24.04 or 26.04 LTS,
  with systemd. Newer releases are allowed too. Older ones don't work: apps
  need Podman 4.4 or newer, and Debian 12 and Ubuntu 22.04 have older ones.
  A gateway on its own machine needs the same. Setup stops at the start on
  any other system and changes nothing but the unpacked release in
  `/opt/cirrusux`. `cirrusux-setup init --any-system` goes on anyway,
  without support. A machine that is already set up keeps working and gets
  a warning.
- **Split setup:** an always-on Linux machine for the gateway, on the same
  LAN as the server if it should wake it with a magic packet, and
  Wake-on-LAN switched on in the server's BIOS.
- **Sign-in:** any of [Tailscale](https://tailscale.com) (setup installs it
  and shows you the login link; an account is free), a reverse proxy that signs people in (Authelia, Authentik,
  oauth2-proxy), or the panel's own local address: HTTPS on your local
  network with a password of its own, no Tailscale needed. The panel is
  never opened to the internet.
- **Only to build it from source:** Go (the version in `go.mod`), Node.js
  26 and make, on any machine. The binaries are static, so build once and copy them over;
  for another kind of CPU, e.g. a Raspberry Pi gateway, build with
  `GOARCH=arm64 make build`.

## Quick install

On each machine (the server, and in a split setup the gateway machine too):

```bash
curl -fsSL https://asafelobotomy.github.io/cirrusux/install | sudo bash
```

No curl? Use `wget -qO-` instead of `curl -fsSL`. No sudo, as on a Debian
installed with a root password? Log in as root (`su -`) and leave `sudo` out.

To read the installer before it runs as root:

```bash
curl -fsSLO https://github.com/asafelobotomy/cirrusux/raw/main/install.sh
less install.sh
sudo bash install.sh
```

It picks the release for this CPU (amd64 or arm64) and checks it against the
release's `SHA256SUMS`. It unpacks the release to
`/opt/cirrusux/releases/vX.Y.Z`, which belongs to root, and points
`/opt/cirrusux/current` at it. Then it starts `cirrusux-setup init`, which
asks a few questions, most with an answer already filled in from the
machine: the time zone, your Tailscale login, the wired network card. It
writes `/etc/cirrusux/host.env`, shows what it would change, and applies it
once you agree. Two answers act at once, because the next questions need
them: yes to Tailscale, and `new` for a backup key.

1. **Which setup:** `1` for single. For split, `3` on the gateway machine
   first, then `2` on the server.
2. **Tailscale:** yes installs it from Tailscale's own package repository
   and shows a link. Open it on any device and sign in, or make an account;
   setup carries on once the machine has joined. Skip it to use only your
   local network or a reverse proxy.
3. **Your login, and where it works from:** your tailnet, your local network
   with a password of its own, or both.
4. **Apps, media folder, fail2ban and the virus scan.**
5. **Backups:** `new` makes an encryption key and shows its private half
   once. Save it in your password manager, away from this machine: backups
   can't be opened without it, and setup keeps no copy. Or paste a public
   key you made elsewhere (`age-keygen`), so the private half never touches
   the server.
6. **Optional pages:** Git hosting, builds, the terminal, accounts, the
   file manager and network changes, all off unless you name them.

After applying, setup finishes the rest:

- If your tailnet doesn't allow HTTPS certificates yet, it shows a link that
  switches them on, and waits.
- It asks for the home network password, which opens the panel's local
  address.
- In a split setup, the gateway prints a join code, and the server asks for
  it. The code holds the token the two share, so don't post it anywhere. The
  server reports its MAC address, so the gateway can wake it with nothing
  more to copy over.
- It offers the firewall. Open the panel or a new SSH session from another
  device before you say it works: anything but yes, or two minutes without
  an answer, puts everything back.

Then open the panel. The first time, a short setup there asks the rest:
people, when the server sleeps and backs up, the optional pages and a first
app (docs/SETUP.md).

Each part can be run later on its own: `sudo cirrusux-setup tailscale`,
`panel-passwd`, `pair`, `join`, or `apply` after a change to `host.env`.

What setup can't do for you: switch on Wake-on-LAN in the server's BIOS, and
switch off [key expiry](https://login.tailscale.com/admin/machines) for the
machine in Tailscale, which otherwise logs it out after some months.

No internet on the machine? Download the `.tar.gz` for its CPU,
`SHA256SUMS`, `SHA256SUMS.sig` and `install.sh` from the release page into one
folder, then run `sudo bash install.sh --from that-folder` there. Setup still
gets the system packages it needs with apt, so apt needs a source the machine
can reach.

Releases are built on the maintainer's machine, and their signature is what
vouches for them.

The rest of this guide has every module, every setting, and the manual
steps.

## From source

Build it yourself to run an unreleased version, or for a CPU there's no
release for:

```bash
git clone https://github.com/asafelobotomy/CirrusUX.git
cd CirrusUX
make build        # bin/cirrusux-{gateway,agent,helper,dockerfilter,idle}
```

`make build` also produces `cirrusstore`, which is for catalogue publishers
only; you don't need to install it. `scripts/bundle.sh VERSION ARCH OUT`
makes the same bundle a release has.

Copy the whole folder (or at least `bin/` and `deploy/`) to each machine,
at a root-owned path such as `/opt/cirrusux`. Then run
`sudo deploy/host/cirrusux-setup init`, or write `host.env` yourself as
below.

## host.env by hand: the single setup

What `init` does, step by step. On the server, in the CirrusUX folder:

```bash
sudo install -D -m 644 deploy/host/host.env.example /etc/cirrusux/host.env
sudo nano /etc/cirrusux/host.env
```

Set at least:

```sh
HOST_MODULES="base cirrusux network backup security disks apps store"
HOST_TZ=Europe/London                 # your time zone
CIRRUS_ROLE=single
CIRRUS_ALLOWED_USERS=you@example.com  # your Tailscale login
BACKUP_AGE_RECIPIENT=age1...          # see "backup" below, or leave the module out
```

Then look before you leap, and apply:

```bash
sudo deploy/host/cirrusux-setup check   # what it would change, nothing more
sudo deploy/host/cirrusux-setup apply
```

Publish the panel on your tailnet: set `CIRRUS_TAILSCALE_SERVE=yes` in
`host.env` before you apply, or run it yourself (see "Sign-in" below for a
reverse proxy):

```bash
sudo tailscale serve --bg --https=443 http://127.0.0.1:8064
```

Open `https://<server>.<tailnet>.ts.net/` from a device on your tailnet.
When everything works, add `firewall` to `HOST_MODULES` and apply again
(see "The firewall" below), from a session that will still be allowed in.

## host.env by hand: the split setup

**On the server,** in `/etc/cirrusux/host.env`:

```sh
HOST_MODULES="base cirrusux network backup security apps store sleep"
CIRRUS_ROLE=server
NET_WOL_IFACE=enp1s0                  # the wired card; `ip link` lists them
```

**On the gateway machine,** in its own `/etc/cirrusux/host.env`:

```sh
HOST_MODULES="base cirrusux"
CIRRUS_ROLE=gateway
CIRRUS_SERVER_NAME=homeserver         # the server's Tailscale name
CIRRUS_ALLOWED_USERS=you@example.com
```

Run `sudo deploy/host/cirrusux-setup check`, then `apply`, on both. The two
sides need a shared token, so their services wait for it.
`cirrusux-setup pair` and `join` (see "Quick install") handle it for you. By
hand, make one:

```bash
head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n'; echo
```

Put it in `CIRRUS_AGENT_TOKEN` in both `/etc/cirrusux/agent.env` (server)
and `/etc/cirrusux/gateway.env` (gateway). Then:

- in **agent.env**, set `CIRRUS_GATEWAY_URL` to
  `https://<gateway>.<tailnet>.ts.net/agent/snapshot`;
- in **gateway.env**, set `CIRRUS_WAKE=wol` (or another wake driver,
  below). The gateway wakes the server at the MAC address the agent
  reports; set `CIRRUS_WAKE_MAC` only to use another.

Publish the gateway with `sudo tailscale serve --bg --https=443
http://127.0.0.1:8064` on the gateway machine, and run `apply` again on
both: the services start once no `<…>` placeholder is left. Open
`https://<gateway>.<tailnet>.ts.net/`.

### A gateway machine without systemd (runit)

The gateway also runs on a Debian machine without systemd, under
[runit](http://smarden.org/runit/): for one, a container whose PID 1 is
`tini` running `runsvdir -P /etc/service`. Install `runit` (and `sudo`, for
the router check), then use `cirrusux-setup` as above with
`HOST_MODULES="base cirrusux"` and `CIRRUS_ROLE=gateway`. Setup notices
there's no systemd (or set `CIRRUS_INIT=runit`) and:

- installs the service in `/etc/sv/cirrusux-gateway` (`run` and `log/run`)
  and links it into `/etc/service` once `gateway.env` is filled in; the
  gateway runs as `cirrusux`, reads `gateway.env` itself (`-env`), and logs
  to `/var/log/cirrusux-gateway/current` through svlogd;
- sets the time zone through `/etc/localtime` and `/etc/timezone`;
- never starts, restarts or duplicates `tailscaled`: the machine's own
  Tailscale carries `tailscale serve`;
- refuses the other roles and modules, which need systemd's timers,
  sockets and sleep hooks.

Undo: `sudo rm /etc/service/cirrusux-gateway` stops it (runsvdir notices),
then remove `/etc/sv/cirrusux-gateway`.

Tailscale in userspace mode (`tailscaled --tun=userspace-networking`) works
too: `tailscale serve --bg --https=443 http://127.0.0.1:8064` proxies inside
tailscaled itself, so it needs no tun device. If that machine reaches the
server's router only through a proxy (Tailscale's own
`--socks5-server=localhost:1055`, or a wireproxy tunnel), set
`ROUTER_PROXY` for the router check and wake (below).

## What cirrusux-setup does

`deploy/host/cirrusux-setup` changes only what differs from your settings,
one module at a time, and can be re-run whenever you change `host.env`.
After the first run it's also on the PATH, as `sudo cirrusux-setup`.

Every change goes to `/var/lib/cirrusux/setup.log` with its undo (read it
with `sudo`; its times are UTC), and replaced
files keep a dated `.bak-` copy; programs keep just the version before the
last update, in `/var/lib/cirrusux/previous/`. Config files are created once (with a shared
token in the single setup) and then left to you; services start once nothing
in them is still a placeholder. `cirrusux-setup list` shows the modules.

The modules:

- **base:** the `cirrusux` user, the time zone, and apt's automatic
  upgrades off (updates run when you ask, from the panel).
- **cirrusux:** the binaries, units, sudoers rule and config files.
- **network:** Wake-on-LAN that survives reboots, and a check that
  Tailscale starts at boot and is logged in.
- **features:** the optional pages named in `CIRRUS_FEATURES`: `git`,
  `builds`, `terminal`, `accounts`, `files`, `network`.
- **backup:** age-encrypted system backups on a timer that wakes a sleeping
  server. `init` can make the key pair for you; or make it on another
  machine (`age-keygen -o key.txt`) and put only the public key (`age1…`) in `BACKUP_AGE_RECIPIENT`: the
  server can write backups but never read them. Keep the private key safe
  and off the server, or the backups can't be restored.
- **security:** fail2ban for SSH, and a weekly virus scan.
- **apps:** CirrusStore, the app store: Podman (or Docker), the apps' folders and user,
  and, with Podman, the Docker filter pointed at Podman's API socket.
  `/srv/media` is made for you; name others in `APPS_MEDIA_ROOTS`. A
  folder an app asks for inside them is made when it's missing. One that is
  there must be open to the apps' user: `sudo chown cirrusux-apps:
  /srv/media/sync`, or set `APPS_MEDIA_UID` and `APPS_MEDIA_GID` to the
  media's owner before the first apply. The accounts in `APPS_MEDIA_USERS`
  may add files to `/srv/media`, over SFTP for one; `init` names the
  account that ran it. For another disk for apps' data, see `APPS_PLACES`.
- **sleep** (split setup, server only): CirrusUX's own sleep manager, with
  optional fixes after each resume and devices kept from waking it.
- **firewall:** below.
- **ssh** (opt-in): who may log in over SSH, and from where. Like the
  firewall, a change rolls back unless you run `sudo cirrusux-setup
  ssh-confirm`, and setup refuses one that would shut out your own session.
  Password logins are left as they are.
- **ftps** (opt-in): pure-ftpd with TLS required and one virtual user kept
  inside `FTPS_HOME`. Set its password with `sudo cirrusux-setup
  ftps-passwd`, which asks for it; it's never written to a file of ours.

Each module switches its page on in the panel by itself. Every setting is
in `CONFIG.md`.

### The firewall

The **firewall** module (`init` offers it at the end; or add it to
`HOST_MODULES` when ready, with your network in `FIREWALL_ALLOW`) writes an
nftables table of its own: LAN and tailnet only, with containers closed to
everything else, both their published ports and their own addresses (such as
10.88.0.5, which a device beside the server could otherwise reach by routing
through it). Containers are known by the names Podman and Docker give their
networks' interfaces (`podman*`, `docker*`, `br-*`), so don't give the
server's own network interface such a name, or a container network another
one. A new ruleset rolls back after two minutes
unless you run `sudo cirrusux-setup firewall-confirm`, and setup refuses a
ruleset that would cut off the SSH session running it.

## By hand

The steps below do what the `cirrusux` module does, for a system where
`cirrusux-setup` doesn't fit. Every step has its undo.

### The server

| Step | Command | Undo |
|---|---|---|
| User | `sudo useradd --system --no-create-home --shell /usr/sbin/nologin cirrusux` | `sudo userdel cirrusux` |
| Binaries | `sudo install -m 755 cirrusux-agent /usr/local/bin/` and `sudo install -m 755 cirrusux-helper cirrusux-dockerfilter /usr/local/sbin/` | `sudo rm` the three files |
| Config folder | `sudo install -d -m 750 -o root -g cirrusux /etc/cirrusux` | `sudo rm -r /etc/cirrusux` |
| Helper config | from `helper.env.example`: `sudo install -m 644 -o root -g root helper.env /etc/cirrusux/` | `sudo rm /etc/cirrusux/helper.env` |
| Agent config | from `agent.env.example`, mode 600, owner cirrusux | `sudo rm /etc/cirrusux/agent.env` |
| sudoers | `sudo install -m 440 sudoers-cirrusux /etc/sudoers.d/cirrusux && sudo visudo -c` | `sudo rm /etc/sudoers.d/cirrusux` |
| Units | copy the three unit files from `deploy/server/` to `/etc/systemd/system/`, `sudo systemctl daemon-reload` | `sudo rm` them, daemon-reload |
| Keys | `root` and `agent`, as under [The keys](#the-keys) | as there |
| Start | `sudo systemctl enable --now cirrusux-dockerfilter.socket cirrusux-agent.service` | `sudo systemctl disable --now …` |

Check: `sudo -u cirrusux cirrusux-agent -once | head -40` prints a snapshot.
`features` lists the modules from `helper.env`, and `errors` should be empty.

The sudoers file has four parts: `CIRRUS_READ`, `CIRRUS_ACT`,
`CIRRUS_ACCOUNTS` (SSH keys, locking, creating and removing accounts, with
`ACCESS=yes`) and `CIRRUS_NETWORK` (DNS and Tailscale settings, with
`NETWORK_EDIT=yes`). Leave the others off its last line to keep the panel
read-only, or only `CIRRUS_ACCOUNTS` or `CIRRUS_NETWORK` to keep those
read-only.

### The gateway

On the server itself (single) or the always-on machine (split).

| Step | Command | Undo |
|---|---|---|
| User | as above, if this is another machine | `sudo userdel cirrusux` |
| Binary | `sudo install -m 755 cirrusux-gateway /usr/local/bin/` | `sudo rm /usr/local/bin/cirrusux-gateway` |
| Command line tool, if you want it | `sudo install -m 755 cirrusux /usr/local/bin/` ([CLI.md](CLI.md)) | `sudo rm /usr/local/bin/cirrusux` |
| Config | from `gateway.env.example`, mode 600, owner cirrusux | `sudo rm /etc/cirrusux/gateway.env` |
| Helper, if this is another machine | `sudo install -m 755 cirrusux-helper /usr/local/sbin/` | `sudo rm /usr/local/sbin/cirrusux-helper` |
| Keys | `gateway`, as under [The keys](#the-keys) | as there |
| Unit | copy `deploy/gateway/cirrusux-gateway.service`, daemon-reload, `sudo systemctl enable --now cirrusux-gateway` | disable, remove, daemon-reload |

### The keys

They encrypt the secrets CirrusUX stores ([SECRETS.md](SECRETS.md)). Without
one, the gateway saves no new secret, and an app with a password of its own
can't be installed. For each part you need (`root`, `gateway`, `agent`):

1. `sudo cirrusux-helper keys make gateway`
2. `sudo cirrusux-helper keys where gateway` prints the key's file.
3. For `gateway` and `agent`, hand it to the service with
   `sudo systemctl edit cirrusux-gateway`, naming that file:

   ```
   [Service]
   LoadCredentialEncrypted=cirrusux-gateway-key:/var/lib/cirrusux-keys/gateway.cred
   ```

   If the file ends in `.key`, use these two lines instead:

   ```
   [Service]
   StandardInput=file:/var/lib/cirrusux-keys/gateway.key
   Environment=CIRRUS_KEY_FD=0
   ```
4. `sudo cirrusux-helper keys lock gateway /etc/cirrusux/gateway.env`
   encrypts the secrets in its settings (`agent` and `agent.env` for the
   agent), then restart the service.

Undo: `sudo cirrusux-helper keys unlock gateway /etc/cirrusux/gateway.env`,
`sudo systemctl revert cirrusux-gateway`. Keep the key as long as anything
is encrypted with it.

## Sign-in

Put a front end before the gateway, which signs people in, or use the
gateway's own local address (below):

- **Tailscale** (`CIRRUS_AUTH=tailscale`): with `CIRRUS_TAILSCALE_SERVE=yes`,
  setup does this for you, and `sudo cirrusux-setup tailscale` does it all,
  installing Tailscale and logging in included. By hand, set
  `CIRRUS_SOCKET=/run/cirrusux-gateway/gateway.sock` in `gateway.env`,
  restart the gateway, and run
  `sudo tailscale serve --bg --https=443 unix:/run/cirrusux-gateway/gateway.sock`;
  then open `https://<machine>.<tailnet>.ts.net/`. A Tailscale too old to
  serve a socket says so: use `http://127.0.0.1:8064` instead, and know
  that any program on the machine could then pose as a signed-in person.
- **A reverse proxy with sign-in** (`CIRRUS_AUTH=header`): Authelia,
  Authentik or oauth2-proxy in front, passing the user in
  `CIRRUS_AUTH_HEADER`. Point it at the socket (`CIRRUS_SOCKET`, with
  `CIRRUS_SOCKET_GROUP` set to the proxy's group): Caddy
  `reverse_proxy unix//run/cirrusux-gateway/gateway.sock`, nginx
  `proxy_pass http://unix:/run/cirrusux-gateway/gateway.sock:;`. Have it set
  `X-Forwarded-Host` itself, replacing any the visitor sent (Caddy does;
  nginx needs `proxy_set_header X-Forwarded-Host $host;`): the gateway
  believes that header from the socket, and it is how a page from another
  site that only points a name at your server is turned away. List the
  proxy's name in `CIRRUS_HOSTS`. A proxy that can only reach TCP can use
  127.0.0.1:8064 without `CIRRUS_SOCKET`.

The login in `CIRRUS_ALLOWED_USERS` is the owner's, and the panel is for
that one person ([PEOPLE.md](PEOPLE.md)). Anyone else gets 403.

Over HTTPS with a certificate the browser trusts (Tailscale's, your
proxy's), the browser offers to install CirrusUX as an app, and the panel
then opens without a connection, showing what it last saw.

### Without Tailscale: the local address

The gateway can serve the panel itself on your local network, over HTTPS
and behind a password of its own, so nothing has to be in front of it.
It works beside Tailscale or a proxy, or on its own.

1. In `/etc/cirrusux/host.env`, set `CIRRUS_LOCAL=yes` (and
   `CIRRUS_LOCAL_PORT` for a port other than 8443), then
   `sudo cirrusux-setup apply cirrusux`. That adds
   `CIRRUS_LOCAL_LISTEN=:8443` to `gateway.env` and restarts the gateway.
   By hand, add that line yourself. A new gateway.env needs no
   `CIRRUS_ALLOWED_USERS` then.
2. Run `sudo cirrusux-setup panel-passwd` and choose the home network
   password, of at least 12 characters. It prints the address, e.g.
   `https://192.0.2.10:8443/`.
3. Open it. The certificate is self-signed, so the browser warns once on
   each device: accept it only if the SHA-256 fingerprint it shows is the
   one `panel-passwd` printed (the gateway's log has it too, as
   `certificate-sha256`).

On the self-signed certificate, Chrome and Edge don't offer to install the
panel as an app, and it doesn't open without a connection; Firefox keeps
the offline copy once you have accepted the certificate. For both
everywhere, use Tailscale or a certificate of your own (below).

How it is kept safe:

- Only private addresses may connect (10/8, 172.16/12, 192.168/16,
  100.64/10, link-local, IPv6 ULA, loopback); others get 403. Set
  `CIRRUS_LOCAL_ALLOW` to narrow it, e.g. to your own LAN. The firewall
  module lets in what `FIREWALL_ALLOW` lists, so list your LAN there.
- Nothing on this address believes an identity header, and the agent's
  routes aren't on it.
- The home network password is kept only as a PBKDF2-SHA256 hash, in
  `/var/lib/cirrusux-gateway/local-password`. After 5 wrong passwords a
  device waits, from 30 seconds up to 15 minutes. A new password signs
  everyone out; a session otherwise lasts 30 days, or 7 unused.
- To use a certificate of your own (say, from your own CA or an ACME
  client), set `CIRRUS_LOCAL_TLS_CERT` and `CIRRUS_LOCAL_TLS_KEY`; the
  gateway reads them again when they change.
- Don't forward the port on your router: the local address is for your
  own network. For the panel away from home, use Tailscale.

The home network password can do everything and asks for no code. Once
you're in, make your own account on the People page, with a password and a
code. The home network password is switched off the first time you sign in
with that account ([PEOPLE.md](PEOPLE.md)).

Sign out on your own sign-in page (Server → People). To turn the local address off, remove
`CIRRUS_LOCAL_LISTEN` from `gateway.env` (and `CIRRUS_LOCAL` from
host.env) and restart the gateway.

## Waking (split setup)

- `CIRRUS_WAKE=wol` sends a magic packet from the gateway. The gateway must
  be on the server's LAN, and Wake-on-LAN must be on in the server's network
  card (and its BIOS).
- `CIRRUS_WAKE=command` runs a command, with no shell. Run anything that
  needs a secret through a small root wrapper and one sudoers rule, so the
  gateway never sees the secret. For a TR-064 router, use
  `cirrusux-router-wake` (below): the router sends the magic packet, so the
  gateway doesn't need to be on the server's LAN.

## The router check and wake (split setup, optional)

`deploy/gateway/cirrusux-router-check` asks a TR-064 router (a FRITZ!Box,
for one) whether the server is on the network; under the name
`cirrusux-router-wake` it asks the router to wake the server. Install them
like this:

1. `sudo install -m 755 cirrusux-router-check /usr/local/sbin/` and
   `sudo ln -s cirrusux-router-check /usr/local/sbin/cirrusux-router-wake`
2. Put `ROUTER_URL`, `ROUTER_USER`, `ROUTER_PASSWORD` and `SERVER_MAC` in
   `/etc/cirrusux/router.env` yourself (root:root 600). The panel never
   handles the password, and `sudo cirrusux-setup apply` encrypts it there.
   By hand: `sudo cirrusux-helper keys make root`, then
   `sudo cirrusux-helper keys lock root /etc/cirrusux/router.env`. If the gateway reaches the router only through a
   proxy (a userspace-mode Tailscale's SOCKS5 server, or a wireproxy
   tunnel), add `ROUTER_PROXY=socks5h://localhost:1055`.
3. Add the sudoers rules, `sudoers-cirrusux-router-check` and
   `sudoers-cirrusux-router-wake` (check each with `sudo visudo -cf`), and
   set `CIRRUS_POWER_CHECK_CMD=sudo -n /usr/local/sbin/cirrusux-router-check`,
   `CIRRUS_WAKE=command` and
   `CIRRUS_WAKE_CMD=sudo -n /usr/local/sbin/cirrusux-router-wake`.
4. Test the wake while the server sleeps:
   `sudo /usr/local/sbin/cirrusux-router-wake` prints `wake sent`.

## The assistant and the daily digest

The assistant is off until `ASSISTANT_MODEL` is set (plus
`ASSISTANT_API_KEY` for hosted providers), and then it's only called when you
ask it something. The 08:00 digest is built from cached data and sends
nothing out, unless `CIRRUS_DIGEST_ASSISTANT=1`.

## Upgrading

From the panel: the **Updates** page shows the latest release beside what
each machine runs, with an **Upgrade** button when a newer one is out and
**Back to…** for the release before. Each asks first, shows the command it
runs, and is logged with its undo. It works for machines installed with
`install.sh`; a copy built from source is upgraded by hand (below).

- The gateway asks GitHub which release is the latest once a day, and
  whenever you press **Check now**. `CIRRUS_UPDATE_CHECK=off` in
  `gateway.env` stops the daily check. Nothing is installed by itself.
- The button runs the same `cirrusux-setup upgrade` as below, as a
  background job, so it changes whatever applying the new release changes
  on that machine. A firewall or SSH change still waits for its own
  confirmation at a terminal and rolls back without it.
- In a single setup one button upgrades everything. In a split setup the
  gateway machine and the server each have their own; the server's needs
  it awake. The panel restarts with the gateway, so reload the page after.
- On a gateway that runs runit instead of systemd, use the terminal.

At a terminal, installed with `install.sh`:

```bash
sudo cirrusux-setup upgrade           # the latest release; or: upgrade vX.Y.Z
sudo cirrusux-setup rollback          # back to the release before
```

`upgrade` downloads and checks the release the same way `install.sh` does
(its signature, then its checksum), and points `current` at it. It then shows what applying it would change,
asks, and applies it: new binaries, units and sudoers rules, with the
services restarted. It goes online only when you run it. `rollback` swaps
`current` with `previous` (the one release kept before it) and applies that
one; running it again undoes it. Add `-y` to either to skip the question.
Version-specific steps are in CHANGELOG.md.

Built from source: update the checkout, `make build`, then
`sudo cirrusux-setup apply`. By hand, without setup: install the new
binaries and unit files and run `sudo systemctl daemon-reload`. On the
server, restart `cirrusux-agent` and `cirrusux-dockerfilter.socket`, and
`sudo systemctl stop cirrusux-dockerfilter.service` so the socket starts
the new filter. Wherever the gateway runs, restart `cirrusux-gateway`.

In a split setup the gateway and the server are upgraded separately. The server
tells the gateway which version of CirrusUX it runs and which actions it knows,
so if the server's side is older the panel says so at the top of the page. Any
action the older side can't do stays switched off (with a note on the button)
until that machine is upgraded, from the Updates page or with
`sudo cirrusux-setup upgrade` there; reading the status keeps working. The
upgrade itself is never switched off by a mismatch.

## Removing CirrusUX

There is no command for this yet: these are the steps, for each machine.
`/var/lib/cirrusux/setup.log` has the undo of every change setup made, if
you want to go back one at a time instead
(`sudo grep undo: /var/lib/cirrusux/setup.log`).

**What stays.** Nothing below touches `/srv`: your media, the apps' folders
and the archive of removed apps (`/srv/cirrusux`), and the backups
(`/srv/backups`, or your `BACKUP_DIR`). The backups still open with the
private age key you saved when backups were set up; it was never on the
server. Packages setup installed (Podman, Tailscale, fail2ban, ClamAV and
others) stay, and so do the time zone and your own accounts.

**Before you start:**

- Git repositories are in `/var/lib/cirrusux-gateway/git`, which step 3
  deletes. Clone the ones you want, or copy that folder away.
- Remove every app on the **Installed** page: each one's folders move to the
  archive in `/srv/cirrusux/archive`. An app left in place can't start again
  after these steps, because it needs CirrusUX's helper and stored passwords.
- Keep a copy of `/etc/cirrusux/host.env` if you may set this machine up
  again: it has every answer you gave.
- With the `ssh` module, do this at the machine or over a login that
  `SSH_ALLOW` covers; the firewall goes off in step 1.

1. Stop CirrusUX, and take the panel off your tailnet:

   ```bash
   sudo tailscale serve reset    # only if the panel was published there; it clears all of tailscale serve
   for u in /etc/systemd/system/cirrusux-*.timer /etc/systemd/system/cirrusux-*.socket /etc/systemd/system/cirrusux-*.service; do
     [ -e "$u" ] && sudo systemctl disable --now --no-warn "$(basename "$u")"
   done
   ```

   Stopping `cirrusux-firewall.service` removes the firewall's rules (the
   table `inet cirrusux`). On a gateway with runit instead:
   `sudo rm /etc/service/cirrusux-gateway`.

2. Delete what setup installed outside its own folders. A line whose file
   isn't there does nothing:

   ```bash
   sudo rm -rf /etc/systemd/system/cirrusux-* /etc/systemd/system/docker.service.d/cirrusux-stop.conf
   sudo rm -f /usr/local/bin/cirrusux /usr/local/bin/cirrusux-* /usr/local/sbin/cirrusux-*
   sudo sh -c 'rm -f /etc/sudoers.d/cirrusux*'                   # only root can list that folder
   sudo rm -f /usr/lib/systemd/system-sleep/cirrusux-idle /etc/systemd/network/50-cirrusux-wol.link
   sudo rm -f /etc/sysctl.d/60-cirrusux-conntrack.conf /etc/modules-load.d/cirrusux-conntrack.conf
   sudo rm -f /etc/udev/rules.d/60-cirrusux-no-wakeup.rules /etc/fail2ban/jail.d/cirrusux.local
   sudo rm -f /etc/ssh/sshd_config.d/50-restrict-sources.conf    # the ssh module; then: sudo systemctl reload ssh
   sudo rm -rf /etc/sv/cirrusux-gateway                          # runit only
   sudo sh -c 'cd /etc/apparmor.d && [ -f cirrusux-app ] && apparmor_parser --remove cirrusux-app; rm -f /etc/apparmor.d/cirrusux-app /var/cache/apparmor/*/cirrusux-app'
   sudo rm -f /var/lib/systemd/timers/stamp-cirrusux-*
   sudo rm -f /etc/containers/systemd/cirrusux.*.network         # the network some apps shared
   for n in $(sudo podman network ls -q --filter name=^cirrusux); do sudo podman network rm "$n"; done    # docker instead of podman if you chose it
   sudo systemctl daemon-reload
   sudo systemctl restart fail2ban                               # if you keep fail2ban: it loses CirrusUX's jail settings
   ```

   `sudo ls /etc/sudoers.d` shows no `cirrusux` file now. Images that apps
   and builds downloaded stay until you run `sudo podman image prune -a`,
   which removes every image no container uses.

3. Delete CirrusUX's settings, data and releases. This can't be undone: it
   takes the Git repositories, the panel's accounts and every stored
   secret with it.

   ```bash
   sudo rm -rf /etc/cirrusux /var/lib/cirrusux /var/lib/cirrusux-gateway /var/lib/cirrusux-keys /var/log/cirrusux /opt/cirrusux
   ```

4. Remove its users and the apps' group. Files in `/srv` that
   belonged to `cirrusux-apps` then show a number as their owner, until
   you give them one (`sudo chown -R you: /srv/media`):

   ```bash
   sudo userdel cirrusux
   sudo userdel cirrusux-apps
   sudo groupdel cirrusux-apps    # its group stays while your account is in it; "does not exist" is fine
   ```

5. Put back what setup switched off, if you want it:
   `sudo systemctl enable --now apt-daily-upgrade.timer unattended-upgrades`
   for apt's automatic upgrades, `clamav-freshclam` for ClamAV's own update daemon
   and `smartmontools` for the disks' own checker. The `ftps` module's
   pure-ftpd keeps running until you remove its package. To take Tailscale
   off the machine as well: `sudo tailscale logout`, then remove its
   package.

In a split setup, do this on both machines; the gateway has no apps, and
the server no Git repositories.
