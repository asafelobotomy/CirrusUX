# People: who may use the panel

**CirrusUX is for one person for now: its owner, who can do everything.**
Nobody else can be added or let in. The gateway holds to that itself: it
refuses a second account, any role but owner, invite links and requests to
be let in, whatever the page shows.

Roles and permissions for more people are written and tested, and switched
off (`internal/people/one.go`). No setting switches them on.

The account is for the panel only. Logging in to the server itself (SSH,
SFTP, FTPS) is separate, on the **Accounts** page.

## Ways to sign in

- **Tailscale**, or your reverse proxy's own sign-in: nothing to type. An
  account is tied to one login, such as `sam@example.com`.
- **A password**, on the panel's local address (`CIRRUS_LOCAL_LISTEN`, see
  [INSTALL.md](INSTALL.md#without-tailscale-the-local-address)), with a
  6-digit code from an authenticator app if the rules ask for one. Adding
  the code gives eight recovery codes, each good once.

You manage your own sign-in on **Server → People**: your password, codes,
recovery codes and, on the local address, your Tailscale login. The rules
are there too: which ways are open, whether a password needs a code,
whether it works only on the home network or on the tailnet too, what
follows five wrong tries, and how long a device you trust stays signed in.
A device you don't trust is signed out after 12 hours at most. Changing the
password signs out every other device that used it.

A server set up with only the shared password has no account yet. Sign in
with it, and the People page offers to make yours. Then switch the shared
password off.

Passkeys aren't there: browsers refuse them on an IP address and on a
certificate they don't trust, which is what a home panel usually has.

## Coming from a version without accounts

You keep your way in:

- The login in `CIRRUS_ALLOWED_USERS` becomes the owner's account. **If
  there are several, each keeps working**, because the gateway can't tell
  which is yours, and guessing wrong would lock you out. The gateway's log
  and the People page say so. Remove the ones that aren't yours there: a
  removed login doesn't come back.
- The shared password of the local address keeps working, with an owner's
  access, until you switch it off on the People page. It asks for no code,
  so do that once you can sign in with your own account.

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
the account and the rules is in Activity.
