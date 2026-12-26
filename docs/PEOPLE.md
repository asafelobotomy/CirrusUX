# People: who may use the panel

Everyone who uses the panel has an account of their own, with a role and,
if you like, exceptions to it. You manage them on **Server → People**,
which only owners can open. The gateway checks what a person may do on
every request, so a hidden button is a convenience, not the protection.

These accounts are for the panel only. Logging in to the server itself
(SSH, SFTP, FTPS) is separate, on the **Accounts** page.

## Roles

| Area | Viewer | Member | Admin | Owner |
|---|---|---|---|---|
| Apps | Open them | Start and stop them | All: install, update, remove | All |
| Files | None | The folders you choose | All | All |
| Code | Look | Look, and change the repositories they made | All | All |
| Server | Look | Look | All | All |
| Terminal | No | No | Yes | Yes |
| People | No | No | No | Yes |

Each box can be changed for one person, on their row, and what a role
starts with can be changed for everyone who has it. An owner always has
everything. The last owner can't be removed or made something else.

A few things worth knowing:

- **Files: Look** shows names and sizes everywhere the file manager
  reaches, but opens and downloads nothing. With **Own**, each folder you
  choose is to read, or to read and change.
- **Server: Look** doesn't include the logs, which can hold a password some
  app printed.
- **Terminal** gives a shell as every server account that accepts the
  panel's key. Give it only to people you'd give that shell to.
- Everyone can wake a sleeping server and use the assistant, which is told
  only what that person may see.
- Activity shows a person what they did, and what others did in the areas
  they can see. Only owners see changes to people and sign-in rules.

Each person has their own Home page, theme and wallpaper, and signs in to
Git as themselves. An access token never does more than its owner may.

## Ways to sign in

- **Tailscale**, or your reverse proxy's own sign-in: nothing to type. An
  account is tied to one login, such as `sam@example.com`.
- **A password**, on the panel's local address (`CIRRUS_LOCAL_LISTEN`, see
  [INSTALL.md](INSTALL.md#without-tailscale-the-local-address)), with a
  6-digit code from an authenticator app if the rules ask for one. Adding
  the code gives eight recovery codes, each good once.

Add a person with **Add a person**. For a password, either type a first
one, which they must change, or make an invite link: it lets whoever opens
it choose the password, once, within 48 hours. Send it only to them.

When someone who isn't on the list opens the panel through Tailscale, they
see a page saying you have been asked, and you see their login on the
People page. Nothing is open to them until you let them in. You can switch
the asking off.

The rules for everyone are on the same page: which ways are open, who needs
a code, whether a password works only on the home network or on the
tailnet too, what follows five wrong tries, and how long a device a person
trusts stays signed in. A device they don't trust is signed out after 12
hours at most. Turning an account off or changing a password signs that
person out.

Passkeys aren't there: browsers refuse them on an IP address and on a
certificate they don't trust, which is what a home panel usually has.

## Coming from a version without accounts

Nobody loses access:

- Every login in `CIRRUS_ALLOWED_USERS` becomes an owner, because they
  could do everything before. Give them a smaller role afterwards if you like.
- The shared password of the local address keeps working, with an owner's
  access, until an owner switches it off on the People page. Do that once
  everyone who needs one has an account.

## If you're locked out

Someone with root on the gateway's machine can always get back in:

- **Tailscale or a proxy:** put your login in `CIRRUS_ALLOWED_USERS` in
  `gateway.env` and restart the gateway. A login that is newly there
  becomes an owner. If it was already there and was removed or changed in
  the panel, take it out, restart, put it back and restart again.
- **The local address:** `sudo cirrusux-setup panel-passwd` sets the
  shared password again and switches it back on.

Taking a login out of `CIRRUS_ALLOWED_USERS` shuts that person out at the
next start, as it always did.

## Where it is kept

`people.json` in `CIRRUS_DATA_DIR`, readable by the gateway's user only.
Passwords are PBKDF2-SHA256 hashes, and recovery codes and invite links are
kept as hashes too. The secret behind an authenticator code has to be kept
as it is, so treat a backup of that folder as secret. Every change to
people, roles and rules is in Activity.
