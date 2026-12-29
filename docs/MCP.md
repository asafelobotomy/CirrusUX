# Connected apps (MCP)

The AI app on your own computer can use this server: ask it why a backup
failed, have it restart an app, or let it run commands. The model can be
one that runs on your computer, as in LM Studio, or a hosted one, as in
Claude. The app talks to the panel over
[MCP](https://modelcontextprotocol.io), the way most AI apps reach outside
tools, and you let each app in yourself.

Only the owner sees **Settings → Connected apps**, and everything here is
off until switched on there.

## Setting up an app

1. Open **Settings → Connected apps**, press **Switch on…** and confirm.
2. Pick your app. The page shows what to paste into it, with your address.
3. The app opens a page of the panel's. Sign in if it asks, choose what the
   app may do, and press **Connect**. **View only** is picked to begin with.

| App | How it connects |
|---|---|
| LM Studio | By the address, in its `mcp.json`. It signs in by itself |
| Claude Desktop | Through `npx mcp-remote`, which needs Node.js. Claude's own connectors are reached from Anthropic's servers, not your computer, so they can't open an address on your tailnet. The app shows up as "MCP CLI Proxy" |
| Others that take an address | By the address (Streamable HTTP) |
| Apps that take a key | **New key**, given to the app as `Authorization: Bearer …`. It is shown once, and can end by itself |

The app opens the address itself, so its computer has to be on your
network or tailnet, and the certificate has to be one it trusts. The
Tailscale address works. The local address with the certificate CirrusUX
made for itself is refused by most apps.

Without Tailscale or a proxy, give the local address a certificate that
the app's computer trusts, from your own CA or an ACME client: set
`CIRRUS_LOCAL_TLS_CERT` and `CIRRUS_LOCAL_TLS_KEY` ([CONFIG.md](CONFIG.md))
and open the panel at the name the certificate is for.

## What an app may do

**View only**: how the server, its apps, backups, disk and security checks
are doing, and what was changed lately. Addresses and paths are masked. It
can also log a bug it runs into, which changes nothing on the server
([CHAT.md](CHAT.md), "Bugs a model finds").

**Full access**: all of that, and

- start, stop and restart apps (containers)
- keep the server awake, put it to sleep, and in a split setup wake it
  (the first two only where sleep is set up)
- run a backup or a virus scan, look for and install system updates
- read logs
- run commands, if you picked an account for them (below)

These act at once. The panel doesn't ask you before each one; many apps
have a question of their own before a tool is used, and it is worth leaving
that on. A model that gets it wrong, or is tricked by something it reads in
a log or a file, can do damage. Give full access to apps you watch.

There are no tools for accounts, SSH keys, network settings, CirrusUX's own
upgrades, deleting backups, or installing and removing CirrusStore apps.
Commands can still do whatever their account can.

You can change what an app may do, or disconnect it, at any time. It takes
hold at once and stops a command the app has running. What a command
left in a session of its own (`systemd-run`, `setsid`) goes on.

## Commands

Commands run over SSH as the one account you pick, the way the panel's
Terminal does. They need:

1. `CIRRUS_TERMINAL=on` on the gateway ([CONFIG.md](CONFIG.md))
2. an account that accepts the panel's key: add it on the **Accounts** page
3. the server's own key checked once: open the **Terminal** page as that
   account and accept it

**Try it** says which of these is missing. A separate account with only
what it needs is safer than your own: if yours can use `sudo` without a
password, so can the app.

A command has no terminal, so nothing in it can ask a question. It is given
50 seconds unless the model asks for more, ten minutes at most, and four can
run at once. Past that time the panel stops waiting, but the command may go
on. Long output loses its middle.

## What is kept and what is sent

- Each action and command is in **Activity** with the app's name. Commands
  are saved there before they run, and then how they ended: the exit code,
  that they were stopped, or that they never started. Looking isn't saved.
- Activity shows the first 300 characters of a command and says when there
  is more. **Show all…** has the rest, with any input the app gave it. These
  are kept in `commands/` in the gateway's data folder.
- Passwords, keys and tokens that are recognised are masked in what an app
  gets. With full access, names, addresses, logs and file contents are not.
  An app with a hosted model sends all it reads to that company.
- `mcp.json` in the gateway's data folder holds the list of apps, with
  hashes of their tokens rather than the tokens.
- An app that signed in renews its access every hour, and has to be let in
  again after 30 days without use.

## Behind a reverse proxy

An app can't fill in your proxy's login page. If one signs people in for
the panel (Authelia, Authentik and the like), let these through without it:

- `/mcp`
- `/.well-known/oauth-protected-resource` (and what is under it)
- `/.well-known/oauth-authorization-server`
- `/oauth/register` and `/oauth/token`

The panel checks the app's own token there and believes no sign-in header.
Keep `/oauth/authorize` and `/oauth/approve` behind the login: that is
where you say yes.

## For developers

The endpoint is `/mcp`, Streamable HTTP with JSON answers and no sessions
or streams. It speaks MCP 2026-07-28, and 2025-11-25, 2025-06-18 and
2025-03-26 for older apps. Signing in is OAuth 2.1 with PKCE, public
clients and dynamic registration. Client ID metadata documents aren't
supported, because the gateway would have to fetch them from the internet.
The code is in `internal/mcp` (the protocol) and `internal/gateway/mcp*.go`.
