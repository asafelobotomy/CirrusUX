# People: who may use the panel

**CirrusUX is for one person: its owner, who can do everything.** Nobody
else can be added or let in. The gateway holds to that itself, whatever the
page shows: one account opens the panel, and every other sign-in, password,
access token and old invite link is refused. So is a second account, or any
role but owner.

Roles and permissions for more people are written and tested, and switched
off (`internal/people/one.go`). No setting switches them on.

The account is for the panel only. Logging in to the server itself (SSH,
SFTP, FTPS) is separate, on the **Accounts** page. The panel makes no new
accounts there either; `sudo adduser NAME` on the server does.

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

A server set up with only the home network password has no account yet. Sign
in with it, and the People page offers to make yours. The first time you
have signed in with your own account, the home network password is switched
off.

Passkeys aren't there: browsers refuse them on an IP address and on a
certificate they don't trust, which is what a home panel usually has.

## Coming from a version without accounts

You keep your way in:

- The login in `CIRRUS_ALLOWED_USERS` becomes the owner's account. **If
  there are several, only the first opens the panel** (version 0.14.0 let
  them all in). The gateway's log says which one that is, and the People page
  lists accounts left over from before, to remove. If the wrong one is
  first, put yours first and restart the gateway.
- The home network password of the local address keeps working until you
  switch it off on the People page. It asks for no code, so do that once you
  can sign in with your own account.

## If you're locked out

Someone with root on the gateway's machine can always get back in:

- **Tailscale or a proxy:** put your login in `CIRRUS_ALLOWED_USERS` in
  `gateway.env`, first or alone, and restart the gateway. A login that is
  newly there becomes the owner. If it was already there and was removed or
  changed in the panel, take it out, restart, put it back and restart again.
- **The local address:** `sudo cirrusux-setup panel-passwd` sets the
  home network password again and switches it back on.

Taking a login out of `CIRRUS_ALLOWED_USERS` stops it at the next start. Your
account's own password still works then, unless you put another login in its
place, which makes that one the owner.

## Where it is kept

`people.json` in `CIRRUS_DATA_DIR`, readable by the gateway's user only.
Passwords are PBKDF2-SHA256 hashes, and recovery codes and invite links are
kept as hashes too. The secret behind an authenticator code has to be read
again, so it is kept encrypted ([SECRETS.md](SECRETS.md)). Every change to
the account and the rules is in Activity. So are refused sign-ins, wrong
two-step codes and refused tokens: each kind once, with its repeats counted
when the hour is over. A name that isn't an account's is never written
there, in case it was a password. Through Tailscale or a proxy, the first
visit from an address in a day is there too.
