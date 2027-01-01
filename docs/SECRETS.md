# Stored secrets

CirrusUX has to keep some keys, tokens and passwords, because it uses them by
itself: to copy a repository to GitHub, start an app's database, or send a
backup away at night. It never writes them to a disk unencrypted. Each is
locked (AES-256-GCM), with its own name bound in, so one can't be put in the
place of another.

What only has to be recognised is kept as a hash, which can't be turned back:
passwords for the panel, Git access tokens, sign-ins, and the keys of
connected apps and the command line tool.

## What is locked

| Where | What |
|---|---|
| `/var/lib/cirrusux-gateway` | Build secrets, tokens for copies to GitHub, model keys, webhook addresses and their secrets, the notice address, the secrets of two-step codes and connected apps, the key that signs builds, the terminal's SSH key, the AUR key (left out of the system backup), the local address's certificate key |
| `/etc/cirrusux/gateway.env`, `agent.env` | `CIRRUS_AGENT_TOKEN`, `ASSISTANT_API_KEY`, and a proxy's address if it has a password in it |
| `/etc/cirrusux/router.env` | `ROUTER_PASSWORD`, and `ROUTER_PROXY` if it has a password in it |
| `/var/lib/cirrusux/app-secrets` | The passwords made for apps, and when one was shown |
| `/var/lib/cirrusux/registries.json` | The tokens for private images |
| `/var/lib/cirrusux/backup-copy` | The SSH key or bucket key for backup copies |
| `/var/lib/cirrusux/passwords` | The token that reads Proton Pass. The copies there are encrypted with [age](https://age-encryption.org) to your backup key instead ([BACKUPS.md](BACKUPS.md#a-copy-of-your-password-manager)) |

A locked value looks like `sealed:1:<name>:<letters>`. The compose files and
units of apps have a placeholder where the password was. Build secrets on
their way to a step, an app's passwords while it starts, and the token for a
private image while it downloads are in files in `/run`, which is memory, for root or the build's own user only.

You can still write a value into an env file as it is. The next
`sudo cirrusux-setup apply` locks it, in the file and in its dated copies.

## The Vault

The **Vault** page lists every secret CirrusUX keeps: what it is for, what
uses it, and where to change it. Only the owner sees it, and only in the
panel, not from the command line or a connected app.

- **No value can be read back there.** To replace a secret, change it where
  it is used.
- **It is one list over three locks.** Each secret stays with the part that
  uses it, locked with that part's key (below). One store with one key would
  let whoever takes over the panel open them all.
- **An app's own password is shown once.** Some apps, such as Picard, need a
  password that CirrusUX makes. The panel shows it one time, when you ask for
  it after the install. The server first writes down that it was shown, so a
  page that is closed too early means making a new one, with **New
  password…** on the app's page.
- If a password says it was shown and you never saw it, make a new one and
  look at Activity: somebody else may have.
- **Proton Pass:** the Vault has the token that reads it. The copies of your
  passwords are locked to your backup key, which the server doesn't have, so
  neither the Vault nor CirrusUX can open them.

Apps' generated secrets are also taken out of the logs the panel shows, from
the moment an app starts to install. That covers the command line and
connected apps, which read the same logs. A secret is also found in hex and
in base64, as in a sign-in header. The log of an app with secrets is read by
root's helper, which takes them out: the agent's own account can't read such
a log as it is, and it can't read what a container was started with.

- **A change of password that was cut short**, by a power cut for example,
  leaves a password the app may not use. It isn't shown. **New password…**
  makes one that is.
- **When you remove an app**, its password for signing in is dropped. Its
  other secrets, such as a database's password, stay in the Vault marked as
  removed: the app's archived folder and its backups need them to run again.
  **Delete…** next to them removes them for good.

What "once" can't cover:

- **Whoever is root on the server** can open every secret, and Docker and
  Podman keep what a container was started with in their own records. An
  account you put in the `docker` group can read an app's password there
  (`docker inspect`). CirrusUX puts no account in that group.
- **The agent's own account** may ask the helper for the password, as it does
  for the panel. That marks it as shown, so it doesn't go unnoticed.
- **A try that got no answer** is written in Activity: the password may have
  been marked as shown without reaching you.

## The keys

Three parts have a key each: root's helper, the gateway and the agent. They
are in `/var/lib/cirrusux-keys`, for root only. How each is protected shows in
its file's name:

| File | Protection |
|---|---|
| `….tpm.cred` | Encrypted by systemd with the server's security chip (TPM) and its host key. A disk taken out of the server gives nothing away |
| `….cred` | Encrypted by systemd with the host key, a file for root in `/var/lib/systemd` |
| `….key` | A file for root, where systemd is older than 250, missing, or can't hand over credentials (some containers) |

Setup makes them and picks the best way that works. The services get theirs
from systemd when they start, so a program running as `cirrusux` elsewhere
can't read it from a file. The chip isn't asked about the firmware's state, so
a firmware or Secure Boot update doesn't lock you out.

## What this protects against, and what not

It helps when files leave the server: a copied folder, another tool's backup,
a file shown or sent by mistake. With a security chip also a stolen disk.

- **Someone who is root on the running server can still read everything.** The
  server opens its secrets with nobody there, so whoever controls it can too.
  Give tokens only the rights they need.
- Without a chip, someone with the whole system disk has the host key as well.
  Encrypt the disk if that matters to you.
- Docker and Podman write down what an app was started with, its passwords
  included, in folders of their own for root (`/var/lib/docker`,
  `/var/lib/containers`).
- Apps keep their own API keys in their own settings, as they are. CirrusUX
  passes them between the download apps when it
  [links them](APPS.md#links-cirrusux-makes-itself), and keeps no copy.
- Keys of other programs are theirs: the server's SSH host keys, Tailscale's
  state, the FTPS certificate's key, and a file you name in
  `CIRRUS_LOCAL_TLS_KEY`.

## Backups and a new server

Copied to another machine, the locked files are of no use without the keys,
and those only open on this one. So the [encrypted backup](BACKUPS.md) takes
the keys along as they are. A backup made with another tool doesn't have them.

On a new server, install CirrusUX, unpack the backup into an empty folder,
stop the services, copy the files back, then put back the keys:

```
sudo systemctl stop cirrusux-gateway cirrusux-agent
sudo cp -a /restore/here/etc/cirrusux/. /etc/cirrusux/
sudo cp -a /restore/here/var/lib/cirrusux/. /var/lib/cirrusux/
sudo cp -a /restore/here/var/lib/cirrusux-gateway/. /var/lib/cirrusux-gateway/
sudo cirrusux-setup restore-keys /restore/here
sudo systemctl start cirrusux-gateway cirrusux-agent
```

Your apps need their files and, with Podman, their units as well. Then start
the server again, and they start with it:

```
sudo mkdir -p /srv/cirrusux /etc/containers/systemd
sudo cp -a /restore/here/srv/cirrusux/. /srv/cirrusux/
sudo sh -c 'cp -a /restore/here/etc/containers/systemd/cirrusux-* /etc/containers/systemd/'
sudo reboot
```

Once it's back, run `sudo cirrusux-setup apply`, so the server follows the
restored settings, the backup key among them. As after an install, a firewall
or SSH change waits for you to confirm it.

Media folders and apps' data on other disks aren't in the backup unless you
added them to `BACKUP_PATHS`.

Do the same with `restore-keys` alone if a new mainboard or a cleared chip
means a key no longer opens: the services then don't start, and their log says
which key it is. Delete the unpacked backup afterwards.

If the keys are lost for good, enter the secrets again. The panel's Notices
page says when some can't be opened.

## By hand

`sudo cirrusux-helper keys …`, for root only:

| Command | What it does |
|---|---|
| `where PART` | How a part's key is protected, and its file. A part is `root`, `gateway` or `agent` |
| `make PART` | Makes its key, if it has none |
| `plain FILE` | Names the settings of an env file that aren't locked |
| `lock PART FILE` | Locks an env file's secrets, in the file and its dated copies |
| `seal PART NAME`, `open PART NAME` | The same for one value, from standard input to standard output |
| `export FOLDER`, `import FOLDER` | The keys themselves, unencrypted. Use a folder in `/run` |

A gateway without a key (installed without `cirrusux-setup`) can't
save or open a secret, and says so in its log.
