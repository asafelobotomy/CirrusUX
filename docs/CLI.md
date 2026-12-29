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

Setup installs it on the server as `/usr/local/bin/cirrusux`. For another
computer, download it from the
[latest release](https://github.com/asafelobotomy/CirrusUX/releases/latest),
from v0.16.0 on. It is a single file:
`cirrusux-cli-vX.Y.Z-SYSTEM-ARCH.tar.gz`, where SYSTEM is `linux`, `macos`
or `windows`, and ARCH is `arm64` for Apple silicon and other ARM
processors, `amd64` for the rest.

On macOS and Linux, with the version and file you need:

```sh
v=v0.17.0 f=cirrusux-cli-$v-macos-arm64.tar.gz
at=https://github.com/asafelobotomy/CirrusUX/releases/download/$v
curl -fLO $at/$f -fLO $at/SHA256SUMS
grep $f SHA256SUMS | shasum -a 256 -c      # Linux: sha256sum -c
sudo mkdir -p /usr/local/bin
sudo tar -xzf $f -C /usr/local/bin cirrusux
```

In PowerShell, in the folder you downloaded it to:

```powershell
Get-FileHash cirrusux-cli-v0.17.0-windows-amd64.tar.gz   # compare with SHA256SUMS
tar -xzf cirrusux-cli-v0.17.0-windows-amd64.tar.gz cirrusux.exe
.\cirrusux.exe login https://homeserver.example.ts.net
```

Apple and Microsoft haven't vetted these files. macOS stops one that a
browser downloaded: use `curl` as above. Windows may warn the first time.

`SHA256SUMS` is signed with the release key like the rest of a release:
`scripts/verify-release.sh vX.Y.Z` in a checkout checks everything.

## Signing in

`cirrusux login ADDRESS` opens a page of the panel's in your browser. Sign
in if it asks, choose what this computer may do, and press **Let it in**.
The browser has to be on the same computer.

| May | |
|---|---|
| **Full access** | Everything below |
| **View only** | See status, apps, backups, repositories, builds and Activity. No logs, files, code or conversations, and no changes. |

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

**Several servers:** sign in to each, then `cirrusux servers` lists them
by address, with the name each gave itself. `cirrusux servers use ADDRESS`
picks the usual one, and `--server ADDRESS` picks one for a single command.

A computer that signed in stays so until it hasn't been used for 30 days.
Signing in again at the same address replaces its key. A key made under
another address, or from another account on that computer, stays until you
remove it.
`cirrusux logout` removes its key. You can also remove it, or change what
it may do, in **Settings → Command line**; both take hold at once.

## Commands

| Command | |
|---|---|
| `status` | How the server is doing |
| `apps`, `apps start\|stop\|restart NAME` | The apps' containers |
| `backup`, `backup run [--wait]` | The backups, or start one. `--wait` waits until it has finished |
| `wake [--wait]`, `sleep`, `awake 30\|120\|forever\|off` | Power. On a server where sleep isn't set up, `sleep` and `awake` say so |
| `logs NAME [--lines N]` | An app's recent log |
| `activity [--limit N]` | What was changed lately |
| `files`, `store`, `updates`, `network` | [Below](#the-server) |
| `models`, `ask`, `chats` | [Below](#language-models) |
| `repos`, `repos create NAME`, `repos clone NAME [FOLDER]` | Git repositories |
| `pr`, `builds`, `releases`, `secrets`, `git` | [Below](#repositories) |
| `actions [ACTION]` | Every action, or what one does and takes |
| `do ACTION [NAME=VALUE…]` | Take any action by name |
| `api [METHOD] PATH [--data FILE]` | Call any of the panel's addresses |
| `completion bash\|zsh\|fish` | [Complete commands with Tab](#completing-with-tab) |
| `version`, or `--version` | The tool's version |

`cirrusux help COMMAND` says more about one.

The two at the end reach what has no command of its own yet:

```sh
cirrusux actions git_rename
cirrusux do git_rename name=notes to=journal
cirrusux api /api/git/trash
```

## The server

| Command | |
|---|---|
| `files`, `files PATH` | The drives, or what is in a folder. Paths on the server start with `/` |
| `files get PATH [--output FILE]` | Download a file |
| `files put FILE… PATH` | Upload files into a folder, or one file under a new name. It never replaces a file |
| `files folder PATH`, `files move PATH TO`, `files delete PATH` | Make a folder, move or rename, delete |
| `files deleted`, `files restore ID` | What was deleted, and put it back |
| `store`, `store show APP` | CirrusStore's apps, or one and its choices |
| `store install APP [NAME=VALUE…] [--wait]`, `store remove APP [--wait]` | Install or remove an app. Folders you leave out are your defaults for new apps; `data=/mnt/big/cirrusux-apps` picks the disk for that folder of the app. `tailnet-https=8444` gives it an HTTPS address on your tailnet, `server-only=on` closes its port to the network |
| `store change APP NAME=VALUE… [--wait]` | Change an installed app's choices. It restarts |
| `store sources`, `store check` | Where the apps come from, and look there for new ones |
| `updates`, `updates check` | The updates known, or look for new ones |
| `updates install APP… [--wait]` | Update these apps. `all` is every app, `system` the operating system, `cirrusux` the server's CirrusUX and `gateway` a separate gateway's |
| `updates back APP [--wait]` | Go back to the version before; also `cirrusux` and `gateway` |
| `updates back APP --old-data` | The same, with the app's data from before the update. What was added since goes to the archive |
| `network` | Addresses, DNS and Tailscale's settings |
| `network dns SERVER… [--search DOMAINS]`, `network dns off` | Set the DNS servers, or use the system's own |
| `network tailscale [dns=on\|off] [routes=on\|off]` | What the server takes from the tailnet |
| `network keep`, `network undo` | Keep a network change, or undo it now |

The file manager and network changes have to be switched on for the server
([FILES.md](FILES.md), [CONFIG.md](CONFIG.md)). A network change goes back
in two minutes unless you run `cirrusux network keep`.

```sh
cirrusux store show kavita
cirrusux store install kavita books=/srv/media/books web=5001 --wait
```

## Language models

| Command | |
|---|---|
| `ask TEXT [--model NAME]` | Ask a model. `ask -` sends what is on standard input |
| `ask TEXT --chat ID` | Go on with a conversation; `--chat last` with the newest |
| `chats`, `chats show ID`, `chats delete ID` | Your conversations, the same as in Chat |
| `models` | The models you can ask |
| `models find` | Look for model servers on your server |
| `models add KIND [ADDRESS] [--name NAME] [--model NAME,…] [--key] [--mine]` | Add a model server. It asks for the key if the kind needs one |
| `models test NAME`, `models remove NAME` | Try a connection, or remove it |
| `models use MODEL` | Use this model first |
| `models download MODEL` | Have Ollama download a model |

What a model suggests doing isn't done: `ask` prints the command for it.
`--mine` says that the model server is yours, on your own network, so it
gets the server's data unmasked, except passwords and keys
([CHAT.md](CHAT.md)).

## Repositories

`cirrusux repos clone NAME` clones a repository, and git signs in through
the tool there from then on. For clones you already have, or to use `git
clone` itself, run `cirrusux git setup` once: it adds the tool to your own
git settings for this server's address. `cirrusux git remove` takes it out.

Git never gets the tool's key. Each time it asks, the tool gets it a
password that works for git only, for an hour, and ends when the key is
removed or set to **View only**. Other password helpers aren't used for
this address, so none keeps it.

Inside a clone, the commands below are about that repository. Elsewhere,
or for another one, add `--repo NAME`.

| Command | |
|---|---|
| `pr [--all]` | Open pull requests, or all |
| `pr create [--title TEXT] [--body TEXT] [--base BRANCH] [--head BRANCH]` | Open one. It brings the branch checked out into the default one, and takes its title from the last commit |
| `pr show N`, `pr comment N TEXT`, `pr close N`, `pr reopen N` | One pull request |
| `pr merge N [--method merge\|squash\|forward] [--after-builds]` | Merge it, now or once its builds pass |
| `builds [--all]` | The builds of this repository, or of all |
| `builds run [--ref REF] [--pipeline NAME] [--wait]` | Build the default branch, or REF, as it is on the server |
| `builds show\|log\|again\|cancel\|files [BUILD]` | One build, or the newest. `log --follow` goes on until it ends; `files` downloads what it kept |
| `releases` | The releases |
| `releases create TAG [FILE…] [--ref REF] [--title TEXT] [--notes FILE] [--draft]` | Release, with these files. Without `--notes`, the notes are written from the commits |
| `releases show\|publish\|delete TAG`, `releases upload TAG FILE…`, `releases download TAG [FILE…]` | One release; `latest` works as TAG |
| `secrets`, `secrets set NAME`, `secrets remove NAME` | Values the builds can use. `set` asks for the value, or reads it from standard input with `--yes` |

`builds run --wait` prints the log and exits with 1 if the build doesn't
pass, so a script can go by it:

```sh
git push && cirrusux builds run --wait --yes && cirrusux releases create v1.4.0 --yes
```

`--output FILE` says where a download goes, `-` for standard output.
Without it a download never replaces a file.

## Completing with Tab

Add the line for your shell to its settings:

```sh
source <(cirrusux completion bash)     # ~/.bashrc
source <(cirrusux completion zsh)      # ~/.zshrc, after compinit
cirrusux completion fish | source      # ~/.config/fish/config.fish
```

It completes commands and flags, and asks no server for it.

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
waits until it has ended, except a backup, a wake, and installing, removing
or updating, which go on by themselves: add `--wait`.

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
  apps or, directly, Git. Theirs don't work for it either.
- The panel keeps a hash of it. Your computer keeps the key in its own
  password store: the keychain on macOS, the Credential Manager on Windows,
  and on Linux the desktop's keyring if `secret-tool` is installed
  (Debian and Ubuntu: `libsecret-tools`).
- It is never written to a file. Where there is no store, or nobody signed
  in to unlock it (a server, a scheduled script), make a key in the panel
  and give it in `CIRRUSUX_TOKEN`, with the panel's address in
  `CIRRUSUX_URL`. Let the script read it from wherever you keep secrets.
- Version 0.16 could leave a key in its settings file. The tool moves it
  to the password store the next time you use it, and warns if it can't.
- If the computer is lost, remove its key in the panel.
- With full access it can change the server as you can. Give scripts that
  only look a **View only** key.

## Behind a reverse proxy

The tool can't fill in your proxy's login page. If one signs people in for
the panel (Authelia, Authentik and the like), let these through without it:

- `/cli/api/` (and what is under it)
- `/cli/key`
- `/git/`, for git itself ([GIT.md](GIT.md))

The panel checks the tool's key or git's password there and believes no sign-in header.
Keep `/cli/signin` and `/oauth/approve` behind the login: that is where you
say yes.

## For developers

`/cli/api/…` is the panel's `/api/…` with `Authorization: Bearer` and the
key. `internal/gateway/cli_needs.go` says which routes a key may use, and
`actions_about.go` explains the actions. When it refuses, the header
`X-Cirrus-Problem` says why: `signin`, `level`, `panel` or `asleep`. The
tool is `cmd/cirrusux`.
