# The command line tool

`cirrusux` does from a terminal or a script what the panel does, except
change who signs in. It talks to the panel's own address, never to the
server behind it, so it works wherever the panel opens.

```sh
cirrusux login https://homeserver.example.ts.net
cirrusux status
cirrusux apps restart kavita
```

## Getting it

Setup installs it as `/usr/local/bin/cirrusux`. It is a single file with
no settings to install: for another Linux computer with the same kind of
processor, copy it there, or take `bin/cirrusux` from a release's bundle.
There are no downloads for macOS and Windows yet; `go build ./cmd/cirrusux`
makes one from the source.

## Signing in

`cirrusux login ADDRESS` opens a page of the panel's in your browser. Sign
in if it asks, choose what this computer may do, and press **Let it in**.
The browser has to be on the same computer.

| May | |
|---|---|
| **Full access** | Everything below |
| **View only** | See status, apps, backups, repositories, builds and activity. No logs, files, code or conversations, and no changes |

For a computer without a browser, or a script, open **Settings → Command
line** in the panel and press **New key**. Then either

```sh
cirrusux login ADDRESS --key          # paste the key when it waits
CIRRUSUX_URL=ADDRESS CIRRUSUX_TOKEN=KEY cirrusux status
```

Don't put a key on the command line itself: others on that computer can
see it there.

**The local address** (`https://homeserver:8443`) has a certificate that
CirrusUX made itself. The tool shows its fingerprint and asks whether it is
the right one. Compare it with **Settings → Command line**, opened at that
address. It accepts only that certificate from then on. In a script, give
it with `--fingerprint`, or as `CIRRUSUX_FINGERPRINT`.

**Several servers:** sign in to each, then `cirrusux servers` lists them,
`cirrusux servers use NAME` picks the usual one, and `--server NAME` picks
one for a single command.

A computer that signed in stays so until it hasn't been used for 30 days.
`cirrusux logout` removes its key. You can also remove it, or change what
it may do, in **Settings → Command line**; both take hold at once.

## Commands

| Command | |
|---|---|
| `status` | How the server is doing |
| `apps`, `apps start\|stop\|restart NAME` | The apps' containers |
| `backup`, `backup run [--wait]` | The backups, or start one |
| `wake [--wait]`, `sleep`, `awake 30\|120\|forever\|off` | Power |
| `logs NAME [--lines N]` | An app's recent log |
| `activity [--limit N]` | What was changed lately |
| `actions [ACTION]` | Every action, or what one does and takes |
| `do ACTION [NAME=VALUE…]` | Take any action by name |
| `api [METHOD] PATH [--data FILE]` | Call any of the panel's addresses |

`cirrusux help COMMAND` says more about one.

The two at the end reach what has no command of its own yet:

```sh
cirrusux actions git_create
cirrusux do git_create name=notes
cirrusux api /api/git/repos
```

## Before it changes something

It says what will happen and whether that can be undone, and asks. When it
can, it prints the command that undoes it. What you change is saved in
Activity, with the name of the key.

- `--yes` (`-y`) answers yes beforehand. Without a terminal to ask on, a
  change needs it.
- What can't be undone asks you to type the name of the thing instead.
  `--yes` isn't enough there: give the name with `--confirm NAME`.

## In scripts

`--json` prints JSON, and everything that isn't the result goes to
standard error. `--no-input` never asks. A command that starts something
waits until it has ended, except a backup and a wake, which go on by
themselves: add `--wait`.

| Exit code | |
|---|---|
| 0 | It worked |
| 1 | It was tried and failed |
| 2 | The command is wrong, or needs `--yes` or `--confirm` |
| 3 | This key may not do that |
| 4 | Not signed in |
| 5 | The server is asleep |

The JSON of `status` and `api` is the panel's own and can change between
releases.

## What it can't do

Stays in the panel, whatever the key may do: your account and how you sign
in, connected apps, the tool's own keys, the first setup, and creating Git
access tokens, because those would go on working after the key is removed.

## Keys

- A key works for `cirrusux` only: not for the panel's pages, connected
  apps or Git. Theirs don't work for it either.
- The panel keeps a hash of it. Your computer keeps the key in
  `~/.config/cirrusux/config.json` (macOS: `~/Library/Application
  Support/cirrusux`, Windows: `%AppData%\cirrusux`), which only your
  account there can read. Whoever has that file has the key: remove it in
  the panel if the computer is lost.
- With full access it can change the server as you can. Give scripts that
  only look a **View only** key.

## Behind a reverse proxy

The tool can't fill in your proxy's login page. If one signs people in for
the panel (Authelia, Authentik and the like), let these through without it:

- `/cli/api/` (and what is under it)
- `/cli/key`

The panel checks the tool's own key there and believes no sign-in header.
Keep `/cli/signin` and `/oauth/approve` behind the login: that is where you
say yes.

## For developers

`/cli/api/…` is the panel's `/api/…` with `Authorization: Bearer` and the
key. `internal/gateway/cli_needs.go` says which routes a key may use, and
`actions_about.go` explains the actions. When it refuses, the header
`X-Cirrus-Problem` says why: `signin`, `level`, `panel` or `asleep`. The
tool is `cmd/cirrusux`.
