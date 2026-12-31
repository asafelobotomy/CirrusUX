# Configuration

This page lists every setting. To install, start with `INSTALL.md`; app
definitions are described in `APPS.md`.

CirrusUX reads three small files, one per part. All of them use plain
`NAME=value` lines, which systemd's `EnvironmentFile=` reads for the gateway
and the agent. Secrets are never in the browser, the logs or the repository
(decision D12). Type one into these files as it is: the next
`sudo cirrusux-setup apply` encrypts it there, and it then reads
`sealed:1:…` ([SECRETS.md](SECRETS.md)). To change one, write the new value
over it and apply again.

| File | On | Read by | Owner, mode |
|---|---|---|---|
| `/etc/cirrusux/gateway.env` | the gateway machine | `cirrusux-gateway` | cirrusux, 600 |
| `/etc/cirrusux/agent.env` | the server | `cirrusux-agent` | cirrusux, 600 |
| `/etc/cirrusux/helper.env` | the server | `cirrusux-helper` (root) | root, 644 or 600 |

`cirrusux-setup` adds two more: `host.env` (its own settings) and, with the
sleep module, `sleep.env`. The optional router check reads `router.env`.

Examples: `deploy/gateway/gateway.env.example`,
`deploy/server/agent.env.example`, `deploy/server/helper.env.example`.

## Setups

- **single:** the gateway and the agent run on the server itself, which
  doesn't sleep. The panel shows Online or No reports; there is no wake,
  sleep timer or stay-awake.
- **split:** the server sleeps, and the gateway runs on an always-on machine
  next to it. The panel shows Awake, Asleep, Waking and No reports, can wake
  the server, and answers from the last report while it sleeps.

## gateway.env

