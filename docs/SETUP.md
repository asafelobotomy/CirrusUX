# The panel's setup

On a new machine, `cirrusux-setup init` asks in the terminal what only the
terminal can decide: who you are, the time zone, Tailscale, the backup key and
the firewall. The first time you open the panel after that, a setup of six
short steps asks the rest:

1. **Welcome** shows what the terminal has set already.
2. **Preferences**: theme, density, text size, clock, and what the assistant
   may see.
3. **Your sign-in**: Tailscale, a password and two-step codes, for you, the
   owner. CirrusUX has one user. Making your account leads straight on to
   setting up the codes, so have an authenticator app ready on your phone;
   setup then goes on with the next step. If the panel's machine isn't on your tailnet yet, you can sign it in to
   Tailscale here, with a link or a QR code.
4. **Server**: when it sleeps, backs up, scans for viruses and checks for a
   new CirrusUX, and the name the panel calls it.
5. **Pages and apps**: the optional pages (Git hosting, Builds, Accounts and
   File transfer, File manager, Terminal, Network changes) and a first app or
   two.
6. **Review** lists every change before any is made.

Every step can be skipped. **Leave and finish later** keeps your answers on
the gateway, and Home reminds you. **Run setup again** is in Settings.

## What happens when

Nothing on the server changes before you press **Apply** on the last step,
except for two things that have to be done where they are asked: signing in to
Tailscale, and your own account, password and codes. Your theme, text size and clock
are saved as you choose them.

After Apply, the steps run one after another, and one that fails doesn't stop
the rest: the last screen says which failed and why, and can try those again.
It carries on if you close the page, and after the gateway restarts, which
switching pages on makes it do.
Each step is written down in Activity.

## Who can open it

Only the owner, signed in like anywhere else in the panel. Nothing in setup works
without signing in. On a new machine the owner is the login you gave `init`,
or whoever has the home network password it made you choose.

It opens by itself only on a machine `init` has just set up. A server that
already ran CirrusUX isn't sent into it by an upgrade.

## The setup window

Switching an optional page on lets the panel do more on the machine, and
signing in to Tailscale joins it to a network. So both need root's go-ahead,
which is a window of time:

- `init` opens it for 7 days on a new machine. Finishing setup closes it.
- `sudo cirrusux-setup panel-setup` opens it again, for 7 days.
  `sudo cirrusux-setup panel-setup --close` closes it now.
- In a split setup each machine has its own.

The window is a time in `/var/lib/cirrusux/setup-window`, which only root can
write. The root helper checks it itself, so a gateway or agent that was broken
into can't open it. Schedules, how long the server waits before it sleeps, and
switching pages off work without it.

## What it may change

The panel sends a few named choices, never lines for the config file. The root
helper checks each against a fixed list, and changes only these in
`/etc/cirrusux/host.env`:

| Setting | What setup can choose |
|---|---|
| `SLEEP_IDLE_MIN` | 15, 30 or 60 minutes, or `0` for never |
| `BACKUP_SCHEDULE` | every day, chosen weekdays, or a day from 1 to 28, at up to six times |
| `BACKUP_KEEP` | 7, 14 or 30, or `0` for all |
| `SEC_AV_SCHEDULE` | weekly, monthly, or `off` for only when you ask |
| `CIRRUS_FEATURES` | the optional pages, switched on only while the window is open |

Then it runs `cirrusux-setup apply` for the parts concerned. If that fails, the
old settings are put back. A schedule you wrote yourself in `host.env` is shown
as it is and kept unless you choose another.

The same can be done in the terminal, for example
`sudo cirrusux-setup settings SLEEP_IDLE_MIN=60 BACKUP_KEEP=14`.

The server's name, the daily check and the assistant's level are the gateway's
own, in `panel-settings.json` in its data folder. They go before the same
settings in `gateway.env`. A machine that gets an assistant after setup starts
it at summaries; one that had it already keeps log lines until you choose. The
assistant's provider and key stay in `gateway.env`, and the address and Wake-on-LAN stay in the terminal.

To keep all of this to the terminal, leave the `CIRRUS_SETUP` alias out of the
sudoers file (`deploy/server/sudoers-cirrusux`).
