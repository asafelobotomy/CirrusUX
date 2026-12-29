# Notices

The **Notices** page lists what went wrong while nobody was looking. The last 100 are kept, and the number beside the page's name is how many you haven't read.

| Kind | You are told when |
| --- | --- |
| Server | it should be up and hasn't reported for 15 minutes |
| Backups | one fails, one is 2 hours late, a copy to the second place fails, or the password manager's copy fails, is 3 days old or has far fewer items, in all or in one vault |
| Apps | one that was running stops, keeps restarting or says it is unhealthy, for 4 minutes or more |
| Disks | one is over 90% full, or its own health check finds a problem |
| Security | the virus scan finds something (the notice names the first file), or a firewall rule is missing |
| Builds | a build fails (not one you cancelled) |
| Repository copies, timed imports | one stops working (once, not at every try) |
| Repository health | a check finds damage |

The virus scan never deletes or moves a file. The **Security** page lists the infected files, up to 20, and links to the scan's log (**Logs**, Virus scan), which says what was found in each.

Each is told once. It is told again only when the problem had been gone for a day. An app you stop from the panel, or that ends by itself without an error, isn't told. Turn a kind off under **Tell me about**: it is then neither listed nor posted.

The gateway does the looking, from each report the server sends. In a split setup it goes on while the server sleeps, and being asleep is never a problem in itself. If the gateway's own machine is off, or both are one machine, nobody is left to tell you: an outside check of the panel's address is the way to notice that.

## Sending them to your phone

Nothing leaves the server until you save an address under **Send to your phone**. From then on each notice is also posted there as it happens: its title, one line of what went wrong, and the names of the server, app or repository in it. A virus-scan notice also holds the path of the first infected file. Never code, a token or a password.

- **ntfy** sends plain text with a title, as [ntfy](https://ntfy.sh) takes it. Install its app, make up a topic, and save `https://ntfy.sh/a-long-name-you-make-up`, or a topic on an ntfy of your own. Anyone who knows a topic on ntfy.sh can read it, so make the name long.
- **JSON** posts `{"id", "time", "kind", "repo", "title", "text", "link"}` to any address that takes it. `kind` is `server`, `backup`, `app`, `disk`, `security`, `build`, `copy`, `pull` or `health`.

The address is kept encrypted in the gateway's data folder (`notices.json`, [SECRETS.md](SECRETS.md)) and only its host is shown again. **Send a test** posts one notice to it. When a post fails, the page says so (`CG-532`) and the notice is still listed; it isn't sent again.
