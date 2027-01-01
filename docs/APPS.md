# Publishing to CirrusStore

Every app in CirrusStore is one JSON definition. They come from three
places:

- **Built in:** `internal/catalogue/apps/<id>.json`, compiled into the
  binaries. Always there, with no network, and changed only by a release.
- **The official catalogue** (`cirrusstore`), published as static files at
  `https://asafelobotomy.github.io/cirrusstore/` and signed with CirrusUX's
  own key. New apps and newer versions arrive without a CirrusUX release.
- **Third-party sources** that the server's owner chose to trust, each
  with its own key (below, "Hosting your own source").

Nothing is fetched until the owner presses **Check for new apps**. The
gateway then fetches each source's index and changed apps, checks every
signature, and caches them. When an app is installed, the root helper on
the server checks the signature again against keys only root can change,
so neither the panel nor the gateway can slip in an app or a source. The
one exception is [your own images](#your-own-images), off until root turns
them on.

A signed catalogue is valid until a date its publisher set. The **App
sources** card shows it ("Signed until 18 May 2027"), warns from 30 days
before, and the daily digest gets a line then too. **Check for new apps**
fetches a fresh copy; an expired one offers no apps until then.

The official catalogue has a second address, the branch its site is
published from, which is read when the first gives nothing usable. More
can be added with `CIRRUS_STORE_MIRRORS` (docs/CONFIG.md). A copy is as
good as the original, because every file is checked against the same key
and is never older than one already seen. The card says when a second
address was used.

The definition format is the same everywhere; this page describes it first,
then how to sign and publish a catalogue.

## What a definition may say

A definition can only say what CirrusUX knows how to run safely. There is
no field for privileged mode, host networking, capabilities or arbitrary
mounts, and a file with a field CirrusUX doesn't know is refused, so none
can be slipped in. The same definition becomes a Podman Quadlet unit or a
Docker compose file, depending on the server's runtime.

Every piece of text (names, descriptions, notes, labels, choices) is one
line of plain text: a line break or a control character is refused. Paths
are plain too, as the tables below say.

## An example

```json
{
  "id": "syncthing",
  "name": "Syncthing",
  "description": "Keep folders in sync between your devices, peer to peer.",
  "website": "https://syncthing.net",
  "icon": "RefreshCw",
  "color": "#0891d1",
  "group": "Files",
  "image": "docker.io/syncthing/syncthing",
  "tag": "2.1.7",
  "digest": "sha256:2b71da7c0d0a91a6ae5285ad079226fecc0a365d08b27720e1f7037b018f7546",
  "ports": [
    { "name": "web", "container": 8384, "host": 8384, "main": true },
    { "name": "sync", "container": 22000, "host": 22000 },
    { "name": "discovery", "container": 21027, "host": 21027, "protocol": "udp" }
  ],
  "volumes": [
    { "name": "data", "path": "/var/syncthing", "kind": "data" },
    { "name": "sync", "path": "/sync", "kind": "media", "writable": true, "label": "Folder to sync" }
  ],
  "env": [
    { "name": "PUID", "value": "{{uid}}" },
    { "name": "PGID", "value": "{{gid}}" },
    { "name": "TZ", "value": "{{tz}}" }
  ],
  "check": { "port": "web", "path": "/rest/noauth/health" },
  "minMemoryMB": 128,
  "notes": "Set a GUI password on the first visit; share folders inside /sync."
}
```

## About the app

| Field | Required | What it is |
|---|---|---|
| `id` | yes | Lowercase letters, digits and `-`, starting with a letter, 2–31 characters. Also the container's name and the app's folder name |
| `name` | yes | Shown in CirrusStore and on the app's tile |
| `description` | yes | One sentence on what it's for |
| `group` | yes | The CirrusStore section and tile group, e.g. `Media`, `Files`, `Home` |
| `website` | no | The project's own site |
| `icon` | no | A [Lucide](https://lucide.dev/icons/) icon name in PascalCase (`RefreshCw`), from those in `web/src/lib/icons.ts`; others fall back to a box |
| `color` | no | The tile's colour, `#rrggbb` in lowercase |
| `notes` | no | Shown on the app's page before installing: the first steps after it starts |
| `minMemoryMB` | no | Shown before installing; not enforced |
| `login` | no | The password the owner signs in with, made by the server ([below](#a-password-to-sign-in-with)) |
| `minVersion` | no | The oldest CirrusUX that can install the app, as `X.Y.Z` (see below) |
| `needsHTTPS` | no | `true` if it only works over HTTPS, so the panel starts it with [an HTTPS address](#an-https-address-on-the-tailnet) |
| `files` | no | Settings files it needs before its first start (see [Starting files](#starting-files)) |
| `stopSeconds` | no | How long the app may take to stop, 1 to 600 seconds (see [Time to stop](#time-to-stop)) |

### Needing a newer CirrusUX

CirrusUX refuses fields it doesn't know, so a definition that uses a field
added in a later release would fail to read on an older CirrusUX, with a
parse error that doesn't say why. No definition needs `minVersion` yet: it
is for fields added once CirrusUX is in use. Before
reading anything else, every CirrusUX looks at `minVersion` alone. An older
one lists the app as **Needs CirrusUX 1.2.0**, can't install or update to
it, and says: "This app needs CirrusUX 1.2.0 or newer: run sudo
cirrusux-setup upgrade on the server." A CirrusUX that is new enough reads
the definition as usual, and it is still checked strictly.

A definition without `minVersion` is read by every version, so leave it out
unless you need it. `cirrusstore index` copies `minVersion` into the app's
index entry, so an older panel can list the app without reading its
definition. The tool can only sign a definition for its own version or
older: use a `cirrusstore` at least as new as the `minVersion` you set. The
check on the signature, the source, the expiry and the serial is the same
either way and always comes first.

### Time to stop

A container is asked to stop, and ended by force if it is still running
after 10 seconds. An app that has to finish a write or close a database
first can ask for more:

```json
"stopSeconds": 60
```

- It counts for every container of the app, and whenever CirrusUX, the
  server's shutdown or an update stops it. It is a limit, not a wait: an app
  that stops sooner is done sooner.

## The image

| Field | Required | What it is |
|---|---|---|
| `image` | yes | Registry and name, no tag: `docker.io/syncthing/syncthing`, `ghcr.io/owner/name` |
| `tag` | yes | An exact release, e.g. `2.1.7`. Never `latest` |
| `digest` | yes | `sha256:` and 64 hex digits: the digest of that tag's manifest (for multi-arch images, its image index) |

The image always runs as `image:tag@digest`, so the tag can't move under
you. To find the digest of a tag:

```bash
skopeo inspect --raw docker://docker.io/syncthing/syncthing:2.1.7 | sha256sum
```

Updates (the Updates page) offer newer tags of the same shape as this one:
the same suffix (`-alpine` stays `-alpine`), and never betas, release
candidates or dev builds. So pin a plain release tag. The version numbers
must rise: a rebuild of the same version (`-ls5` after `-ls4`) isn't
offered, because some publishers restart their build counter.

## Ports

At least one. Each:

| Field | Required | What it is |
|---|---|---|
| `name` | yes | A unique lowercase word, e.g. `web` |
| `container` | yes | The port inside the container |
| `host` | yes | The suggested port on the server, 1024–65535; the owner can change it before installing |
| `protocol` | no | `tcp` (the default) or `udp` |
| `same` | no | `true` if the port inside the container must be the one on the server, whatever the owner picks. Tell the app with `{{port:name}}` (below). For apps that check the address they are opened at, or tell others their port: qBittorrent does both |
| `https` | no | `true` if the app serves HTTPS itself on this port, so its tile opens `https://` |
| `main` | no | The port the app's tile opens. At most one; without one, the first port |

Ports are published on every address unless the server sets `APPS_BIND`.
The firewall module keeps them closed to everything but the LAN and the
tailnet, and the containers' own addresses with them.

### An HTTPS address on the tailnet

The owner can give an app an address such as
`https://homeserver.example.ts.net:8444`, when installing it or later under
**Settings**. Tailscale on the server (`tailscale serve`) holds the
certificate and passes requests on to the app's main port. A definition
needs nothing for it. An app that must know its own address gets it with
`{{url:name}}`, with the name of its main port:

```json
"env": [{ "name": "PUBLIC_URL", "value": "{{url:web}}" }]
```

- The value has no slash at the end. While the app has no HTTPS address, a
  variable that is only `{{url:web}}` is left out. The app restarts with the new value when that changes.
- The app gets plain HTTP with the original `Host`, and `X-Forwarded-Proto`,
  `X-Forwarded-For` and `X-Forwarded-Host`. WebSockets work.
- The server needs Tailscale with MagicDNS and HTTPS certificates switched on
  for the tailnet. Certificates put the server's full name in public
  certificate logs.
- Only the tailnet reaches it. CirrusUX never uses Tailscale Funnel, and
  leaves alone any port that something else already serves.
- All apps and the panel share the server's name, and browsers send cookies
  to every port of a name. Apps can therefore see each other's HTTPS
  cookies. The panel protects its own: while an app has such an address, a
  password isn't accepted at that name. Signing in with Tailscale, or at the
  server's address on your network, works as before.

An app that doesn't work over plain HTTP says `"needsHTTPS": true`. Where the
server can give it an HTTPS address, the panel and the setup wizard then start
with one, and the owner can still turn it off.

An app behind this address sees the server's side of its own network as the
sender, with the visitor's address in `X-Forwarded-For`. Some apps refuse that
until they are told whom to trust. Podman's networks are in `10.88.0.0/15` and
Docker's in `172.16.0.0/12` or `192.168.0.0/16`; devices on a tailnet are in
`100.64.0.0/10`. Try a new app through its HTTPS address too.

### Closing the port to the network

With **Close its port to the network**, the main port is published on
`127.0.0.1` only. With an HTTPS address, that is then the one way in. Without
one, only the server itself and apps on the same private network reach the
app. Its other ports stay as they are.

## Volumes

Each:

| Field | Required | What it is |
|---|---|---|
| `name` | yes | A unique lowercase word |
| `path` | yes | Where it's mounted in the container: a clean, unique absolute path, not `/`, of letters, digits and `. _ / @ + -` (no spaces, no `:`) |
| `kind` | yes | `config`, `data`, `cache` or `media` (below) |
| `writable` | no | Media only: mount it read-write. Without it, media is read-only |
| `label` | no | Media only: what the owner is asked for, e.g. "Music folder" |

| Kind | Lives in | Backed up before an update | Kept when the app is removed |
|---|---|---|---|
| `config` | `APPS_DIR/<id>/<name>` | yes | yes, in the archive |
| `data` | `APPS_DIR/<id>/<name>`, or the same on [another disk](#data-and-cache-on-another-disk) | yes | yes, in the archive |
| `cache` | as `data` | no | yes, in the archive |
| `media` | a folder the owner picks, inside `APPS_MEDIA_ROOTS` | no | untouched |

Media is read-only unless the app has to write there (a sync folder, a
download folder). Ask for `writable` only then. The owner picks the folder.
One that doesn't exist is made at the install, for the apps' user
(`cirrusux-apps`). One that does is left as it is: if that user can't read
it, or can't write where the app has to, the install is refused and says so.
A folder on a disk that isn't mounted is refused too, so an app never fills
the system disk by mistake.

A media folder that is a link, or is reached through one, must still end up
inside `APPS_MEDIA_ROOTS`: another app that can write there could otherwise
lead this one to any folder on the server. That is checked at each install,
update and change of settings, and again whenever the app starts: from the
panel, at boot and after a crash. An app that is refused stays off, and
`journalctl -u cirrusux-<id>` says which folder. Put the folder back, or name
where it leads in `APPS_MEDIA_ROOTS`, then start it at a terminal (the panel
can't, as a refused app has no container):

```sh
sudo systemctl reset-failed cirrusux-<id>   # systemd may still be holding it back
sudo systemctl start cirrusux-<id>
```

With `APPS_RUNTIME=docker`, Docker itself starts apps at boot and after a
crash, and doesn't look: only the panel's own starts are checked.

### Names for media folders

The owner sets one folder for each kind of media (below), and a `media`
volume with one of these names starts from it:

| Name | For | Suggested |
|---|---|---|
| `media` | Films and series, or everything | the first media folder itself |
| `data` | Apps that download **and** file away: one folder that holds both, so a finished file moves without being copied | the first media folder itself |
| `music`, `books`, `audiobooks`, `podcasts`, `photos` | That kind | a folder of that name in it |
| `sync` | Folders kept in sync | `sync` in it |

Any other name gets a folder of that name.

### Storage for new apps

**CirrusStore → Storage for new apps** holds the owner's choices: a folder
for each kind above, and the disk for apps' data and for their cache. Every
install starts with them, from the panel, the setup wizard, the command line
tool or a connected AI app, and each can still be changed at the install.
Installed apps keep what they have.

### Data and cache on another disk

Apps' settings are always in `APPS_DIR`. Data and cache may be on another
disk that root has offered:

```sh
sudo nano /etc/cirrusux/host.env    # APPS_PLACES="/mnt/big/cirrusux-apps"
sudo cirrusux-setup apply apps
```

- Such a folder is root's alone, as is every folder above it, and it isn't
  inside a media folder. Setup makes it and checks it.
- An app's folder there is `<place>/<id>/<name>`. What is set aside from it
  (before an update, or when the app is removed) goes to `.archive` on the
  same disk, and shows on the Storage page with the rest.
- With Podman, an app waits for its disks at boot.
- The nightly backup takes such a folder only if `BACKUP_PATHS` names it.
  The card and the app's page say when it doesn't.
- The disk is picked at the install. An installed app can't be moved to
  another one yet.

## Devices

Optional. Only these are allowed: `/dev/dri` (graphics, for video
transcoding) and `/dev/snd` (sound), or a path under either, and numbered
USB serial ports, `/dev/ttyUSB0` or `/dev/ttyACM0` (USB radios and serial
devices).

| Field | Required | What it is |
|---|---|---|
| `path` | yes | The device, e.g. `/dev/dri` |
| `why` | yes | Shown to the owner: what the app does with it |
| `optional` | no | The owner can switch it off before installing; it's off unless they switch it on |
| `hostGroups` | no | Host groups the container joins to use it, e.g. `["render", "video"]` |

## Environment

Each variable has either a fixed `value` or a list of `choices`, not both.

| Field | What it is |
|---|---|
| `name` | A unique `UPPER_CASE` name |
| `value` | A fixed value, one line. May use `{{tz}}` (the server's time zone), `{{uid}}` and `{{gid}}` (the apps' own user), `{{secret:name}}` (below), and `{{port:name}}`: the port of that name as the owner picked it, and `{{url:name}}`: the app's HTTPS address (below) |
| `choices` | The values the owner can pick from |
| `default` | With `choices`: which one is picked first; must be one of them |
| `label` | With `choices`: what the owner is asked |

There is no free-text variable, and nothing the owner types is a secret:
an app that needs an admin password should ask for it on its first visit
(say so in `notes`). For one that can only be given its password from
outside, the server makes it ([below](#a-password-to-sign-in-with)).

### Generated secrets

`{{secret:name}}` in a `value` is a password the server makes itself: 40
random letters and digits, made when the app is installed. Use it for a
secret nobody needs to know, such as the password between an app and its
own database, or a key the app signs its sessions with.

```json
{ "name": "DB_PASSWORD", "value": "{{secret:db}}" },
{ "name": "DATABASE_URL", "value": "postgres://app:{{secret:db}}@db/app" }
```

- The name is yours: lower-case letters, digits, `-` and `_`, up to 31
  characters. Every `{{secret:db}}` in one app is the same value; another
  app's `db` is a different one.
- The value stays the same through updates, changed settings and a rollback,
  so the data made with it still opens.
- It is kept encrypted in `/var/lib/cirrusux/app-secrets/<id>.json`, for
  root only, and the system backup takes it ([SECRETS.md](SECRETS.md)). It stays when the app is
  removed, because the archived folder is only usable with it.
- The panel never gets it: the preview shows `********`. The compose file
  or unit has a placeholder in its place and gets the value when the app
  starts, so start such an app from CirrusUX, not with `docker compose up`.
  The Vault page lists it by name only.

### A password to sign in with

`login` says that one of those secrets is the password the owner signs in
to the app with. The panel shows it to them once, after the install, and
never again. **New password…** on the app's page makes another and restarts
the app.

```json
"env": [{ "name": "WEB_PASSWORD", "value": "{{secret:web}}" }],
"login": { "user": "admin", "secret": "web" }
```

| Field | Required | What it is |
|---|---|---|
| `secret` | yes | The name of the secret, which a variable must use |
| `user` | no | The name to sign in with. Leave it out if the app asks for a password only |
| `length` | no | How long to make the password, 8 to 40; 24 if left out. Only set it for an app that takes no more |

- Use it only if the app reads the password each time it starts. An app that
  stores it at its first start would keep the old one.
- An install makes a new password, also over an archived folder.
- Some apps print the password when they start. The Logs page shows
  `********` there; the container runtime's own log still has it.
- An older CirrusUX can't read a definition with `login`.

### Starting files

Some settings can only be made in the app's own settings file. `files` gives
the app such a file before its first start:

```json
"files": [
  {
    "volume": "config",
    "path": "sabnzbd.ini",
    "lines": ["[misc]", "complete_dir = /data/downloads/complete", "host_whitelist = sabnzbd, {{hosts}}"]
  }
]
```

| Field | What it is |
|---|---|
| `volume` | One of the app's own `config` or `data` volumes. Not a media folder, and not a service's |
| `path` | Where in it: plain names with `/` between them |
| `lines` | The file's text, a line each. `{{tz}}`, `{{uid}}`, `{{gid}}`, `{{port:name}}` and `{{url:name}}` work as in a variable |

- It is written once, at the install, and only if it isn't there. From then on
  it is the app's: updates and changed settings leave it alone.
- `{{hosts}}` is what the server is called, on the network and the tailnet,
  with commas between: `homeserver, homeserver.example.ts.net`. For apps that
  refuse names they don't know.
- `{{random:28}}` is that many random letters and digits, 16 to 128, made as
  the file is written. It is for a key the app keeps in this file anyway, such
  as qBittorrent's API key. CirrusUX keeps no copy, and the preview shows
  `********`.
- `{{secret:name}}` is refused: the file is plain text.
- The preview shows the files under what an install writes.
- Prefer a variable where the app has one: it can still change later.

### The apps' user

Files should belong to the apps' user, so apps that share a folder can use
each other's. Use `runAsUser` for an image that runs as any user, or
`{{uid}}` and `{{gid}}` for one that takes `PUID` and `PGID`. If such an
image also takes `UMASK`, set it to `002` where the app writes media. An app
that changes from root to the apps' user in a newer definition is given its
own files at the update.

The owner picks from `choices` when installing, and can change the pick
later: **Settings** on the installed app's page restarts it with the new
choices, ports and folders, on the same version and data. So a choice such
as "Allow new accounts" can be open for the first visit and closed after.

## Running it

| Field | What it is |
|---|---|
| `runAsUser` | `true` runs the container as the apps' own user instead of the image's default. Use it for images that run as any user; images that take `PUID`/`PGID` use those instead |
| `check` | How an install or update knows the app is up: `{"port": "<port name>", "path": "/health"}`, an HTTP GET that must answer (a plain path: letters, digits and `. _ ~ / ? = & % @ + -`). Without it, the container running is enough. An update whose check fails is rolled back by itself, so give one wherever the app has a health or status URL |

With Docker, its log is kept to a size (the `local` log driver); Podman's goes
to the server's journal.

Every container restarts unless stopped, and carries the labels
`io.cirrusux.app` and `io.cirrusux.version`.

## Apps that work together

Each app has a network to itself, and with the firewall on, a container
can't reach another app by the server's own address. Apps that have to talk
to each other name the same `network`, a lower-case word:

```json
"network": "media"
```

They then reach each other by `id`, on the port **inside** the container:
Sonarr finds qBittorrent at `http://qbittorrent:8090` and SABnzbd at
`http://sabnzbd:8080`. Say so in `notes` if the owner types it there.

- Only the main container joins; an app's `services` stay on their own
  network.
- A network belongs to its source. The official catalogue's apps and the
  built-in ones share theirs; an app from another source, or one of your
  own, that names `media` gets that source's own `media`, and doesn't
  reach the official apps on theirs.
- Every app on a shared network can reach every port of the others on it,
  published or not. Use one network for apps that need each other, and none
  for an app that doesn't.
- The official catalogue has one, `media`: the Arr apps, their download
  apps, Seerr and Jellyfin.

### Links CirrusUX makes itself

After an install, the official catalogue's download apps are linked through
their own APIs, whichever came first:

| App | Is linked to |
|---|---|
| Sonarr, Radarr, Lidarr | qBittorrent and SABnzbd, as download clients |
| Prowlarr | Sonarr, Radarr and Lidarr, as apps that get its indexers |
| Bazarr | Sonarr and Radarr |
| Seerr | Sonarr and Radarr, with the quality profile HD-1080p. Seerr restarts for it |

- **The links are yours to change.** A later update or change of settings only
  renews the address and the key. A link you delete, or turn off in Bazarr,
  stays that way until one of the two apps is installed again. One you made to
  another server is left alone.
- **The library folder.** Sonarr, Radarr and Lidarr get `series`, `films` and
  `music` in the Media and downloads folder, or the one that is there under
  another usual name (`TV`, `Movies`). Where there are two such folders, or
  others CirrusUX doesn't know, it sets none: pick yours in the app.
- **Removing an app** takes away the links the others have to it, and the
  indexers Prowlarr gave them.
- **A link that fails doesn't fail the install.** The job says which one and
  why. It is tried again at the next update or change of settings of either
  app.
- **No sign-in is made for you.** Each app's own account, Prowlarr's indexers,
  the Usenet provider in SABnzbd and Seerr's first sign-in with Jellyfin stay
  yours to do.
- The API keys stay in the apps' own settings. CirrusUX reads one when it
  makes a link, and keeps only the list of links
  (`/var/lib/cirrusux/app-links.json`).
- Apps from other sources, and your own, are never linked, whatever their id.

The apps and their APIs are in `internal/applink`; a definition can't ask for
a link.

## Several containers

An app that needs a database or a worker of its own lists them in
`services`. [examples/immich.json](examples/immich.json) is a whole one.

No app in CirrusStore's catalogue uses this yet: each of them is one
container. It is there for apps of [your own](#your-own-images) and for
publishers, and the tests install, update and remove such an app.

```json
"services": [
  {
    "name": "db",
    "image": "docker.io/library/postgres", "tag": "19.1", "digest": "sha256:…",
    "volumes": [{ "name": "db", "path": "/var/lib/postgresql/pgdata", "kind": "data" }],
    "env": [
      { "name": "PGDATA", "value": "/var/lib/postgresql/pgdata" },
      { "name": "POSTGRES_PASSWORD", "value": "{{secret:db}}" }
    ]
  }
]
```

| Field | What it is |
|---|---|
| `name` | A lower-case word, unique in the app and not its `id`. The other containers reach it under this name, as in `db:5432`. Its container is called `<id>.<name>` |
| `image`, `tag`, `digest` | As for the app's own image: an exact version and its digest |
| `command` | Arguments in place of the image's own, one per entry, without `$` |
| `volumes` | Folders inside the app's own folder: `config`, `cache` or `data`. A volume's name is unique in the whole app |
| `env` | Fixed values, with the same placeholders. The same `{{secret:db}}` is the same value in every container of the app |
| `runAsUser` | As above |
| `shmMB` | The size of `/dev/shm`, up to 4096: PostgreSQL may need more than the usual 64 |

- The app's containers share a network nobody else is on. Services publish
  no port, and get no device and no media folder; only the main container
  does.
- They start before the main container, but nothing waits until they are
  ready: it must try again by itself, as most apps do.
- They are one app: installed, updated, stopped for a backup, rolled back
  and removed together. An update always comes as a newer definition with
  every version in it, never as a newer tag of the main image alone.
- At most 8. The built-in catalogue has none; such apps come from a CirrusStore source, or are your
  own.

## Your own images

The panel can also run an image no catalogue has. Nobody has checked or
signed such an app, so it is off until root allows it on the server:

```sh
sudo nano /etc/cirrusux/host.env    # APPS_OWN=yes
sudo cirrusux-setup apply apps
```

CirrusStore then has a **Your own image** button. Give the image, its exact
version, its port, the folders to keep and its settings, or paste a whole
definition written as this page describes, such as
[examples/immich.json](examples/immich.json). The gateway asks the image's
registry for the digest of that version, and you see the exact file before
you confirm.

- It has the same limits as every app: its own folder, the media folders
  you name, no privileges, no host network. The root helper checks the
  definition again, and takes it only while `APPS_OWN=yes`.
- With `APPS_OWN=yes`, someone who gets into your panel can run any image
  within those limits. Without it they can only install signed apps.
- Settings you type are part of the definition and show in the panel. For a
  password only the app needs, use `{{secret:name}}`.
- **Edit** on the app's page changes it: it is backed up, restarted, and
  goes back by itself if it doesn't start. **Check for updates** looks for
  newer versions of a single image; an app with several containers is
  updated by editing the versions and digests in its definition.
- Its id can't be one of the built-in apps'.
- Turned off again, the ones installed keep running, and can be updated to
  a newer version and removed, but not edited.

## Private images

An image that isn't public needs a sign-in to its registry. Add it on the
server; the panel can't, and never sees the token:

```sh
sudo cirrusux-helper registry add ghcr.io/owner/app USER
sudo cirrusux-helper registry list
sudo cirrusux-helper registry remove ghcr.io/owner/app
```

It asks for the token without showing it, or reads one line that is piped
in, tries it with the registry, and keeps it only if it works.

- The sign-in is for that image and the ones under it, no others:
  `ghcr.io/owner` covers everything of that owner's. The closest one is used.
- Give it a token that can only read packages. On GitHub that is a classic
  token with `read:packages` and nothing else.
- It is encrypted on the disk ([SECRETS.md](SECRETS.md)). While an image
  downloads it is in a file for root in `/run`, which is memory. It only goes
  to the registry and the token service that registry named when you added it.
- The server looks up a private image's versions itself, so checking for
  updates needs it awake. Other images are looked up without it.
- When a token expires, CirrusStore's **Private images** says that the
  registry refused it. Add a new one the same way. Apps that run already keep
  running.
- It works with every registry that takes a name and a token or password:
  GitHub, GitLab, Docker Hub, Quay, or one of your own over HTTPS.

## Adding an app

1. Write `<id>.json`, with the newest stable tag and its digest.
2. Check it: `cirrusstore sign` refuses a definition with any problem, in
   plain words. For a built-in app, `go test ./internal/catalogue` checks
   every file in `internal/catalogue/apps/`.
3. Install it on a test machine, open it, then update or remove it, and
   check its folders are where this page says.
4. For the official catalogue, send it as a pull request to its repository,
   saying which tag you tested.

## The signed catalogue

A catalogue is a folder of static files, served over HTTPS as it is:

```
index.json        index.json.sig
apps/<id>.json    apps/<id>.json.sig
```

Each `apps/<id>.json` is an **envelope** around one definition:

```json
{
  "source": "cirrusstore",
  "serial": 3,
  "expires": "2027-05-01T00:00:00Z",
  "app": { "id": "syncthing", "name": "Syncthing", "...": "..." }
}
```

`index.json` lists the apps with their serials, names, groups and icons,
under its own `source`, `serial` and `expires`. Each `.sig` file is an
Ed25519 signature of the exact bytes of its file, in base64. A server
accepts a file only when:

- the signature matches a key it trusts for that source;
- the file's `source` is the source it was fetched from, so one
  publisher's signed file can't be passed off as another's;
- it hasn't expired; and
- its serial is no older than the one it has already seen (the index's,
  and an installed app's), so an old file can't be replayed.

An envelope can be at most 8 KB, since it travels to the server with the
install request. `app` is checked exactly like a built-in definition: a
field CirrusUX doesn't know is refused.

### Serials

An app's serial goes up by one each time its definition changes: a new tag,
a port, a variable. An installed app whose source has a higher serial shows
on the Updates page as a **new definition**; updating moves it to the new
definition (backed up first, and rolled back if its check fails), and the
server records which source, serial and definition it runs. Updates,
rollback and removal use that recorded definition, so an app keeps working
when its source drops it or goes away. Tag-only updates from the registry
still appear as before, also for an app no catalogue lists any more.

A newer definition keeps the owner's choices that it still has, and drops
the rest. If it adds a folder to choose, the update asks for it. If the
app already runs a later version than the definition pins (taken from the
registry), that version stays: an update never goes back.

### Updates

The update check offers one major version at a time: the newest release
of the major version installed, then the newest of the next one. Some
apps refuse to start on data from two major versions back.

An update stops the app, copies its settings and data aside, and starts
the new version. It is refused beforehand if the disk has no room for the
copy.

After an update the Updates page offers two ways back. **Back with old
data** is the one to use: it puts back the copy from just before the update,
so the old version gets data it can read. What was added since goes to the
archive, and undoing it brings that back. The copy holds the app's settings
and data, not its cache or your media folders. The choice is there until the
next update, or until you delete the copy from the archive.

**Back to** the version before keeps today's data. That may not work: a new
version often changes its data, and the old one then can't read it. The page
and the dialog say so. CirrusUX only checks that the old version starts and
answers, so look at the app afterwards.

### Removing

**Remove** stops the app and moves its folder to the archive, where it stays
until you delete it on the Storage page. The panel has no undo for it:
installing the app again starts it empty, and putting the archived folder
back in its place needs a terminal.

The index has its own serial, one up each time it's rebuilt.

### Expiry

Signatures expire (180 days by default), so a catalogue that stops being
maintained stops offering apps instead of offering stale pins forever. An
expired source shows as **expired** in the panel's Sources card, and its
apps can't be installed until the publisher re-signs. Installed apps keep
running. Re-sign well before the date: `cirrusstore sign` on unchanged
definitions keeps their serials and only moves the expiry.

## The publisher tool

`cirrusstore` uses only Go's standard library (`go build ./cmd/cirrusstore`,
or `bin/cirrusstore` in a release):

| Command | What it does |
|---|---|
| `cirrusstore keygen -name NAME` | A new key pair: `NAME.key` (mode 600; keep it offline) and `NAME.pub` |
| `cirrusstore sign -key NAME.key DEF.json…` | Wraps each definition in a signed envelope in `apps/`, keeping the serial if it's unchanged and adding one if not |
| `cirrusstore index -key NAME.key` | Lists `apps/` in a new signed `index.json`, one serial up |
| `cirrusstore fromssh -name NAME KEY.pub` | Prints the CirrusStore public key for an OpenSSH Ed25519 public key |
| `cirrusstore verify -pub NAME.pub DIR` | Checks a folder the way a server will, including that the index and the envelopes agree |
| `cirrusstore newest [-write] DEF.json…` | Asks each definition's registry for the releases after its pin, by the rule the panel's update check uses, and prints the steps and the newest one's digest. `-write` puts that tag and digest in the file; try the new version before you sign it |

`-source` names the source (default: the key's name), `-days` sets the
expiry (default 180), and `-dir` the catalogue folder (default `.`).

### Signing with an SSH agent

`sign` and `index` can leave the signing to an SSH agent, such as the one in
a password manager, so the key is never a file. Give `-agent` instead of
`-key`, and `-pub` for the key to sign with:

```bash
cirrusstore sign  -agent -pub cirrusstore.pub -dir site defs/*.json
cirrusstore index -agent -pub cirrusstore.pub -dir site
```

The agent is the one at `$SSH_AUTH_SOCK`. The key must be an Ed25519 key,
and the agent must offer it, or nothing is signed. Ed25519 signatures are
the same whoever makes them, so servers see no difference. The tool checks
each signature against `-pub` before it writes it. An agent may ask its
owner to approve each signature, and `sign` and `index` ask once per file.

An existing signing key (`NAME.key`) isn't an SSH key file, and the tool
can't load it into an agent. Its seed is a standard Ed25519 seed, so it can
be turned into an OpenSSH key by other tools; the public key stays the
same, `-pub` is the `NAME.pub` already published, and no release is needed.
Otherwise, to move to an agent, make an Ed25519 key in it, turn
its public half into a CirrusStore key with `cirrusstore fromssh`, and add
that line to `internal/store/official.pub` in a release: a source may have
several keys, and a file is accepted if any of them signed it. Only sign
with the new key once the servers you care about run that release, because
an older one has never heard of it and would refuse the files. The old key
can be dropped in a later release.

## Hosting your own source

Any static HTTPS host works (GitHub Pages, a bucket, a plain web server).
The source's name is the one in your key and every file (lowercase letters,
digits and `-`; `cirrusstore` and `built-in` are taken).

To check it first, open **Add a source** in the Store's Sources card and
give the catalogue's URL and `friends.pub` (the whole line, or just its last
field). The gateway fetches the catalogue once and checks every file
against that key, as **Check for new apps** would. It lists the apps it offers,
marks any that would be left out (a bad signature, a definition CirrusUX
refuses, such as one asking for privileged mode or host networking) or that
clash with an app id you already have, and shows the key's fingerprint and
the exact `STORE_SOURCES` entry to use. Nothing is cached, and nothing
changes on the server.

To trust it, the server's owner adds it to `host.env` and runs the store
module:

```bash
# host.env
STORE_SOURCES="friends|https://apps.example.org/catalogue/|<last field of friends.pub>"
sudo cirrusux-setup apply store
```

That writes `/etc/cirrusux/store.d/friends.source` (root, mode 644). The
panel lists the source with its key's fingerprint (`SHA256:…`): compare it
with the one `cirrusstore keygen` printed for you, over a channel other
than the one the key came by. The panel can check a source but can't add
one; only root on the server can. To drop a source, take it out of
`STORE_SOURCES` and apply the store module again (a dated copy of its file
stays).

App ids are unique across sources. If yours has an id that a built-in or
official app already uses, CirrusStore shows yours as unavailable, with the
reason, and the other one wins. Choose distinct ids (`friends-navidrome`
rather than `navidrome`).

## The official key

The official catalogue's public key is built into CirrusUX
(`internal/store/official.pub`); its signing key is kept offline by the
maintainers, and only the public half is ever in the code. With no key in that file, the
official source is listed but never fetched. `STORE_OFFICIAL=no` leaves
it out altogether.

The official catalogue is made in its own repository,
`asafelobotomy/cirrusstore`: its `defs/` are signed into `site/` with
`scripts/sign.sh` and published with `scripts/publish-site.sh`. It holds
the built-in apps and more.

The built-in definitions stay in the binaries as the offline fallback. An
official definition with the same id replaces the built-in one once the
catalogue has been checked.

## Apps that write to the media

tinyMediaManager and Picard rename and tag files in place, so their media
is `writable`. Both images start as root and then drop to `USER_ID` and
`GROUP_ID`, set to the apps' user (`{{uid}}`, `{{gid}}`). With
`APPS_MEDIA_UID` and `APPS_MEDIA_GID` set to the media's owner, that user
is the owner, so nothing needs a `chown`. `UMASK=0002` keeps new files
group-writable, which suits media folders shared through a group with
setgid directories (mode `2775`). Neither has a password of its own (each is
a desktop in the browser), and each has an update check to switch off by
hand; their `notes` say where.

## Checked plugins

| App, tag | Plugin | Result | Checked |
|---|---|---|---|
| Jellyfin `12.4.20261026-211555` (server 12.4.0) | Trakt 33.0.0.0 (target ABI 12.1.0.0), from Jellyfin's stable repository | Loads: the log shows `Loaded plugin: Trakt 33.0.0.0`, its status is `Active`, no warnings or errors, and the server reports `Healthy` | 3 Nov 2026, rootless Podman, a fresh config with the plugin's zip unpacked in `plugins/Trakt_33.0.0.0` |

CirrusUX never installs or changes Jellyfin plugins: install Trakt from
Jellyfin's own Dashboard → Plugins → Catalog. After an update to a new
Jellyfin tag, its log says whether each plugin loaded.