| Setting | Default | What it does |
|---|---|---|
| `CIRRUS_LISTEN` | `127.0.0.1:8064` | Address to listen on. Keep it on loopback: the front end (`tailscale serve` or a reverse proxy) publishes it. With `CIRRUS_SOCKET` set it serves only the agent's routes (`/agent/`, which need its token) |
| `CIRRUS_SOCKET` | — | A Unix socket to serve the panel on, e.g. `/run/cirrusux-gateway/gateway.sock`. Only the socket's user, `CIRRUS_SOCKET_GROUP` and root can open it, and only requests that come through it are signed in, so no other program on the machine can pose as a signed-in person through 127.0.0.1. `cirrusux-setup` sets it when Tailscale can serve a socket (`tailscale serve --https=443 unix:<path>`); with a reverse proxy, point the proxy at it |
| `CIRRUS_SOCKET_GROUP` | — | A group that may open `CIRRUS_SOCKET` besides the gateway's user: your reverse proxy's (the gateway's user must be in it). tailscaled runs as root and needs none |
| `CIRRUS_DATA_DIR` | `/var/lib/cirrusux-gateway` | Snapshot cache, settings, audit log |
| `CIRRUS_AGENT_TOKEN` | — (required) | Shared secret with the agent, 32+ characters |
| `CIRRUS_SERVER_NAME` | `server` | The server's name in the UI and the audit log |
| `CIRRUS_SERVER_HOST` | the server name | Host name or address app tiles open on. When it isn't set, a panel opened on the local address of a single machine uses the host it was opened on, so a link works where the server's name doesn't resolve |
| `CIRRUS_GATEWAY_NAME` | this machine's host name | Shown in notices about the gateway itself |
| `CIRRUS_SETUP` | `single` | `single` or `split` (above) |
| `CIRRUS_TZ` | this machine's zone | IANA zone for every time shown, e.g. `Europe/London` |
| `CIRRUS_SERVER_ABOUT` | — | A sentence or two for the assistant about the server |
| `CIRRUS_AUTH` | `tailscale` | `tailscale`: trust `Tailscale-User-Login` from `tailscale serve`. `header`: trust `CIRRUS_AUTH_HEADER` from a reverse proxy that signed the user in |
| `CIRRUS_AUTH_HEADER` | `Remote-User` | The header a reverse proxy sets (header mode) |
| `CIRRUS_TRUSTED_PROXIES` | `127.0.0.1,::1` | Addresses or prefixes the identity header is believed from |
| `CIRRUS_ALLOWED_USERS` | — (required unless `CIRRUS_LOCAL_LISTEN` is set) | The owner's login through Tailscale or the proxy. The panel is for one person ([PEOPLE.md](PEOPLE.md)), so of several only the first opens it. A login taken out of here is shut out |
| `CIRRUS_LOCAL_LISTEN` | — (off) | The panel's local address, e.g. `:8443`: HTTPS straight from the local network with a password of its own, no Tailscale or proxy needed (INSTALL.md, "Without Tailscale"). Set the password with `sudo cirrusux-setup panel-passwd`. With it set, `CIRRUS_ALLOWED_USERS` may be empty |
| `CIRRUS_LOCAL_ALLOW` | private networks | Addresses or prefixes that may open the local address at all: by default loopback, 10/8, 172.16/12, 192.168/16, 169.254/16, 100.64/10, fe80::/10, fc00::/7. Others get 403 |
| `CIRRUS_LOCAL_TLS_CERT`, `CIRRUS_LOCAL_TLS_KEY` | — (self-signed) | A certificate and key of your own (PEM) for the local address, read again when they change. Without them the gateway makes a self-signed one in `CIRRUS_DATA_DIR/local-tls/` and logs its fingerprint |
| `CIRRUS_LOCAL_USER` | `local` | The name people signed in on the local address get in the audit log |
| `CIRRUS_HOSTS` | — | Names the panel answers on, besides addresses, short names (`homeserver`), `*.ts.net`, this machine's name and `CIRRUS_GIT_URL`'s host. A name starting with `.` takes every name under it. Other names get 421, which stops a web page that points its own name at 127.0.0.1 (DNS rebinding) from using the panel. Header mode: list your reverse proxy's name here, or the panel won't answer on it |
| `CIRRUS_WAKE` | `none` (`command` if a command is set) | Split only: `wol`, `command` or `none` |
| `CIRRUS_WAKE_MAC` | — (the agent reports it) | `wol`, optional: the server's MAC address. Without it the gateway uses the one the agent last reported; set it only to override that, or if the agent hasn't reported yet |
| `CIRRUS_WAKE_BROADCAST` | `255.255.255.255:9` | `wol`: where the magic packet goes |
| `CIRRUS_WAKE_CMD` | — | `command`: argv to run, no shell. For a wake through a TR-064 router (when the gateway isn't on the server's LAN): `sudo -n /usr/local/sbin/cirrusux-router-wake` |
| `CIRRUS_TAILSCALE_PEER` | the server name | Split only: the server's Tailscale name, for awake/asleep. `-` to rely on the agent's reports only |
| `CIRRUS_POWER_CHECK_CMD` | — | Split only: a command that prints `online` or `offline` for the server, e.g. `sudo -n /usr/local/sbin/cirrusux-router-check` (TR-064). A second opinion beside Tailscale, the fallback when Tailscale can't be read, and a wake's "network up" step |
| `CIRRUS_POWER_CHECK_SECS` | `60` | How often the power check runs |
| `CIRRUS_CHANGELOG` | — | Also append every action to this Markdown file |
| `HTTPS_PROXY` | — (direct) | **Check for new apps** in CirrusStore fetches catalogues through this proxy. Only when the owner presses it; verified files are cached in `CIRRUS_DATA_DIR/store/` |
| `CIRRUS_STORE_MIRRORS` | — | More `https` addresses for the official CirrusStore catalogue, split with spaces. They are tried in order when its own address gives no usable catalogue, before the built-in second address (the `gh-pages` branch of the catalogue's repository). Every file is checked against the official key wherever it came from |
| `CIRRUS_STORE_PREVIEW_PRIVATE` | off | Add a source checks a catalogue someone typed in, so it won't fetch one from this machine or its own network. `1` allows it, for a source you host at home. Sources root trusted on the server aren't affected |
| `CIRRUS_REGISTRY_PRIVATE` | off | Checking an image's versions asks its registry, which a definition or the owner names, so the gateway won't ask one on this machine or its own network. `1` allows it, for a registry you host at home. Images the server signs in for aren't affected: the server asks for those itself |
| `ASSISTANT_PROVIDER` | — | `xai`, `openai`, `anthropic`, `ollama` or `custom`. These five lines set one model for the chat and the assistant from this file. Models are easier added in the panel, on **Settings → Models** ([CHAT.md](CHAT.md)); one set here is shown there and changed here |
| `ASSISTANT_MODEL` | — | The model; nothing is set from this file without one |
| `ASSISTANT_API_KEY` | — | Needed for hosted providers |
| `ASSISTANT_BASE_URL` | the provider's | Any OpenAI-compatible chat API (`custom` needs it) |
| `ASSISTANT_NAME` | Grok for xai, Claude for anthropic, else Assistant | Name shown in the UI |
| `CIRRUS_ASSISTANT_DAILY_TOKENS` | `200000` | Daily token budget for hosted models. A model on your own network doesn't count against it |
| `CIRRUS_DIGEST_ASSISTANT` | off | `1` lets the 08:00 digest ask the assistant for a summary |
| `CIRRUS_UPDATE_CHECK` | `daily` | `daily`: the gateway asks GitHub once a day which CirrusUX release is the latest. `off`: only when you press Check on the Updates page. A choice made in the panel's setup goes before this (docs/SETUP.md) |
| `CIRRUS_GIT` | off | `1` turns on Git hosting (docs/GIT.md). Needs git 2.30 or newer on the gateway |
| `CIRRUS_GIT_DIR` | `$CIRRUS_DATA_DIR/git` | Where the Git repositories are kept |
| `CIRRUS_GIT_URL` | the panel's address | The address in clone URLs, e.g. `https://homeserver.example.ts.net` (no path) |
| `CIRRUS_GIT_MAX_PUSH_MB` | `1024` | The most one push may send |
| `CIRRUS_GIT_IMPORT_PRIVATE` | off | `1` lets Git import copy from addresses inside your own network (loopback, private, link-local, 100.64.0.0/10); off, those are refused |
| `CIRRUS_GIT_CHECK_DAYS` | `7` | How often each Git repository gets a health check (docs/GIT.md); `0` never by itself |
| `CIRRUS_GIT_SANDBOX` | `on` | `off` runs git without its sandbox (docs/GIT.md "What a hostile repository can reach"). Only to find out whether the sandbox is behind a problem |
| `CIRRUS_TERMINAL` | `off` | `on` adds the Terminal page: SSH and SFTP to the server in the browser (below) |
| `CIRRUS_TERMINAL_HOST` | `CIRRUS_SERVER_HOST` | Where the terminal's `ssh` connects, as the gateway sees it (`localhost` in a single setup) |
| `CIRRUS_TERMINAL_PORT` | `22` | sshd's port there |
| `CIRRUS_DEV` | off | `1` for development only: no sign-in, wakes are pretend |

### The terminal

With `CIRRUS_TERMINAL=on` the gateway runs OpenSSH's own `ssh` or `sftp`
(the `openssh-client` package) in a pseudo-terminal and passes the bytes to
the browser. sshd on the server signs you in exactly as it would any SSH
client, so its rules all apply: `SSH_ALLOW`, keys, passwords, one-time
codes, security keys. Nothing on the server changes to allow it.

- The gateway makes its own key the first time (`CIRRUS_DATA_DIR/terminal/`,
  owned by the gateway's user). An account accepts it from the Accounts
  page ("Allow Terminal"), which is an undoable action like any
  other; without it, the session asks for the account's password.
- The first connection shows the server's host key: check it before you
  type `yes`. The form you connect from lists the server's own host keys
  (the agent reads them on the server), so the two can be compared; with
  `CIRRUS_TERMINAL_HOST` set to another machine, compare with what
  `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` prints there. The key
  is then kept in `CIRRUS_DATA_DIR/terminal/known_hosts`.
- If a session ends with `Permission denied (publickey)`, the account
  hasn't allowed the panel's key and the server takes no passwords. The
  page says so, before connecting and after; **Allow Terminal** on the
  Accounts page is the way in.
- **Files (sftp)** is OpenSSH's `sftp` prompt: `ls`, `cd`, `rename`, `rm`,
  `mkdir`, `chmod` and `df` on the server, by typed commands. It has no
  side for "this machine". An ordinary `sftp` has one (`get`, `put`, `lls`,
  `lcd`, `!command`), but here that machine would be the gateway, not your
  computer, so those commands are refused. To move files to or from your
  computer, use the File manager, or an SFTP program on your computer (the
  File transfer page has the address).
- `ssh` and `sftp` run in a sandbox on the gateway (Landlock and seccomp,
  as git does): they can run each other and nothing else, read the
  system's libraries, the panel's public key and the server's host keys,
  and connect to the server's SSH port. `CIRRUS_DATA_DIR`, `/etc/cirrusux`
  and every other folder on the gateway are out of reach, and the session's
  working folder is an empty one that is removed when it ends. So a
  terminal is a shell on the server as the account you chose, and never a
  way into the gateway itself. Where the gateway's kernel has no Landlock
  (before Linux 5.19), Shell still works, since `ssh` has no such side with
  the options the gateway gives it, and Files (sftp) is refused with a
  message that says why. `ssh`'s own `~C` command line is off where
  OpenSSH has the setting (9.2 and newer), and on no version can it run a
  program on the gateway.
- Every terminal call needs the panel's sign-in and the panel's own request
  header, reads included, so another site can't open or read a session.
  A session belongs to whoever opened it. It goes on when the page is
  reloaded, left or cut off, and the page shows it again with its newest
  output (up to 512 KB, kept in the gateway's memory only). It closes after
  30 minutes with nothing typed and no output reaching an open page (12
  hours at most, whatever it's doing), and at most 4 are open at once on
  the whole gateway. Closing a tab whose session is running asks first.
  Opening and closing go in the audit log; what is typed doesn't.
- Colors, text size, copying and pasting, shortcuts and saved commands are
  under **Terminal settings** and **Saved commands** on the page, saved with
  your other panel settings. Every key that isn't a shortcut there goes to
  the shell. Browsers keep Ctrl+W, Ctrl+T and Ctrl+N; in Chrome and Edge the
  shell gets those too in full screen.
- Programs are told the page shows every color (`COLORTERM=truecolor`) if
  the server's sshd accepts it: `AcceptEnv COLORTERM` in sshd_config.
- The panel's key gives whoever can sign in to the panel a shell as that
  account.

## agent.env

| Setting | Default | What it does |
|---|---|---|
| `CIRRUS_GATEWAY_URL` | — (required) | The gateway's `/agent/snapshot` URL |
| `CIRRUS_AGENT_TOKEN` | — (required) | Same as the gateway's |
| `CIRRUS_DISK` | `/` | File system the disk widget shows; empty to skip |
| `CIRRUS_WAKE_IFACE` | the IPv4 default route's | The network card the server is woken on. The agent reports its MAC address, which the gateway wakes it at when `CIRRUS_WAKE_MAC` isn't set. Setup writes `NET_WOL_IFACE` here |
| `CIRRUS_IDLE_CONF` | `/etc/cirrusux/sleep.env` | Sleep module: the idle checker's config (`IDLE_MIN`, `GRACE_MIN`, `WAKE_TIMERS`) |
| `CIRRUS_PORT_NAMES` | — | Names for port numbers in activity reasons, e.g. `8080=Proxy,9000=Admin` |

## helper.env and modules

The helper runs as root, so it takes no paths from the agent: they come from
this file, which must belong to root and be writable only by root. Each
module is on when its settings are set. Without any, the panel still shows
containers, disk and temperature, and hides what the server doesn't have.

The helper reads `helper.env`, then every `helper.d/*.env` in name order
(written by `cirrusux-setup` modules); each must belong to root.

| Module | Settings | Adds |
|---|---|---|
| sleep | `IDLE_STATE_DIR`, `IDLE_LOG` | Sleep countdown, activity reasons, the sleep timeline |
| stay-awake | `STAY_AWAKE_FILE`, `STAY_AWAKE_BIN`, `ALLOW_SLEEP_BIN` | Stay awake / Allow sleep; actions keep the server up 10 minutes |
| backup | `BACKUP_UNIT`, `BACKUP_DIR`, `BACKUP_PREFIX` | Backups page and widget, Back up now |
| backup-copy, restore | none: on with the backup module when `rclone` and `age` are installed | Copies in a second place, and checking and restoring backups ([BACKUPS.md](BACKUPS.md)) |
| passwords | none: on once `apply backup` has installed `cirrusux-passwords.service`, as each upgrade does | Encrypted copies of Proton Pass ([BACKUPS.md](BACKUPS.md#a-copy-of-your-password-manager)) |
| av | `AV_LOG` | Virus-scan result |
| security | `FAIL2BAN_JAIL`, `FIREWALL_CHECKS` | fail2ban bans; firewall rule checks: `CHAIN:pattern` passes when `iptables -S CHAIN` contains the pattern, `family/table/chain:pattern` when `nft list chain …` does (e.g. `inet/cirrusux/input:drop` for the firewall module) |
| egress | `EGRESS_REPORT` | The outbound-traffic report on the Security page |
| storage | any of the folders above, `STORAGE_ROOTS` | The Storage page: folder sizes on request, and archive review |
| disks | none: on when `smartctl` is installed | Disk health on the Storage page, and a notice when a disk starts to fail. Virtual disks and memory cards are listed but report no health. A disk that nothing uses (not mounted, not swap, not part of an encrypted, LVM, RAID or btrfs volume) is marked "not in use"; to use one, see [FILES.md](FILES.md), "To add a drive" |
| apps | `CONTAINER_RUNTIME`, `APPS_DIR`, `APPS_USER`, `MEDIA_ROOTS` (`APPS_ARCHIVE`, `APPS_PLACES`, `APPS_BIND`, `APPS_OWN`) | CirrusStore: installs and removals as background jobs |
| builds | `BUILDS=yes` and the apps module's `CONTAINER_RUNTIME` (`BUILD_MEMORY_MB`, `BUILD_CPUS`, `BUILD_MAX_MINUTES`, `BUILD_MAX_PARALLEL`, `BUILD_SUBNET`, `BUILD_CACHE_MB`, `BUILD_ARTIFACTS_MB`, `BUILD_ROOT`, `BUILD_PRIVILEGED`) | Builds of the gateway's Git repositories, each step in a locked-down container ([BUILDS.md](BUILDS.md)) |
| store | `STORE_OFFICIAL` (`yes`), and the sources in `/etc/cirrusux/store.d/` | CirrusStore's online catalogues: the keys every app from one is checked against before it runs |
| network-edit | `NETWORK_EDIT=yes` | The Network page's DNS and Tailscale settings. Needs the sudoers `CIRRUS_NETWORK` rules. Every change undoes itself after two minutes unless kept ([below](#network-changes)) |
| files | `FILES=yes` or `read` | The file manager, over the media, storage, backup, apps and archive folders. Needs the sudoers `CIRRUS_FILES` rules ([FILES.md](FILES.md)) |
| access | `ACCESS=yes` | The Accounts and File transfer pages: login accounts, their SSH keys (security keys marked), one-time codes, sshd's settings, SFTP and FTPS. With the sudoers `CIRRUS_ACCOUNTS` rules, adding and removing keys and locking accounts (below) |

Paths must be absolute; unit and jail names may only use letters, digits and
`- _ . @`. The helper refuses the file otherwise.

Account changes (access module) only touch accounts with UID 1000 and up
and a login shell. Keys are read and written by a child process running as
the account itself, never as root, so a link in a home folder can't send
root elsewhere; only plain keys are written (no `command=` or other
options), RSA under 2048 bits and DSA are refused. Locking sets the
account's expiry date to 2 January 1970, which stops every login, keys
included; unlocking only clears that date, never one set by hand. The last
unlocked admin can't be locked, and an account's last key can't be removed
while sshd has password logins off. The Accounts page says so on the
button instead of asking first, and checks a pasted key (one at a time,
whole, RSA of 2048 bits or more) before it is sent; the helper checks
all of it again. root is shown, with its keys, but has no buttons: change
it on the server. A key whose options hold `command=`, like the one cloud
images put on root to say "log in as another user", is marked "Runs one
command only" and isn't counted as a way to log in. Creating and deleting
accounts, and setting passwords and one-time codes, stay on the server. The panel makes
no accounts, as it is for one person ([PEOPLE.md](PEOPLE.md)).

The agent's service can't see home folders or write to `/etc`, and neither
can what it starts. So the helper runs these commands, and the ones that
change DNS, in a short systemd service of their own
(`cirrusux-helper-<id>.service`) that opens only what each one needs.
There's no need to loosen `cirrusux-agent.service` for them.

### Network changes

With `NETWORK_EDIT=yes` the helper can set DNS servers (a drop-in,
`/etc/systemd/resolved.conf.d/50-cirrusux.conf`, only where systemd-resolved
runs) and Tailscale's `--accept-dns` and `--accept-routes`. Before a
change it writes down what it replaces and starts a systemd timer
(`cirrusux-job-netrevert`) that puts it back after 120 seconds; the Keep
button stops the timer. The timer runs on the server, so it still fires if
the change cuts the panel off. One change waits at a time, and a change
left by a reboot is undone before the next. IP addresses, routes and
firewall rules are not editable from the panel.

The `cirrusux-setup` modules fill these in for you. Without them, a
module's settings can point at scripts and units of your own, as long as
they behave the same way (see each module in `deploy/host/modules/`).

## host.env

`cirrusux-setup` reads `/etc/cirrusux/host.env` (owner root, not writable by
anyone else). The example, `deploy/host/host.env.example`, lists every
setting; each module's file in `deploy/host/modules/` describes its own.

| Setting | Default | What it does |
|---|---|---|
| `HOST_MODULES` | `base cirrusux` | Modules to run when none are named |
| `HOST_TZ` | — | base: time zone to set |
| `HOST_AUTO_UPDATES` | `no` | base: `no` switches off apt's daily upgrade timer |
| `CIRRUS_ROLE` | `single` | cirrusux: `single`, `server` or `gateway` |
| `CIRRUS_ACTIONS` | `yes` | cirrusux: `no` installs a read-only sudoers rule, and no upgrade rule on a split setup's gateway machine |
| `CIRRUS_SERVER_NAME`, `CIRRUS_ALLOWED_USERS` | — | cirrusux: written into a new gateway.env |
| `CIRRUS_RELEASE` | this copy | cirrusux: folder holding `bin/` and `deploy/`. Leave it out with a release from `install.sh`, so `upgrade` and `rollback` take effect |
| `CIRRUS_TAILSCALE_SERVE` | `no` | cirrusux: `yes` publishes the panel on the tailnet with `tailscale serve --https=443` (single and gateway roles) |
| `CIRRUS_LOCAL` | `no` | cirrusux: `yes` opens the panel straight from the local network with its own password: adds `CIRRUS_LOCAL_LISTEN` to gateway.env once. Then `sudo cirrusux-setup panel-passwd` sets the password |
| `CIRRUS_LOCAL_PORT` | `8443` | cirrusux: the local address's port (1024 to 65535) |
| `CIRRUS_FEATURES` | — | features: optional pages to switch on, from `git`, `builds`, `terminal`, `accounts`, `files` and `network` (space-separated). Installs what each needs and writes the settings: `CIRRUS_GIT` and `CIRRUS_TERMINAL` in gateway.env, `BUILDS`, `ACCESS`, `FILES` and `NETWORK_EDIT` in `helper.d/features.env`. Taking a name away switches it off again; a line you set by hand in gateway.env stays. In a split setup, name git and terminal on the gateway and the rest on the server |
| `CIRRUS_PAIR_URL` | `https://<this machine's Tailscale name>/agent/snapshot` | `pair`: the address the server's agent reports to |
| `CIRRUS_INIT` | `systemd` when it's running, else `runit` | `runit`: a gateway machine without systemd; only base, cirrusux (`CIRRUS_ROLE=gateway`), network and features run (see INSTALL.md) |
| `FIREWALL_ALLOW` | — | firewall: networks allowed in (IPv4 and IPv6) |
| `FIREWALL_TAILSCALE` | `yes` | firewall: also allow the tailnet |
| `FIREWALL_PUBLIC_TCP` | — | firewall: TCP ports open to everyone, for services on the host and for containers' published ports alike |
| `FIREWALL_CONFIRM_SECONDS` | `120` | firewall: time to confirm before rollback |
| `NET_WOL_IFACE` | — | network: wired interface to keep Wake-on-LAN on |
| `NET_TAILSCALE` | `yes` | network: check tailscaled starts at boot and is logged in. `cirrusux-setup tailscale` installs it and logs in; `no` if you don't use Tailscale |
| `NET_TAILSCALE_SET` | — | network: preferences applied with `tailscale set`, e.g. `--accept-dns=false --accept-routes`. Only `--flag` and `--flag=value` words. Applied when it changes; the preferences before the first change are kept in `/var/lib/cirrusux/tailscale-prefs.before` for the undo |
| `NET_TAILSCALED_FLAGS` | — | network: tailscaled's own flags, e.g. `--no-logs-no-support`, written to `FLAGS=` in `/etc/default/tailscaled`, followed by a logged restart of tailscaled (Tailscale connections drop for a moment). Not used without systemd |
| `BACKUP_AGE_RECIPIENT` | — (required) | backup: age public key(s); the private key stays elsewhere |
| `BACKUP_DIR` | `/srv/backups` | backup: where archives go |
| `BACKUP_PATHS` | `/etc /root /home /usr/local /var/lib/cirrusux /var/lib/cirrusux-gateway /srv/cirrusux` (one default, in `deploy/host/lib.sh`) | backup: what goes in |
| `BACKUP_EXCLUDE` | — | backup: what stays out |
| `BACKUP_SCHEDULE` | `*-*-* 03:30` | backup: systemd `OnCalendar`, or several joined with `; `; the timer wakes a sleeping server |
| `BACKUP_KEEP` | `7` | backup: newest archives kept, e.g. `14` for two weeks of nightly backups; `0` keeps all (nothing else on the server is deleted by itself) |
| `BACKUP_PAUSE_APPS` | `yes` | backup: pause CirrusStore apps while their files are read, so databases are copied whole ([BACKUPS.md](BACKUPS.md)) |
| `BACKUP_REQUIRE_MOUNT` | — | backup: a mount point `BACKUP_DIR` must be on (an external disk's `/mnt/media`). Without the disk mounted, the backup fails instead of filling the system disk. The unit also gets `RequiresMountsFor=` on `BACKUP_DIR`, so systemd mounts it first when it's in fstab |
| `SEC_FAIL2BAN` | `yes` | security: fail2ban `sshd` jail, reading the journal, banning through nftables |
| `SEC_FAIL2BAN_IGNOREIP` | `127.0.0.1/8 ::1` | security: addresses and networks never banned, e.g. add the tailnet, `100.64.0.0/10` |
| `SEC_FAIL2BAN_BANTIME` | `600` | security: how long a ban lasts, in seconds or with `s`, `m`, `h`, `d`, `w`; `-1` forever |
| `SEC_FAIL2BAN_FINDTIME` | `600` | security: failures count within this window |
| `SEC_FAIL2BAN_MAXRETRY` | `5` | security: failures before a ban |
| `SSH_ALLOW` | — (no restriction) | ssh: who may log in over SSH and from where, as sshd's `AllowUsers`: `USER@NETWORK`, or a `NETWORK` alone for anyone there. Written to `sshd_config.d/50-restrict-sources.conf`, checked with `sshd -t`; password logins are left alone. Refused if it would shut out the SSH session running setup |
| `SSH_CONFIRM_SECONDS` | `120` | ssh: a change rolls back by itself unless `cirrusux-setup ssh-confirm` runs within this time |
| `FTPS_USER` | `media` | ftps: the one login, a pure-ftpd virtual user. Its password is set with `sudo cirrusux-setup ftps-passwd`, which asks for it; it's never in a file of ours |
| `FTPS_HOME` | `/mnt/media` | ftps: where the user lands, and all it can see |
| `FTPS_PASSIVE_PORTS` | `39000 40000` | ftps: the passive data ports, first and last. The firewall module already allows every port from the LAN and the tailnet. If `SLEEP_WATCH_PORTS` is set, add `21` to it |
| `FTPS_UID`, `FTPS_GID` | `APPS_MEDIA_UID`, `APPS_MEDIA_GID` | ftps: the IDs files uploaded over FTPS get |
| `SEC_AV` | `yes` | security: weekly ClamAV scan; signatures update just before it. ClamAV needs over 1 GB of memory while it runs, so the scan has the lowest priority, is slowed down above three quarters of the server's memory, and is the first thing to end if memory runs out. A scan missed while the server was off runs once it has been up 10 minutes |
| `SEC_AV_PATHS` | `/home /srv /usr/local /tmp /var/tmp` | security: what the scan covers |
| `SEC_AV_SCHEDULE` | `Sun *-*-* 04:00` | security: when it runs, as systemd `OnCalendar`; `off`: only when you ask |
| `APPS_RUNTIME` | `podman` | apps: `podman` (Quadlet units) or `docker` (compose) |
| `APPS_DIR` | `/srv/cirrusux/apps` | apps: each app's own folders |
| `APPS_ARCHIVE` | `/srv/cirrusux/archive` | apps: removed apps' folders, kept |
| `APPS_MEDIA_ROOTS` | `/srv/media` | apps: folders media may be chosen from. A link in one that leads elsewhere is refused, so name the folder it leads to here |
| `APPS_PLACES` | — | apps: more folders, on other disks, where an app's data and cache may go, e.g. `/mnt/big/cirrusux-apps`. Each is root's alone and outside the media folders; one that isn't there is made, if its disk is mounted. You pick one in the panel. See APPS.md, "Data and cache on another disk". An older CirrusUX doesn't know it: take it out before going back to one |
| `APPS_BIND` | — (all) | apps: publish apps' ports on this address only |
| `APPS_OWN` | `no` | apps: `yes` lets the panel run images of your own, which no catalogue signed, within the same limits. See APPS.md, "Your own images" |
| `APPS_MEDIA_UID`, `APPS_MEDIA_GID` | — | apps: the media's owner. `cirrusux-apps` is created with these IDs, and a `media` group with the GID if no group has it, so files apps write match the rest of the media. Set both. An existing `cirrusux-apps` with other IDs is never changed, only warned about |
| `APPS_MEDIA_USERS` | — | apps: login accounts that may add files to `/srv/media`, over SFTP for one. Each joins the apps' group (`cirrusux-apps`, or the group of `APPS_MEDIA_GID`), and that group may write in `/srv/media`. `init` names the account that ran it with `sudo`. It counts from the account's next login. Only the `/srv/media` setup made is changed: a media folder with another owner keeps its permissions. Taking a name away changes nothing; the undo is in `setup.log` |
| `STORE_OFFICIAL` | `yes` | store: trust the official CirrusStore catalogue, whose key is built into CirrusUX. `no` leaves only the built-in apps and `STORE_SOURCES` |
| `STORE_SOURCES` | — | store: third-party catalogues, space-separated, each `name\|https://host/path/\|KEY`, where `KEY` is the last field of the publisher's `NAME.pub`. Each becomes `/etc/cirrusux/store.d/<name>.source` (root, 644); one dropped from the list is removed. See APPS.md, "Hosting your own source" |
| `SLEEP_IDLE_MIN` | `30` | sleep: quiet minutes before it suspends; `0`: never by itself |
| `SLEEP_GRACE_MIN` | `15` | sleep: minutes after a wake before it may sleep again |
| `SLEEP_WATCH_PORTS` | — (all) | sleep: only these local ports count |
| `SLEEP_IGNORE_CLIENTS` | — | sleep: addresses or networks whose connections don't count |
| `SLEEP_IGNORE_CLIENTS_PLAY_MB` | `0` (off) | sleep: an ignored client pulling more than this many MB a minute is playing something, and counts after all |
| `SLEEP_IGNORE_WAKE_GRACE_MIN` | `0` (off) | sleep: after a wake that only ignored clients used, it sleeps this many minutes after the wake |
| `SLEEP_MAX_LOAD` | `0` (off) | sleep: a 5-minute load above this counts as activity |
| `SLEEP_COUNT_LOGINS` | `yes` | sleep: logged-in sessions count |
| `SLEEP_WAKE_TIMERS` | backup and scan timers | sleep: timers that wake it, shown as the next wake |
| `SLEEP_RESUME_FIXES` | `no` | sleep: `yes` adds `cirrusux-resume.service`, run after each resume: Wake-on-LAN set again on `NET_WOL_IFACE`, timesyncd restarted, and Tailscale's state written to the journal |
| `SLEEP_NO_WAKEUP_DEVICES` | — | sleep: PCI addresses (`lspci -D`) that may not wake the server, e.g. a USB controller that wakes it for nothing. A udev rule keeps them off at every boot |

The sleep module installs `cirrusux-idle`, CirrusUX's own sleep manager. A
timer runs `cirrusux-idle check` every minute: inbound connections (to the
machine, and through conntrack to containers' published ports), logins,
busy units (backups, scans, app jobs) and stay-awake holds count as
activity; outbound connections never do. Someone reaching an app through
a proxy on the server itself (`tailscale serve`) shows as Podman's bridge
gateway, and counts. With Docker it shows as the server itself, and counts
for apps with an HTTPS address of their own (APPS.md). The sleep module turns on per-connection byte counts
(`net.netfilter.nf_conntrack_acct=1`) for `SLEEP_IGNORE_CLIENTS_PLAY_MB`.
It suspends after the quiet time,
and timers with `WakeSystem=yes` wake it. `cirrusux-idle status` shows what
it sees without changing anything, and `cirrusux-idle check --dry-run`
writes nothing at all. Anything it can't read counts as activity.

Modules that the panel shows (backup, virus scan, security) tell the helper
about themselves in `/etc/cirrusux/helper.d/`, so `helper.env` stays yours.

## sleep.env

The sleep module writes `/etc/cirrusux/sleep.env` from the `SLEEP_*`
settings above. `cirrusux-idle` reads it every minute, and the agent reads
`IDLE_MIN`, `GRACE_MIN` and `WAKE_TIMERS` from it for the panel. Re-run
`cirrusux-setup apply sleep` after changing host.env, rather than editing it.

| Setting | Default | What it does |
|---|---|---|
| `IDLE_MIN` | `30` | Quiet minutes before it suspends |
| `GRACE_MIN` | `15` | Minutes after a wake before it may sleep again |
| `WATCH_PORTS` | — (all) | Space-separated local ports whose inbound connections count |
| `IGNORE_CLIENTS` | — | Addresses or networks whose connections don't count |
| `IGNORE_CLIENTS_PLAY_MB` | `0` (off) | An ignored client that was sent more than this many MB (millions of bytes) a minute counts as "playback by ignored client" |
| `IGNORE_WAKE_GRACE_MIN` | `0` (off) | When an ignored client was connected since the last wake and nothing else counted, it sleeps this many minutes after the wake, instead of waiting for `IDLE_MIN` and `GRACE_MIN` |
| `BUSY_UNITS` | `cirrusux-backup.service cirrusux-backup-copy.service cirrusux-passwords.service cirrusux-av-scan.service cirrusux-job-*` | Units that keep it awake while active; globs allowed. The module doesn't set it, and the next `apply sleep` replaces a hand edit, so the default is what runs |
| `MAX_LOAD` | `0` (off) | A 5-minute load above this counts as activity |
| `COUNT_LOGINS` | `yes` | `no`: logged-in sessions don't count |
| `WAKE_TIMERS` | `cirrusux-backup.timer cirrusux-av-scan.timer` | Timers that wake it, shown as the next wake |

## router.env

Read only by `cirrusux-router-check` and `cirrusux-router-wake` (split
setup, optional), as root. You
write it yourself, owner root and mode 600; the script refuses it otherwise.
The next `sudo cirrusux-setup apply` on that machine encrypts the password.
The panel never sees it.

| Setting | Default | What it does |
|---|---|---|
| `ROUTER_URL` | `http://fritz.box:49000` | The router's TR-064 address |
| `ROUTER_USER` | — (required) | A router user allowed to read the host list |
| `ROUTER_PASSWORD` | — (required) | That user's password |
| `SERVER_MAC` | — (required) | The server's MAC address, as the router lists it |
| `ROUTER_PROXY` | — (direct) | Reach the router through a proxy: `socks5h://localhost:1055` (a userspace-mode Tailscale's SOCKS5 server, or a wireproxy tunnel), `socks5://…` or `http://…`. Given to curl on stdin, so a password in it stays out of the process list |

`cirrusux-router-wake` (a symlink to `cirrusux-router-check`) reads the same
file and asks the router to send the server a magic packet.
