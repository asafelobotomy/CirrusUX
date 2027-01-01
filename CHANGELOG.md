# Changelog

All notable changes to CirrusUX. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/). Before 1.0.0, each plan phase
gets a minor version; from 1.0.0, docs/ROADMAP.md says what stays stable.

## [Unreleased]

### Added

- **The download apps find each other.** Sonarr, Radarr, Lidarr, Prowlarr,
  Bazarr, Seerr, qBittorrent and SABnzbd are linked as they are installed, in
  any order, with no addresses or API keys to copy. Sonarr, Radarr and Lidarr
  also get their library folder. Removing one takes its links away, and a link
  you delete yourself stays deleted.
- **Apps start with the settings they need.** A definition can give an app a
  settings file before its first start (`files`). Home Assistant uses it to
  accept its HTTPS address, which it refused before. A key the app would ask
  for by hand can be made there (`{{random:28}}`).
- **An app that only works over HTTPS starts with an HTTPS address**, in the
  panel and the setup wizard, where the tailnet allows it (`needsHTTPS`).
  Vaultwarden is the built-in one. It can be turned off before installing.
- **Docker keeps apps' logs to a size.** They grew without end.
- **The CirrusUX Vault** lists every key, token and password CirrusUX keeps,
  from Proton Pass, the system and your apps, with where to change each. No
  value can be read back. docs/SECRETS.md has the details.
- **Picard and tinyMediaManager install with a password.** CirrusUX makes it
  and shows it once. **New password…** on the app's page replaces it. An app
  definition asks for this with `login`.
- **Apps' generated passwords are masked in every log the panel gives out**,
  also to the command line and connected apps, from the moment an app starts
  to install, and also where a log has them in hex or base64. The agent's own
  account no longer gets the log of an app with secrets as it is: root's
  helper reads it and takes them out.
- **Secrets kept for a removed app can be deleted** on the Vault page.
- **A change of password that was cut short** no longer leaves a password to
  show that the app doesn't use.

### Fixed

- **Navidrome's "Scan the music folder" choice did nothing**: the setting has
  another name now.
- **Syncthing's new folders went into the app's own folder**, not the one
  picked for them.
- **Nextcloud redirected to `http://`** when opened at its HTTPS address, and
  Vaultwarden didn't know that address.
- **Seerr couldn't find a Jellyfin installed from the built-in list**: it now
  joins the network they share.

## [0.18.0] - 2027-01-01

### Added

- **Installing takes one line:**
  `curl -fsSL https://asafelobotomy.github.io/cirrusux/install | sudo bash`.
  Setup's questions are still answered in the terminal. A download that is
  cut off does nothing. Reading the script first still works.

- **Each page names its browser tab**, so tabs, history and bookmarks can be
  told apart.
- **The account that ran setup can add files to Media over SFTP.** Setup puts
  it in the apps' group and lets that group write in `/srv/media`.
  `APPS_MEDIA_USERS` in `host.env` names other accounts.
- **Setup offers the file manager** with the other optional pages, and lists
  builds after git.
- **docs/INSTALL.md says how to remove CirrusUX:** what to stop, what to
  delete, and what stays.
- **Delete has Undo** on its message. **Restore** offers **Keep both** when
  the name was taken again, and **Empty…** deletes everything in Deleted files
  for good.
- **A disk that nothing uses is named on the Storage page**, with its size.
  CirrusUX doesn't format or mount disks; FILES.md, "To add a drive", has the
  steps.
- **Webhooks can have a name**, and those on one host are numbered. A receiver
  that is slow to answer is said to be slow, not out of reach.
- **Builds use the image the server already has** and download only one it
  lacks. `images: fresh` in a pipeline asks the registry before every step.

### Changed

- **CirrusUX says which systems it needs:** Debian 13 (recommended), or
  Ubuntu 24.04 or 26.04. A new setup stops at the start on older or other
  systems and says why, because apps can't run there. `cirrusux-setup init
  --any-system` goes on anyway. A machine that is already set up only gets
  a warning.
- **The panel answers only to names it knows behind a reverse proxy too.**
  With `CIRRUS_AUTH=header`, put the proxy's name in `CIRRUS_HOSTS`. Before,
  an empty list let any name in.

### Removed

- **Everything that was only there for earlier releases.** CirrusUX hasn't
  been installed on real hardware yet, so nothing has to carry on from one.
  A test machine on an older release is installed afresh, not upgraded.
  - Setup no longer moves the gateway's files, adds lines to the units of
    installed apps, or locks what 0.16 stored unencrypted. Going back to a
    release before 0.17.0 no longer unlocks it.
  - A stored secret that isn't locked is refused. A value typed into an env
    file by hand is still locked by the next `cirrusux-setup apply`.
  - `cirrusux-helper keys` lost `unlock`, `plain-data`, `lock-data` and
    `unlock-data`.
  - An agent that doesn't say which actions it runs gets none, and saved
    boards, addresses and settings from old versions aren't converted.
  - An app definition no longer needs `minVersion` for the fields there are.
    The field stays, for later ones.
  - `scripts/sign-release.sh` no longer checks GitHub's build attestations:
    releases are built on the maintainer's machine.
- **The old design papers** (`docs/history/`). They stay in Git's history.

### Fixed

- **The steps to remove CirrusUX leave nothing behind.** Its sudo rule stayed,
  because only root can list that folder, and so did the apps' group and the
  networks of apps and builds. The guide now says to remove every app first: one left in
  place couldn't start again.
- **A commit with an impossible date** (GitLab's test repository has one in the
  year 292278994) no longer empties the whole list of repositories.
- **A new repository no longer gets a deleted one's things.** Build secrets,
  webhooks, build settings, the copy address with its token, waiting release
  tags and access tokens stay with a repository in Deleted repositories, come
  back when it is restored, and go when it is deleted for good. A repository
  made or imported under that name starts with none of them.
- **The panel shows what setup changed at once.** `cirrusux-setup` asks the
  agent for a report when a run ends, so a page no longer shows the errors or
  "Not set up" from before for up to five minutes.
- **A scan, a copy off the server and a password copy show their end within
  seconds**, as backups do. A first virus scan shows as running.
- **`cirrusux updates` and `/api/updates` drop an app once it is updated**, as
  the Updates page does, without a new check.
- **`cirrusux-setup check` no longer calls a failed timer "on":** it says so,
  and `apply` starts it again.
- **Activity words an undo as what to do** ("to undo: Restore fix/two in
  demo"), not as something done.
- **A click on a column in the file manager asks the server once**, and no
  longer clears the search.
- **The copy of an app's data made before an update is named for the version
  it is from** (`navidrome-from-0.64.2-…`); `-before-0.64.2-` read as older
  than that version.

- **Builds can look up internet names with the firewall on.** Before, a
  build that downloads something failed with "bad address".
- **The guide's steps for a machine without internet** leave out no file:
  `SHA256SUMS.sig` was missing, so the installer refused.
- **Restart gives an app time to stop with Podman.** It was killed at once,
  whatever stop time it has. Containers from outside CirrusStore get their
  own stop time too, or 10 seconds.
- **Stop keeps an app stopped with Podman.** Its service started it again.
  A stopped app stays on the Installed page, so you can start it there. It
  also starts when the server restarts.
- **Removed or stopped apps** no longer leave a failed service behind.
- **The Backups page** no longer says "No schedule found" during a backup.
- **Installing an app with a database again** after removing it no longer
  fails with "network not found" on Podman.
- **A backup started by its schedule** shows as running, and its end shows
  within half a minute.
- **Tests that stop their own programs** work in builds on Podman with
  AppArmor. Before, `kill` was refused inside a step.
- **A build whose job was killed** leaves no container or files once you
  cancel it.
- **The system backup leaves out** the files of a build that is running, and
  the builds' caches. They made it many times larger.
- **Builds that switch user.** A root step can now run `makepkg` or tests as
  another account. `/workspace` was closed to every account but its own.
- **systemd in a privileged step.** A container with systemd can start inside
  one, as docs/BUILDS.md shows.
- **Builds that run out of memory** say so. A step gets up to 4 GB when
  `BUILD_MEMORY_MB` isn't set: half the server's memory, and at least 2 GB.
- **Builds that stay "running".** A result is saved on a full disk too, and
  Cancel ends a build whose job is gone.
- **Capital letters in `BUILD_PRIVILEGED`** no longer turn builds off.
- **Terminal:** the connect form says what Files (sftp) is for, and points to
  the File manager for moving files to your computer.
- **Terminal:** an account that hasn't allowed the panel's key is pointed to
  Accounts → Allow Terminal, before connecting and after "Permission denied
  (publickey)".
- **Terminal:** the connect form lists the server's host keys, to compare with
  the first connection's question.
- **Terminal:** closing a tab whose session is still running asks first.
  Terminal settings has **Back to defaults**.
- **Signing in with an account works with the panel's offline copy on.** The
  second step (your code, setting codes up) and the command line tool's
  sign-in were answered with the saved app, which sent you back to an empty
  sign-in page.
- **After signing in you land on the page you asked for**, not on Home.
- **A wrong sign-in code** says how many tries are left and what follows the
  last.
- **Setting up codes** says what an authenticator app is. The account form in
  setup says one is needed, and "Not now" leads back to the panel.
- **Setup goes on with the next step** after you make your account, not from
  Welcome.
- **The account form** shows a sign-in name's problem at its field and says
  when the two passwords differ.
- **Setup's Review and Welcome** say which sign-in you really have.
- **File transfer and File manager** are separate switches in setup. Before,
  the pair showed as off when only one was.
- **Setup's Server step** names only what your server has, and a new server
  name shows at once on the last screen.
- **A new password that is the one you have** is refused. Before, it signed
  your other devices out.
- **A wrong code for new recovery codes** shows in its card.
- **"Home network password"** is the one name for the local address's
  password, in the terminal, the panel and the guide.
- **The guide says where the panel installs as an app and opens offline:**
  with a certificate the browser trusts. Chrome and Edge no longer log an
  error on every page at the self-signed address.
- **Setup's questions are clearer:** a wrong time zone gets an example, the
  local network question no longer says "too" without Tailscale, and a
  password that is too short is refused before you type it twice.
- **The list of changes before applying** no longer names a package twice,
  warns about a folder it is about to make, or shows an empty network section.
- **`/var/lib/cirrusux/setup.log`** is readable by root and the `cirrusux`
  group only, and its times are UTC. Read it with `sudo`.
- **`cirrusux --version`** prints the version.
- **Installing the virus scan** no longer leaves a failed `clamav-freshclam`
  in the journal.
- **`cirrusux-setup upgrade`** on the current release says "Nothing to
  change." once.
- **An app's Open link works without a name for the server.** On the local
  address it uses the address the panel was opened on.
- **App logs are readable.** The colour codes apps write are taken out, and an
  app has one name on the Logs page and in its dialogs.
- **Dialogs name the command that runs.** With Podman they no longer say
  `docker`.
- **A port that is taken or out of range** says so at the field, before
  anything is installed.
- **A job shows within seconds.** Changing an app's settings or installing
  system updates no longer looks idle for half a minute.
- **Going back after an update** offers "Back with old data" first, and says
  that going back without it may not work.
- **The Updates page** lists only updates under "Recent updates", says "is
  back on" after going back, counts "1 package update", and no longer offers
  Update and Back for the same version.
- **Removing an app** says where its folder goes and that the panel can't put
  it back.
- **The Installed page** shows waiting updates found by a CirrusStore check,
  and built-in and CirrusStore apps are labelled alike.
- **A virus scan that finds something** names the files on the Security page,
  links to the scan's log and says nothing was deleted. The notice names the
  first file.
- **The Security page shows a scan that is running**, and "No scan yet" says
  when the first one runs.
- **The virus scan gives way when memory is short.** It is slowed down above
  three quarters of the server's memory and ends first if memory runs out. A
  scan missed while the server was off waits until it has been up 10 minutes.
- **A backup copy that fails says why** in a sentence: the key isn't added
  yet, the port is closed, or the name isn't found.
- **A failed backup copy, or a cancelled password manager sign-in,** no longer
  leaves a failed service behind.
- **Checking a backup:** a paste that isn't an age key says so, and a failed
  check no longer reads as a step that is running.
- **The Backups page** no longer shows a next backup time that has passed, or
  names one machine twice in the single setup.
- **A changed backup or scan schedule** no longer starts a run at once for a
  time that had already passed.
- **Notices:** the address can be shown while you type it, and one that can't
  be used says why.
- **A DNS server that isn't an address** is refused in the form, not after
  Apply. "Searches ." is gone.
- **A network change that was already undone** no longer offers Undo in
  Activity.
- **Changes made with the command line tool or a connected app** no longer say
  "you, from the panel".
- **Logs, Container filter** no longer starts with a Docker socket error on a
  server without Docker.
- **Creating an AUR key** says how to undo it.
- **Sleep and keep-awake aren't offered** to connected apps, the chat or
  `cirrusux actions` on a server where sleep isn't set up. `cirrusux sleep`
  and `awake` say "Sleep isn't set up on this server." and Activity gets no
  failed line.
- **"Bug report in Logs"** no longer shows under an answer when the model's
  report was refused. A tool that failed isn't listed as looked at.
- **The Ask panel** says what is masked for a model on your own network:
  passwords and keys only.
- **The chat's tools** say "containers", not "Docker containers".
- **`cirrusux backup run`** says it has started, not "Done.". The same goes
  for installs and updates.
- **`cirrusux servers`** shows each server's name beside its address.
- **Signing in again with `cirrusux login`** says so when the key before
  couldn't be removed.
- **The Command line page** links to the download.
- **Connected apps: Switch on** asks first, and the page says what to do when
  apps refuse the self-made certificate.
- **A connected app that calls a tool with a wrong argument** is told which
  one, and which the tool takes.
- **docs/CHAT.md** says when a model's address may use plain `http`: only on
  your own network. The hosted dialog's example address starts with
  `https://`.
- **docs/CLI.md's download example** names the current release; `make bump`
  keeps it so.
- **Enter in a dialog's field** presses its main button. In New folder it
  pressed Cancel.
- **Errors from the server** read as one sentence, without "exit status 1
  cirrusux-helper: …" before it.
- **Big folders** show their first 500 things, and say so. Sorting by size or
  date now covers the whole folder, and Select all says it took only what is
  shown.
- **Set-group folders**, such as an app's media folder, show as `rwxrwsr-x`,
  and their permissions can be changed. The group sharing is kept.
- **Uploads ask Keep both or Skip** when a name is taken, and the Finished
  card no longer pushes the files off the page.
- **A download keeps a `%` in its name.** `pct%20name.txt` came down as `pct
  name.txt`.
- **Copied links keep their owner.** They came out as root's.
- **Files that can't be shown in the page** offer Download on Enter or a
  double click.
- **The file list** hides its last columns beside the sidebar instead of
  cutting one off.
- **File manager wording:** a folder that never existed "isn't there"; names
  starting with a dot are refused in the dialog; the permission dialog shows
  before and after; "This can't be undone" is said once.
- **docs/FILES.md** says hidden files are listed but locked, app and backup
  files can't be downloaded, and the Backups place shows after the first
  backup.
- **Storage shows Disk health on virtual servers too.** Virtual disks and
  memory cards are listed, with a line saying they don't report their health.
  Before, the card was missing.
- **Storage says a disk's free space once.** Other folders on the same disk
  show their own size. The deleted files folder is called "Deleted files".
- **A stopped upload is "Stopped", not "Failed"**, on File transfer, in its
  downloaded list and in Activity.
- **Upload on File transfer opens the file picker**, and asks which folder
  when there are several.
- **File transfer also gives the SFTP address the page is open on**, for
  networks where the server's name isn't found (single setup).
- **Accounts refuses before it asks.** Lock is off for the only administrator
  who can log in, and Remove for a last key while password logins are off,
  each with the reason. A pasted key that is cut short, too weak (RSA under
  2048 bits) or two keys at once is refused in the form.
- **A refused account change says why in plain words**, without "exit status 1
  cirrusux-helper:".
- **A key that only runs a set command isn't counted as a login.** root with a
  cloud image's "log in as another user" key now reads "No SSH login".
- **Git commands the panel gives can be run** when the server's name has a
  space or capitals: the remote is now a name git takes, such as `audit-box`.
- **A branch or tag can't be called `HEAD`.** The form, the gateway (`CG-307`)
  and a push (`CG-207`) refuse it. One made before is listed by its own name
  and can be deleted.
- **A branch name in the way of another**, such as `feature` beside
  `feature/one`, is refused in the form and with `CG-308`, not "git failed
  (CG-904)".
- **A failed change no longer reads as done:** "Creating repository demo
  failed", not "Created repository demo failed".
- **A repository name that is taken** is said in the New repository dialog
  while you type.
- **Access tokens:** each has a name of its own, the list shows when each was
  made, and New token starts from the same choices every time.
- **The Git page says git needs a token** when you sign in with a password or
  through a reverse proxy.
- **A file over the push limit** is shown with its real size ("1.4 MiB"), so
  it differs from the limit (`CG-213`).
- **Signing keys** says why a key that isn't Ed25519 can't be added.
- **"Look over and publish…"** opens a draft release ready to publish.
- **The New pull request page** follows the address when it changes to another
  branch.
- **Bring in… and Copy now…** under Copy elsewhere do what they say. They
  opened the Save question instead.
- **A failed build is named after the step that failed it**, not one that was
  allowed to fail.
- **The Builds page says "By hand"** for a pipeline that a push doesn't start.
- **On a phone, the Builds page** shows how each build ended and keeps a Run
  button on each pipeline.
- **The clone box says what to do** when the panel is on its own certificate,
  which git refuses.
- **The Builds tab no longer offers a first pipeline** to a repository that
  has one.
- **The Git profile lists a commit under the default branch** when that branch
  holds it.
- **An import that needs a sign-in says so** in plain words, and only https
  addresses are offered.
- **A build that isn't there** has a sentence and a code, CG-601.
- **Opening a file** no longer asks the server twice for it as a folder.
- **Edit is switched off, with the reason,** on a default branch that only
  takes commits that passed their builds.
- **Stopping a build** shows a note. Small kept files show their real size.
  Secret names and values that can't be used say why.

### Security

- **CirrusStore audit of 31 December 2026.** The root helper now holds more
  by itself, whatever the gateway asks:
  - a third-party source can't sign a definition for a built-in app's id;
  - an app removed and installed again can't come back as an older signed
    definition (the helper remembers the newest it ran from each source, in
    `/var/lib/cirrusux/app-serials`);
  - an update goes forwards only, or back to the one version before.
- **An app's signed file is no longer accepted as a catalogue's index**, which
  would have shown a validly signed, empty catalogue.
- **Apps can't gain new privileges**: every container runs with
  `no-new-privileges` (Docker) or `NoNewPrivileges=true` (Podman). Apps
  installed already get it at their next update or change of settings.
  With Podman and AppArmor, as on Debian, setup installs an AppArmor
  profile for them, `/etc/apparmor.d/cirrusux-app`: with Podman's own, an
  app without new privileges can't stop its own programs, and is killed at
  every stop. Until `cirrusux-setup apply apps` has loaded it, apps there
  run without the rule.
- **A shared network stays within its source.** An app from a third-party
  source, or one of your own, that names `media` gets a network of that
  source's, not the official apps'. With Podman, the networks CirrusUX makes
  are also closed to each other, as Docker's are: before, an app could reach
  another network's apps, or an app's database, by address.
- **Version checks don't ask a registry inside your network** unless
  `CIRRUS_REGISTRY_PRIVATE=1` is set in `gateway.env`. A trusted catalogue
  is no longer followed to another host, and **Add a source** behind
  `HTTPS_PROXY` connects to the very address it checked.
- **Podman:** a `$` in an app's variable reached systemd, which could fill
  in one of its own variables. It is now passed as it is, in an app with
  a generated password too.
- **The built-in apps are at the catalogue's versions** (ten were older).

- **Builds' logs and job statuses are closed to other accounts on the
  server.** `/var/lib/cirrusux/builds` and `/run/cirrusux-jobs` could be read
  by every login account; now only root and the `cirrusux` group can, as with
  setup's log.
- **A page of another site can't post to git's own address** as the person
  Tailscale signs in. Git itself already refused such a request; now the
  gateway does first. The same check covers the forms for signing in and for
  letting an app in.
- **No other site's page can load anything of the panel's into itself:** every
  answer carries `Cross-Origin-Resource-Policy: same-origin`.
- **The browser forgets what it saved for offline use once the sign-in has
  ended**, not only after Sign out: the last state and Activity it kept could
  still be opened without a connection.
- **Bringing in or copying a repository connects only to the address that
  was checked.** The check that the other server isn't inside your network
  looked the name up once and git looked it up again, so a name that answered
  differently the second time could lead git inside. Git is now given the
  checked addresses.
- **An installed app keeps its source.** Root's helper refuses a newer
  definition from another source you trust, whatever asks. Built-in apps
  still take theirs from the official catalogue.
- **An app's devices bring only the groups for graphics, sound and serial
  ports** (and those the built-in apps name). A definition from a source, or
  one of your own, could name any group on the server.
- **A View only command line key** no longer sees what was done with files in
  Activity, which names them.
- **A flood of sign-in requests from connected apps** can't push out the one
  you are about to answer: when the list is full, the address with the most
  waiting loses its oldest.
- docs/INSTALL.md says that your own reverse proxy must set
  `X-Forwarded-Host` itself.
- **The Terminal's Files (sftp) could run commands on the gateway machine**
  and read or write files there as the gateway's own user (`!command`, `lls`,
  `get`, `put`), the panel's keys included. `ssh` and `sftp` now run in a
  sandbox with no way into the gateway. Where the kernel has no Landlock,
  Files (sftp) is refused.
- **A View only command line key** no longer lists folders, file names or Git
  access tokens. The approval page, the New key dialog and docs/CLI.md say the
  same about it.
- **Connecting an app** starts on View only. Before, Full access was picked
  for a program on your computer.
- **A repository keeps its builds when it is renamed.** They also come back
  when it is restored from Deleted repositories, and go when it is deleted for
  good. A new repository no longer shows or hands out the builds, logs and
  kept files of an earlier one with the same name.

## [0.17.0] - 2026-12-27

### Added

- **An encrypted copy of Proton Pass on the server.** Each night before the
  system backup the server copies the vaults you chose. Nothing readable is
  written to a disk, and the copies open only with your backup key. A copy
  that fails, or has far fewer items than the one before, is a notice. Off
  until you set it up on the Backups page: sign in on Proton's own page and
  choose the vaults, and the server makes itself a token that can only read
  those (docs/BACKUPS.md "A copy of your password manager").
- **Pull requests for newer dependencies.** A pipeline with `pull_request:`
  proposes the files it kept as a pull request. With a schedule and
  `npm update`, `cargo update` or `go get -u`, that keeps dependencies up to
  date (docs/BUILDS.md "Pull requests a build opens").
- **Build results on GitHub.** A repository can show how its builds ended as
  status checks on GitHub, so pull requests there say whether they passed.
  Off by default; the token needs write access to commit statuses.
- **Bring in new commits every few minutes.** Timed bring-ins can run from
  every minute, not only every hour. A branch rewritten on the other side is
  followed when nothing was added to it here.
- **Submit AUR packages from a release.** A pipeline names the folders that
  hold them with `aur:`, and they are kept with the release. On the Releases
  tab, **Check and submit** compares a package with the AUR's copy, checks its
  version and every checksum, and after you confirm pushes it with a key the
  server makes for itself (docs/BUILDS.md "AUR packages"). Nothing is
  submitted by itself.

- **Private images.** Root can give the server a sign-in to a registry with
  `sudo cirrusux-helper registry add`, for one image or everything under a
  name. Installing, updating and **Check for updates** then work as with
  public images. The token is encrypted and never reaches the panel
  (docs/APPS.md "Private images").
- **Go back with the old data.** After an update, an app can go back to the
  version before together with its data from before the update. What was added
  since is kept in the archive. It works for updates made from this version on.
- **An HTTPS address for an app.** On a server with Tailscale, an app can get
  an address such as `https://homeserver.example.ts.net:8444`, with a
  certificate and for your tailnet only. A definition can pass it to the app
  with `{{url:name}}` (docs/APPS.md "An HTTPS address on the tailnet").
  While an app has one, the panel's password sign-in is refused at that same
  name, so apps never receive it.
- **Close an app's port to the network.** An app can be reachable at its
  HTTPS address only, or by nothing but the server itself.
- **Apps that need longer to stop get it.** A definition can say how many
  seconds an app may take to finish its work when it stops (`stopSeconds`,
  docs/APPS.md "Time to stop"). With Docker, run
  `sudo cirrusux-setup apply apps` once, so a shutdown waits as well.

### Security

- **Stored secrets are encrypted.** Tokens, keys and passwords that CirrusUX
  has to keep (build secrets, tokens for copies to GitHub, model keys,
  webhook and notice addresses, two-step codes, apps' passwords, keys for
  backup copies, the build signing key, the terminal's SSH key, and the
  secrets in the settings files) no longer lie on the disk as they are. The
  upgrade makes the keys, bound to the security chip (TPM) if the server has
  one, and encrypts what is there. Someone who is root on the running server
  can still read them: docs/SECRETS.md has the limits. Earlier copies can
  remain in old backups, so replace the tokens that matter most.
- The encrypted system backup holds the keys too, and
  `cirrusux-setup restore-keys` puts them back on a new server. Going back to
  0.16 writes the secrets back unencrypted first, and says so.

### Changed

- **A new version is released only once its builds pass.** With a version
  file set, the tag used to be made as soon as a push arrived, so a release
  could go out from a commit whose tests failed. The tag now waits for the
  commit's builds. If they fail, the first later commit that passes with the
  same version gets it.
- An app with a password of its own starts from CirrusUX only: its compose
  file has a placeholder, so `docker compose up` by hand refuses.

### Fixed

- **The dependency check reads npm's packages.** Any real `package-lock.json`
  was taken as empty, so the check said nothing was known against it. Run it
  again on repositories with npm packages.
- **Merge when builds pass works with `git: full`.** Its build always
  failed with "source: flate: corrupt input before offset 1". A source that
  can't be made now also gives its real reason.
- **A version merged with Merge when builds pass is released.** Its tag was
  made, but the tag's own builds never started.
- **Builds that start together on a new server no longer collide.** One
  could fail with "couldn't create the cirrusux-build network".
- **A long update no longer leaves an app stopped.** Copying a large app's
  data could run into the job's 45 minutes, which ended it with the app
  stopped. The copy now has hours, and one that still doesn't finish starts
  the app again as it was.

### Removed

- `cirrusux login --in-file`. The command line tool's key stays in the
  computer's password store; without one, use `CIRRUSUX_TOKEN` and
  `CIRRUSUX_URL` (docs/CLI.md "Keys"). A key an earlier version left in its
  settings file moves over the next time you use it.

## [0.16.1] - 2026-12-27

### Security

- **The firewall closes containers' own addresses.** A device beside the
  server that isn't in `FIREWALL_ALLOW` could reach containers directly, by
  routing through the server to their addresses. Published ports were closed
  already. On an existing server, the upgrade loads the new rules: run
  `sudo cirrusux-setup firewall-confirm` within two minutes to keep them, or
  later `sudo cirrusux-setup apply firewall` and then that.
- **Apps' media folders are checked at every start.** A folder that has
  become a link out of the media folders since the install now stops the app
  from starting: from the panel, at boot, after a crash and when it is
  restored from a backup. `sudo cirrusux-setup apply apps` adds this to
  installed apps, without a restart, and names any app that would be refused.
  With Docker, starts at boot and after a crash aren't checked
  (docs/APPS.md "Volumes").

## [0.16.0] - 2026-12-27

### Added

- **Storage for new apps.** CirrusStore has one place to set where apps keep
  things: a folder for each kind of media, and the disk for apps' data and
  cache. Every install starts with them (docs/APPS.md "Storage for new
  apps").
- **Apps' data and cache on another disk.** Name a folder on it with
  `APPS_PLACES` in host.env, then pick it in the panel (docs/APPS.md "Data
  and cache on another disk").
- **Apps that work together** can share a private network and reach each
  other by name, such as `http://qbittorrent:8090`. A definition says so with
  `network`; `same` and `{{port:name}}` keep an app's own port in step with
  the one you picked. All need `minVersion` 0.16.0.
- **A better terminal.** Up to four in tabs; nine color schemes, one of them
  the panel's own theme; text size, cursor and scroll-back; find; copy and
  paste with Ctrl+C and Ctrl+V; shortcuts you can change; saved commands;
  links you can open; full screen; and a row with Esc, Tab, Ctrl and arrows
  on phones. A paste that would run several lines at once asks first.
- **Terminals that stay open.** Reloading, leaving the page or losing the
  connection no longer ends a session or its output. It is there when you
  come back, on another device too, until it has been idle for 30 minutes.
- **A sandbox for Git.** Each git process reaches only the repository it is working on: no other repository, no key or token of the panel, no network unless it is importing or copying. A crafted file that took git over would stay in its own repository. Needs Linux 5.19 or newer; the Repositories page says when it is off (docs/GIT.md "What a hostile repository can reach").
- **The file manager shows what is in files and folders.** Thumbnails for
  pictures and films, a viewer that shows pictures and plays video and music
  without a download, and sizes for folders, also in Deleted files
  (docs/FILES.md "Looking and listening", "Folder sizes").
- **Copy, cut and paste in the file manager**, with **Copy to…** and
  **Move to…**, also to another disk. Rename in place with F2, a right-click
  menu, keyboard shortcuts, and an Undo in the message afterwards
  (docs/FILES.md "Copy and move").
- **Signed commits.** A commit's page says whether it is signed, and by one of the keys you list under **Signing keys**. SSH signatures with Ed25519 keys are checked on the server (docs/GIT.md "Signed commits").
- **Links in messages.** `#12` in a commit message or a to-do links to pull request 12, and a repository can add rules such as `TICKET-` for a tracker elsewhere (docs/GIT.md "Links in messages").
- **Dependency check.** A repository's Settings tab can look up its Go, npm, Python and Rust packages in osv.dev for known vulnerabilities. It runs only when you press Check, and sends only names and versions (docs/GIT.md "Dependency check").
- The **App sources** card shows until when each catalogue is signed, and
  warns from 30 days before it ends. The daily digest says so too.
- A second address for the official CirrusStore catalogue, read when the
  first gives nothing usable, and `CIRRUS_STORE_MIRRORS` for more. Every
  file is checked against the official key wherever it came from.
- `cirrusstore newest DEF.json…` for catalogue publishers: the releases
  after each pinned image, by the rule the panel's update check uses.
  `-write` puts the newest tag and digest in the file.
- **To-do list.** Each repository has a **To do** tab: lines of what is left, ticked when done. Kept beside the repository, so it is in every backup (docs/GIT.md "To-do list").
- **Webhooks.** A repository can tell up to five addresses about pushes and builds that end, signed with a secret if you set one (docs/GIT.md "Webhooks").
- **Start a build with a token.** `POST /git/<repo>/builds` with a read and write access token starts a build, and `GET /git/<repo>/builds/<id>` says how it went. Such a build gets no secrets (docs/BUILDS.md).
- Generated secrets for apps: a definition can use `{{secret:name}}` for a
  password the server makes at install, such as the one between an app and
  its database. It stays the same through updates and changed settings, is
  kept where only root reads it, and never reaches the panel. Such a
  definition needs `minVersion` 0.16.0. Guide: docs/APPS.md.
- **Copies to any Git server.** A repository's copy address can be on GitLab, Codeberg, Forgejo, Gitea or any other Git server reached over HTTPS, not only GitHub. Each repository can have its own token, which is sent to that host alone (docs/GIT.md "Another Git server").
- **Bring in by the clock.** A repository can bring in what its copy elsewhere has every so many hours, only ever forwards, in place of pressing **Bring in**.
- **Changes in the panel.** Make a branch, edit a text file, revert a commit and rebase a branch without a clone. Each is confirmed, logged, and starts builds as a push does (docs/GIT.md "Changes in the panel").
- **Move from GitHub.** **Import → Many from GitHub…** lists an account's repositories, private ones too when the GitHub token is set, and imports the ticked ones one after another. Each can keep GitHub as its copy (docs/GIT.md "Moving a whole account from GitHub").
- **Push rules.** A push that adds a private key or an access token is refused, with the file and line named; `git push -o allow-secrets` lets one through. A repository can also set a largest file size and blocked file names (docs/GIT.md "Push rules", `CG-212` to `CG-214`).
- **Notices**, for the whole server. A page lists what went wrong while you
  were away: a server that stopped reporting, a failed or missed backup, an
  app that is down, a full or ailing disk, a virus found, a missing firewall
  rule, and failed builds and repository copies. Each kind can be turned
  off. They can also be posted to an ntfy topic, so they reach a phone, or
  to a webhook; nothing is sent until you save an address (docs/NOTICES.md).
- **Resources**: a page with processor, memory and network use over the last
  day or week, for the server and for each app. The Home page has cards for
  processor and memory. The history stays on the gateway for 7 days.
- **Apps with several containers.** A definition can list a database and
  other helpers in `services`, on a network of their own, installed, backed
  up, updated and removed as one app. docs/examples/immich.json is one.
  Such a definition needs `minVersion` 0.16.0 (docs/APPS.md).
- **Your own images.** CirrusStore can run an image no catalogue has, from a
  form or a definition you paste, with the same limits as every app. Off
  until root sets `APPS_OWN=yes` (docs/APPS.md "Your own images").
- **Backup copies in a second place.** Each encrypted backup can also be
  sent to another machine over SFTP, or to an S3 bucket, with its own number
  of copies to keep. Off until you choose a place (docs/BACKUPS.md).
- **Check and restore backups in the panel.** With your key, the Backups page
  checks that a backup opens and is whole, or puts one app's files back. The
  files it had are kept, and come back if the app doesn't start. The key is
  used once and never saved.
- **Disk health** on the Storage page: what each disk says about its own
  state (SMART), its temperature and hours. It is read every six hours, and
  never wakes a disk that has spun down. New setups have it; on one you
  already have, add `disks` to `HOST_MODULES` in host.env and run
  `sudo cirrusux-setup apply disks`.
- **Search across repositories.** The Repositories page has a search box that looks for words in the files of every repository's default branch, and in file names. Each match links to its file (docs/GIT.md "Search and blame").
- **Blame.** A file's page has "Show blame", which puts beside each line who last changed it and when, linked to that commit.
- **Settings** on an installed app's page: change its ports, folders and
  choices (such as "Allow new accounts"). The app restarts with them on the
  same version and data, and goes back by itself if it doesn't start.
- `cirrusux`, a command line tool for the whole panel except sign-in
  settings: status, apps, backups, power, logs and activity, `cirrusux do`
  for every other action, and `cirrusux api` for the rest. It signs in
  through the browser with a key of its own, asks before each change, and
  has `--json` and `--yes` for scripts. Setup installs it as
  `/usr/local/bin/cirrusux`. Guide: docs/CLI.md.
- `cirrusux` has commands for Git: `repos`, `pr`, `builds`, `releases` and
  `secrets`. Inside a clone they know which repository is meant, and
  `builds run --wait` follows a build to its end for scripts.
- `cirrusux` has commands for the rest of the panel: `files`, `store`,
  `updates`, `network`, `models`, `ask` and `chats`. `--wait` follows an
  install or update to its end, and `cirrusux completion` lets bash, zsh and
  fish complete commands with Tab.
- `cirrusux` has downloads of its own in a release, for Linux, macOS and
  Windows, and keeps its key in the computer's password store where there is
  one: macOS's keychain, Windows' Credential Manager or a Linux keyring.
- Git can sign in through `cirrusux`, with a password that works for git
  only and for an hour: `cirrusux repos clone`, or `cirrusux git setup`.
- **Settings → Command line** lists its keys, sets each to **Full access**
  or **View only**, and removes them.
- **Language models can report bugs.** A model in Chat, in the Ask panel or
  in a connected app that finds something broken can log it with a
  `report_bug` tool. Reports go to the gateway's own log and to **Logs →
  Model reports**, which opens while the server sleeps too. Secrets are
  masked, repeats are counted instead of logged again, and there is a limit
  an hour (docs/CHAT.md, docs/MCP.md).
- More passwords are masked in what models and logs are given: options such
  as `--password x`, logins in addresses (`https://name:password@host`),
  `curl -u name:password` and `mysql -ppassword`.

- **Refused sign-ins are in Activity**: wrong passwords and two-step codes,
  logins and tokens that aren't let in. Repeats are counted, so guessing
  can't fill the list. So are signing out, and the first visit in a day from
  an address through Tailscale or a proxy.
- **Logs → Gateway** shows the gateway's own log, also while the server
  sleeps. Secrets in it are masked. It is kept in `gateway.log` in the
  gateway's data folder, 2 MB at most.
- **Logs → Model use** lists when the panel asked a model something, with
  tokens, time and errors (docs/CHAT.md).
- An action the assistant suggested says so in Activity.

### Security

- Builds: a `root: true` step (only with `BUILD_ROOT=yes`) could leave a
  set-user-ID program in its workspace that another account on the server
  could start while the build ran, and become root. The workspace is now in
  a folder only root can enter. Affects 0.12.0 to 0.15.0.
- App definitions are checked more strictly. Text must be one plain line,
  and paths plain paths, so a signed definition can't add settings of its
  own to the file the container runtime reads. Only someone holding a
  signing key the server trusts could have used this. The official
  catalogue never did.
- An app's media folder can no longer be a link that leads out of the media
  folders. An app that writes there could have planted one, to `/etc` for
  example, which the next app given that folder would have reached. If you
  made such a link yourself, add the folder it leads to to `APPS_MEDIA_ROOTS`
  in host.env and run `sudo cirrusux-setup apply apps`, or the app's next
  update is refused.

### Changed

- A media folder that doesn't exist is made at the install. An install is
  refused, with the reason, when a folder's disk isn't mounted or the apps'
  user can't use the folder.
- Audiobookshelf runs as the apps' own user. The next update or change of
  settings gives it its files.
- With Podman, apps wait for the disks of all their folders at boot.
- The firewall lets containers look up names on Podman's own networks. Run
  `sudo cirrusux-setup apply firewall`, then confirm it.
- Familiar buttons such as edit, delete, download, refresh and undo are now
  icons. Hover, focus or hold one to see its name. Main actions, dialogs and
  risky or unusual actions keep their words.
- Apps from CirrusStore are paused while a backup reads their files, so
  databases are copied whole. They don't answer meanwhile, usually for a few
  minutes. `BACKUP_PAUSE_APPS=no` leaves them running. On a server you
  already have, `sudo cirrusux-setup apply backup` brings this and the two
  new backup features.
- An app update stops the app while its settings and data are copied, so
  the copy can be relied on. It is refused first if the disk has no room.
- The update check offers one major version at a time, since some apps
  (Nextcloud) can't skip one.

- The panel's text is shorter and plainer: titles, buttons, descriptions,
  confirmations, errors, and the sign-in pages. The same thing has the same
  name everywhere. Some renames: **Full access** and **View only** for
  connected apps, **Import** and **Require passing builds** for Git,
  **Automatic builds**, and **Restore**.
- Background moved into tips: an ⓘ after a title opens on hover, tap or
  keyboard focus. A button that can't be pressed says why the same way.
- docs/WORDING.md has the rules for text in the panel.
- Activity shows how things ended: why an action failed, and a connected
  app's command with its exit code, or that it was stopped or never started.
- Activity also says how what was started ended: installs, updates and
  removals of apps, system updates, backups and virus scans.
- Activity shows the newest 1000 changes instead of 200.

### Fixed

- A message sent the moment a chat answer ends is no longer refused with "still being answered".
- `cirrusux updates` no longer offers a release older than the one a machine
  has.
- The file manager opens when `STORAGE_ROOTS` names a folder that is a media
  folder too. It stayed on "Loading…".
- The gateway's log no longer warns about every build record at each start.
- Going back to an older release works when it lacks a module this one has,
  and moves nothing when the older release's check fails. It used to stop
  halfway, with the new programs still running.
- Reloading the Terminal page left its session running out of sight for 30
  minutes. After four reloads no terminal could be opened.
- Text pasted into the terminal could hide codes that make the shell run it
  at once. They are taken out.
- A download stopped in the browser went on reading on the server, and kept
  it awake for up to six hours.
- An action always gets an entry in Activity. One the server never picked up,
  one it didn't answer for within four minutes and one cut off by a gateway
  restart used to leave nothing. An answer that comes up to an hour late is
  added, also after a restart. The unfinished ones are kept in `queue.json`
  in the gateway's data folder; nothing is run again from it.
- A connected app's command can't hide behind its first 300 characters:
  Activity says when there is more or when the app gave it input, and
  **Show all…** has everything. Passwords in it are masked as before.
- Activity no longer looks nearly empty after its file is archived at 5 MB
  and the gateway restarts.
- A newer app definition no longer fails to install over choices it has
  dropped, asks for a folder it adds, checks the ports it adds, and never
  moves an app back to an older version than the one it runs.
- Apps no catalogue lists any more (an expired or removed catalogue) are
  still checked for updates.
- The Installed page shows how much memory each app uses. The column was
  always empty on a real server.
- An installed app's page shows the ports and folders it really uses.
- The Logs page dropped the newest lines of an app that writes a lot; now the
  oldest go. A long answer no longer holds up the server's other actions for
  a minute, and services show up to 500 lines instead of 300.
- A download that stopped part-way says so in Activity.
- After a power cut in the middle of a write, the next change in Activity is
  no longer lost.
- The log of sleeping and waking is cut to its newest 1 MB past 2 MB, and the
  virus scan's is started afresh past 5 MB. The second needs setup run again.
- The morning digest counts every action of the day, not at most 100.
- Git access tokens made while signed in with the home network password are
  deleted when that password is switched off. They used to work again once a
  new password was set, without showing in the owner's list, which now has
  every token.
- Git hosting: the page of a repository too damaged for git to read opens again, with a notice and its Settings, where the health check's findings are. It answered `CG-904` before.

## [0.15.0] - 2026-12-26

### Added

- Git hosting: a **health check**. The gateway reads every repository whole
  once a week (`git fsck`), tidies the ones that pass, and marks a damaged
  one in the list, on its Settings tab and in Activity (`CG-315`). **Check
  now…** does it at once. `CIRRUS_GIT_CHECK_DAYS` sets how often; `0` stops
  it (docs/GIT.md).
- Git hosting: Deleted repositories says how much room they take together,
  and can delete for good everything deleted more than 30 days ago.
- Git hosting: the Branches tab lists refs a push made that are neither
  branches nor tags, such as `refs/notes/commits`.
- Git hosting: **releases** kept on this server. A tag gets a title, notes
  and files to download, on the repository's new Releases tab, with drafts,
  pre-releases and notes written from the commits. A pipeline's `release:`
  makes one here whether or not the repository is copied to GitHub, and
  takes `draft:`, `prerelease:` and `github:`. Files stay as long as the
  release does. Scripts can download, make releases and add files with an
  access token (docs/GIT.md).
- Git hosting: tags can be made in the panel, with a message, and start the
  builds a pushed tag would.
- Builds: **test results and coverage**. A pipeline names its report files
  under `reports:` (JUnit XML, `go test -json`, Cobertura, JaCoCo, LCOV, Go
  cover profiles), and the build's page lists each failed test, whether it
  is new, the slowest tests, and coverage beside the default branch's.
  `min_coverage` fails a build that covers less.
- Builds: `matrix:` runs a step for several versions, `services:` runs
  databases and the like beside a step, and a step can have its own
  `timeout:` and `retries:`.
- Builds: **Run again** builds the same commit once more, and a repository
  without a pipeline gets one to start from.
- Git hosting: **Tests before the default branch**, off by default: the
  default branch only takes commits whose builds passed (`CG-220`).
- **Chat**: a page for talking to a language model about this server or
  anything else. Answers appear as they are written, with tables and code
  laid out; conversations are saved on the gateway for each person; an
  answer can be stopped or asked for again, a message edited, and the model
  changed part-way. See docs/CHAT.md.
- **Settings → Models**: the owner sets up the models the chat can use,
  in the panel. It finds Ollama, LM Studio and llama.cpp on the gateway and
  the server, takes another computer's address, downloads a model through
  Ollama, and has Anthropic, OpenAI, xAI, Google Gemini and OpenRouter
  ready for a key. A key is kept in a file only the gateway can read and is
  never shown again.
- **Settings → Connected apps**: the AI app on your own computer, such as LM
  Studio with a model that runs there or Claude Desktop with a hosted one,
  can use the server over MCP. It is off until the owner switches it on.
  Each app is let in by the owner on a page of the panel's, either only to
  look or to do anything: start and stop apps, sleep and wake, read logs,
  and run commands as one account the owner picks. Everything it does is in
  Activity with the app's name, and it can be cut off at any time. Apps that
  can't sign in take a key. See docs/MCP.md.
- Pull requests in Git hosting: a **Pull requests** tab on every
  repository, where a branch gets a number, a title and a description, and
  a page with all its commits and changes against the branch it should go
  into. A pull request follows its branch as you push, is marked merged by
  itself once the other branch holds its commits, and can still be read
  after its branch is deleted (docs/GIT.md).
- Merging a pull request from the panel: with a merge commit, as one
  squashed commit, or by moving the branch forward. The page says whether
  the two branches join by themselves and names the files that clash. A
  merge starts what a push starts, and Activity can undo it while it is
  still the branch's newest commit and hasn't been copied to GitHub. It
  needs git 2.38 or newer on the gateway's machine.
- **Merge when builds pass** on a pull request: the commit the merge would
  put on the branch is built first, and the branch moves to exactly that
  commit once every build passes. A failed build ends the wait, and a push
  to either branch starts it over. The page shows each pipeline's build
  with its test results and coverage. With Tests before the default branch
  on, it is the way to merge into the default branch from the panel.
- Notes on a pull request, in Markdown, kept after it is merged or closed.
- A push says where its pull request is, or where to open one for a new
  branch, and `git push -o pr` opens one (`-o pr.title=`, `-o pr.base=`).
- Scripts can list, read, open, edit and close pull requests and add notes
  with an access token, beside the clone address. Merging stays in the
  panel.
- Error codes CG-701 to CG-720 for pull requests (docs/GIT-ERRORS.md).

### Changed

- **One person only, everywhere.** Exactly one account opens the panel, the
  owner's. If `CIRRUS_ALLOWED_USERS` holds several logins, only the first
  counts: 0.14.0 let each in as an owner. **Before upgrading, check that
  yours is first.** The others' passwords, access tokens and old invite
  links open nothing, and the People page lists them for removal.
- A Tailscale login added after you made your account with the home network
  password now opens that same account instead of making a second one.
- The home network password switches off once you have signed in with the
  account you made with it. `sudo cirrusux-setup panel-passwd` sets a new one.
- The Accounts page no longer makes login accounts on the server, or puts a
  removed one back. Keys, locking and removing stay.
- `cirrusux-setup init` asks for one login instead of a list.
- A model on your own network is sent what the chat reads from the server
  as it is, but for passwords and keys, and doesn't count against the daily
  token budget. A hosted service still gets it masked.
- The assistant waits for a slow model: up to five minutes for the first
  word, where it used to give up on a model that took over a minute.
- The model settings in `gateway.env` keep working, and now show on the
  Models page.
- The GitHub Actions workflows are gone: `make ci` runs every check, and
  releases are built and signed on the maintainer's machine, as they have
  been since 0.12.0.

### Fixed

- `cirrusux-setup tailscale` added the machine's Tailscale login to the ones
  that open the panel, beside the owner's. It now only fills in a login when
  there is none, and says so when the two differ.
- Git hosting: an import is checked as a push is. Damaged objects, and the
  file names and `.gitmodules` tricks that attack whoever clones, are
  refused (`CG-429`).
- Git hosting: one repository git can't read no longer takes the whole list
  of repositories away. It is listed as damaged, and the others open.
- The assistant no longer sends a temperature with each question, which
  Anthropic's newer models refuse.

## [0.14.0] - 2026-12-26

### Added

- A first-launch setup in the panel: on a machine `cirrusux-setup init` has
  just set up, six short steps cover how the panel looks, your sign-in, when the
  server sleeps, backs up and scans, the optional pages and a first app.
  Nothing on the server changes before the last step, which lists every
  change. It can be left and finished later, and run again from Settings. A
  server that already runs CirrusUX isn't sent into it (docs/SETUP.md).
- Signing the panel's machine in to Tailscale from the panel, with a link or
  a QR code, while setup is open.
- `sudo cirrusux-setup panel-setup` lets the panel switch optional pages on
  for 7 days, and `cirrusux-setup settings` changes the schedules by hand.
- Backups can run at several times, a scan can run only when you ask
  (`SEC_AV_SCHEDULE=off`, with a **Scan now** button on Security), and a
  server can be set to never sleep by itself (`SLEEP_IDLE_MIN=0`).
- A 12 or 24 hour clock, in Settings.
- **People** (Server → People): an account of the panel's own for its one
  user, the owner. Sign in with Tailscale, or with a password and a 6-digit
  code on the local address, with recovery codes and rules you choose. The
  panel is for one person for now, and the gateway refuses anyone else. See
  docs/PEOPLE.md.
- **File manager** (Data → Storage), off by default: browse every drive the
  server is set up with, upload, download, rename, move, delete with undo,
  and set permissions. `files` in `CIRRUS_FEATURES`, or `FILES=yes`
  (`read` to only look) in helper.env. See docs/FILES.md.
- File transfer shows what was sent and received, by whom, with a chart of
  the week and who reaches which folder.
- **Builds** across all repositories: what is running and waiting, every
  pipeline with its next time, and the history.
- Repositories show a year of commits as a heatmap, and you have a Git
  profile. A repository's settings open from the list.
- **Put to sleep now**, on a server that sleeps. It waits for a running job.
- Search (Ctrl K) also finds actions, apps, repositories and past activity.
- Activity can be filtered, searched and downloaded.
- Git hosting: every failure has a code, such as `CG-301`, that stays the
  same between releases. It ends the message in the panel, in git's own
  output, in Activity and in the gateway's log. The panel links each
  one to what it means and what to do, with a button that copies it for a
  report, and docs/GIT-ERRORS.md lists them all.
- Git hosting: **Bring in from GitHub**, beside Copy now, fetches a
  repository's GitHub copy once and moves this server forward to it: a
  pull request merged there no longer needs a clone in between. Nothing
  here is overwritten or deleted.
- Git hosting: protected tags. A push can't move or delete version tags
  (`v1.2`, `1.0.0`) unless the repository's Settings allow it; they can
  also cover every tag or none.
- Builds: a branch whose newest commit says `[skip ci]` starts no builds
  when pushed.
- Git hosting: an access token can be for one repository only, and can
  have an end date.

### Changed

- The panel refuses reads of its API that another website starts, such as a
  link that would begin a download.
- A new look for the whole panel, and a menu in groups: Apps, Data, Code and
  Server. Services and Media are now under **Installed**, the Changelog page
  is **Activity**, and the theme editor is in Settings.
- Every page opens with a sentence that says how things stand, and Home
  starts with what needs you.
- Logins in `CIRRUS_ALLOWED_USERS` become owner accounts, so you keep your
  way in on upgrading. If there are several, each keeps working and the
  People page lists them, so you can remove the ones that aren't yours.
  The shared password of the local address works until you switch it off.
- Home page, theme and wallpaper are kept per login.
- Git hosting: a refused push says in your terminal why and what to do,
  where git showed only its own short reason. A clone or push that fails
  after it has started says why too, instead of an HTTP status number.
- Git hosting: a failed import says whether the other site wanted a
  sign-in, has no such repository, couldn't be reached, or has a
  certificate that isn't trusted.
- Git hosting: version tags of every repository, old or new, can no
  longer be moved or deleted by a push unless its Settings allow it.

### Fixed

- The Accounts page can read, add and remove SSH keys on a real server, and
  lock, unlock, create and remove accounts; the Network page can change DNS.
  The agent's service hides home folders and makes `/etc` read-only, and that
  also stopped the helper it calls. Those commands now run in a short service
  of their own; the agent's own protection is unchanged.
- Creating an account again under a removed one's name says that the SSH
  keys in its kept home folder can log in. It said nobody could.
- Updates no longer says it couldn't reach GitHub when the gateway was only
  restarted during its check, as setup does on a new machine.
- A release's own copy of the guides (`docs/`) was missing some that the panel
  points to.

## [0.13.0] - 2026-12-26

### Added

- `cirrusux-setup init` now does what the guide left to you. It installs
  Tailscale from its own package repository, shows the login link (and a QR
  code) and waits until the machine has joined, then publishes the panel
  and shows the link that allows HTTPS in your tailnet if it's needed. It
  can make the backup key and show you the private half once, ask for your
  media folder, switch on optional pages, print or take the join code of a
  split setup, and turn on the firewall, which undoes itself unless you say
  you still get in. A wrong answer is asked again instead of stopping.
- `cirrusux-setup tailscale` does the Tailscale part on a machine that is
  already set up: installs it, logs in, and publishes the panel.
- A `features` module and `CIRRUS_FEATURES` in host.env switch Git hosting,
  Builds, Terminal, Accounts and Network changes on or off, without editing
  gateway.env or helper.env.
- The panel can be opened straight from the local network, without
  Tailscale or a reverse proxy: `CIRRUS_LOCAL=yes` in host.env (or the
  new question in `cirrusux-setup init`) serves it over HTTPS on port 8443
  with a password of its own, set with `sudo cirrusux-setup panel-passwd`.
  Only private networks may connect by default (`CIRRUS_LOCAL_ALLOW`), the
  password is kept as a PBKDF2 hash, wrong passwords make the device wait,
  and a new password signs everyone out. The gateway makes a self-signed
  certificate and logs its fingerprint unless you give it your own
  (`CIRRUS_LOCAL_TLS_CERT`, `_KEY`). Accounts has a Sign out button there
  (docs/INSTALL.md, "Sign-in").
- Git hosting: protected branches. A repository's Settings tab says
  whether a forced push may replace the history of no branch, any branch,
  or any but the default one (docs/GIT.md).
- Git hosting: partial clones (`git clone --filter=blob:none`) work.
- Git hosting: `git push -o ci.skip` starts no builds for that push.
- Git hosting: the Changelog says what a push changed (branches, new
  tags, deletes, rewritten history, refused changes), not only that one
  happened.

### Changed

- The apps module makes `/srv/media` when it's missing and you haven't
  named another folder.
- Git hosting: the default branch of every repository, old or new, can no
  longer be rewritten by a forced push unless its Settings allow it.
  Before, any branch could.
- Git hosting: a push is checked before it is kept, and one that brings
  damaged objects, or file names and `.gitmodules` that attack a clone,
  is refused.

### Fixed

- `cirrusux-setup check` counts every change. It could end with "Nothing to
  change" after listing one, and on a new machine that publishes the panel
  the list shown before the question stopped early.
- In a tailnet without HTTPS certificates, setup waited for ever at
  `tailscale serve` and hid the link that switches them on. It shows the
  link, stops waiting after a while, and says so if the panel isn't
  published.

## [0.12.0] - 2026-12-26

### Added

- Builds: `release:` in a pipeline turns a passed build of a tag into a
  release on the repository's GitHub copy, with the files the build kept.
  The gateway publishes it with the token of Copies to GitHub, so no step
  sees a token and a release needs no secret (docs/BUILDS.md).
- Builds: a passed build that keeps files gets a record of what was built
  from which commit, signed with the gateway's own key and checked with
  `ssh-keygen -Y verify`. It stands where GitHub's build attestations
  did, and goes out with a release.
- Git hosting can tag releases: name the file that holds a repository's
  version (`VERSION`, `Cargo.toml`, `package.json`) under Settings, and a
  push that changes the version on the default branch tags the commit
  `v<version>`. The tag builds like one you pushed.
- docs/BUILDS.md says how to test systemd units in a build: a container
  with systemd inside a privileged step.
- Builds at set times: a pipeline lists them under `schedule:` (`hourly`,
  `daily 03:00`, `weekly mon 03:00`), and they count once the
  repository's owner turns them on under Settings, **Builds by
  themselves**. The default branch is what builds; no secrets, as for
  builds on push (docs/BUILDS.md).
- Builds: a step marked `privileged: true` has the whole machine, for GUI
  tests that load `vkms`, Docker inside a job and Flatpak builds. Only in
  repositories the server's owner names in `BUILD_PRIVILEGED` in
  helper.env; nothing holds such a step in, so read docs/BUILDS.md first.
- Git hosting can copy repositories to GitHub: every so many hours, when
  a change's builds pass, or on every change, set for all repositories or
  one at a time, with a **Copy now** button. It needs a GitHub token,
  kept on the gateway, and never overwrites or deletes anything on GitHub
  (docs/GIT.md).
- Builds: `git: true` in a pipeline adds a `.git` folder with the last 50
  commits to the workspace (`git: full` for every branch and tag), so
  `git ls-files`, `git describe` and the like work in a step.
- Builds: `sources:` puts other repositories kept on this CirrusUX into
  the workspace, each in its own folder, so repositories can share
  scripts (docs/BUILDS.md).
- Builds: pushing a tag starts a build under any pipeline that lists it
  under `tags:`, and a pipeline other than `build.yml` builds the
  branches it lists under `branches:`. As before, builds a push starts
  get no secrets.
- Builds: a step marked `always: true` runs even after an earlier step
  failed, and one marked `allow_failure: true` doesn't fail the build.
  A pipeline can have up to 50 steps (was 20).
- Builds keep files: `artifacts:` in a pipeline names files and folders to
  keep when the build ends, passed or failed, and the build's page offers
  them as one download. Up to `BUILD_ARTIFACTS_MB` (256 MB) a build; the
  panel keeps those of each repository's 10 newest builds
  (docs/BUILDS.md).
- A repository can keep more pipelines beside `.cirrus/build.yml`, such as
  `.cirrus/release.yml`. The Builds tab offers the choice; they run only
  when started by hand.
- Builds: a step can ask to run as root inside its container
  (`root: true`), to install packages with `apt-get` or `pacman`. Off
  unless the server's owner sets `BUILD_ROOT=yes` in helper.env; the
  step still has no privileged mode, devices, mounts or network settings.
- docs/BUILDS.md has a guide for moving a GitHub Actions workflow over,
  and CirrusUX has its own `.cirrus/build.yml` and `.cirrus/release.yml`.
  `make test-go` and `make test-web` are the two halves of `make test`.
- Builds take turns: the server runs up to `BUILD_MAX_PARALLEL` builds at
  once (2 unless set in helper.env), and only one build at a time uses a
  cache folder. A build that waits says why in its log, can be cancelled,
  and its time limit counts from when it starts (docs/BUILDS.md).
- Accounts: **Allow the panel's terminal** asks its own question first. It
  says that anyone who can use the panel can then log in as that account,
  and that for an administrator this is a way to root.
- `make lint` runs staticcheck and deadcode at pinned versions, and CI
  runs it.
- `make ci` runs everything the test workflow runs, and
  `make release-local V=x.y.z` builds a release from its tag on your own
  machine (and publishes it with `PUBLISH=1`), for when GitHub Actions
  can't run. Sign such a release with
  `scripts/sign-release.sh vX.Y.Z --no-attestation` (CONTRIBUTING.md).

### Changed

- Terminal: a session no longer closes as idle while output is still
  reaching an open page (a long build, a log being followed). It still
  closes after 30 minutes with nothing typed and nothing new on screen,
  and after 12 hours whatever it is doing.
- Terminal: typing is sent in batches. Whatever is typed while one
  request is on its way goes in the next, so a slow link no longer queues
  a request for every key, and a large paste is cut to size.

- Add a source (CirrusStore) no longer fetches a catalogue from this
  machine or its own network: the address is whatever a signed-in person
  types, and the check is on the address actually connected to, redirects
  included. `CIRRUS_STORE_PREVIEW_PRIVATE=1` in gateway.env allows it for
  a source you host at home. Sources root trusted aren't affected.
- A built panel whose gateway is down, restarting or refusing the sign-in
  now says it can't reach the gateway, with a Try again button, instead
  of showing the demo's sample data as if it were the server. A static
  host with no gateway still runs the demo.
- SECURITY.md says what Accounts, Network changes, Terminal and Builds
  let the panel do and how to leave each out; README, the roadmap and
  the example settings files (`CIRRUS_TERMINAL`, `CIRRUS_GATEWAY_NAME`,
  `STORAGE_ROOTS`, `FTPS_UID`, `FTPS_GID`) are up to date; the Git
  hosting design and plan moved to `docs/history/`.

### Security

- Builds: a secret's name could reach the environment of the container
  runtime's client, which the helper runs as root. A secret named after
  a setting that client or its loader obeys (`LD_PRELOAD`,
  `CONTAINERS_CONF`, `DOCKER_CONFIG`, `DOCKER_HOST`) let whoever could
  set a secret and start a build run code as root on the server. Secrets
  now reach a step as read-only files that its own shell loads, and
  nothing from a build enters root's environment. No release could be
  attacked this way: in 0.11.0 and 0.11.1 every build stopped before its
  first step (fixed below), so the flaw was never reached.
- Builds: handing a cache folder to the build user no longer follows a
  link that another build of the same repository swaps in mid-way.

### Fixed

- Builds never ran: the server took every command that worked as one that
  failed, so each build stopped at its first, saying the firewall rules
  couldn't be loaded. Since 0.11.0.
- A release built without a `.git` folder (a CirrusUX build) is stamped
  with its commit, from `CIRRUS_COMMIT`, instead of `unknown`.
- Accounts: a new account never gets the number of a removed one whose
  home folder was kept, so the old files don't become the new person's.
  The same name again gets its old number, and its files, back.
- Accounts: creating an administrator says that `sudo` needs a password,
  set on the server with `sudo passwd NAME`; before, the account could
  log in but not use `sudo`, and nothing said why.
- Accounts: adding a key is refused, with the reason, when sshd reads
  keys from somewhere other than `~/.ssh/authorized_keys`. The key used
  to be written to a file sshd never looked at.
- Network: a change the server undid by itself after two minutes now has
  its own Changelog line. The Changelog used to show it as still set.
- `make test-host` passes shellcheck 0.12.

## [0.11.1] - 2026-12-11

### Changed

- The web panel is built with svelte 5.60.2, @lucide/svelte 1.87.0 and
  vite 8.4.1 (Dependabot minor and patch updates).

## [0.11.0] - 2026-12-11

### Added

- Build secrets and caches: a repository's Settings tab holds write-only
  secrets that a step names in `secrets:`, and `cache:` keeps a `/cache`
  folder between builds. Builds from pushes never get secrets, and pushed
  and hand-started builds have separate caches (docs/BUILDS.md).
- Builds on push: a repository's Settings tab can build every push, once
  the server is awake or waking it if it sleeps. Off until turned on.
  Pipelines can list the `branches:` a push builds (docs/BUILDS.md).
- Accounts page: **Add an account** makes a standard or administrator
  account with a home folder, no password and no key (add a key to let it
  in), and **Remove account** removes one made from the panel, keeping its
  home folder and files. Never the last admin who can log in. Confirmed,
  logged and undoable (sudoers `CIRRUS_ACCOUNTS`).
- Network page: change DNS servers and search domains (a systemd-resolved
  drop-in) and Tailscale's DNS and subnet routes (`NETWORK_EDIT=yes` in
  helper.env, sudoers `CIRRUS_NETWORK`). A change undoes itself after two
  minutes unless you press Keep, so a wrong setting can't lock you out;
  the undo survives the panel being cut off, and one that outlived a
  reboot is undone first. IP addresses are left to the server on purpose.

### Fixed

- `scripts/sign-release.sh` finds Proton Pass's agent whether it is the
  pass-cli daemon (`~/.ssh/proton-pass-agent.sock`) or the desktop app's
  (`~/.ssh/proton-pass-ssh-agent.sock`), using whichever offers the
  release key, when `SSH_AUTH_SOCK` is unset.

### Security

- Builds need Go 1.27.5 or newer, which fixes standard-library
  vulnerabilities in Go 1.27.4 (GO-2026-7052, GO-2026-7037 and others).

## [0.10.0] - 2026-11-19

### Added

- Accounts page (`ACCESS=yes` in helper.env): the server's login accounts,
  their SSH keys with security keys (passkeys) marked, one-time codes, and
  sshd's login settings. Add and remove SSH keys and lock or unlock
  accounts, each confirmed, logged and undoable (sudoers `CIRRUS_ACCOUNTS`).
- File transfer page: SFTP and FTPS status, addresses to connect to, and a
  warning if FTPS ever allows plain FTP or anonymous logins.
- Network page: interfaces, addresses, gateway, DNS and Tailscale, read
  without root. It changes nothing.
- Terminal page (`CIRRUS_TERMINAL=on` on the gateway): SSH and SFTP to the
  server in the browser through OpenSSH, signed in by sshd as any client
  is. Opening and closing sessions are logged.
- CirrusStore: **Add a source** in the Store's Sources card checks a
  third-party catalogue before you trust it. Give its URL and the
  publisher's public key (the whole `NAME.pub` line, or its last field);
  the gateway fetches the catalogue once, checks every file against that
  key exactly as Check CirrusStore would, and lists its apps with any that
  would be left out or clash with an app you already have. It shows the
  key's fingerprint to compare with the publisher's, and the
  `STORE_SOURCES` entry to add on the server. Nothing is kept and nothing
  changes on the server: trusting a source is still done by root, with
  `cirrusux-setup apply store`.
- Builds: a repository's `.cirrus/build.yml` lists steps (an image and
  commands), and **Run build** on its new Builds tab runs them on the
  server, each in a fresh container as an unprivileged user, on a network
  of its own that reaches the internet but not your local network. The tab
  shows each step and the log as it runs, and a build can be cancelled.
  Off until `BUILDS=yes` in helper.env (docs/BUILDS.md). Upgrading adds
  the `build-job` and `build-cancel` sudoers lines it needs.
- `cirrusstore sign` and `index` can sign through an SSH agent
  (`-agent -pub NAME.pub`), so a catalogue's signing key can stay in a
  password manager that runs one instead of in a file. `cirrusstore
  fromssh` makes a CirrusStore public key from an OpenSSH Ed25519 one.
- `scripts/verify-release.sh vX.Y.Z` checks a published release the way
  `install.sh` does (signature, then every file's checksum) without
  installing it. `scripts/sign-release.sh --check-agent` checks that the
  SSH agent (Proton Pass's by default) offers the release key before a
  release is tagged, and signing now checks the agent first, shows why the
  agent refused, and verifies the signature GitHub serves afterwards.
  CONTRIBUTING.md walks through signing and what to do when the agent
  doesn't offer the key.

### Changed

- The built-in catalogue matches the official CirrusStore catalogue again:
  Home Assistant 2026.11.1, Nextcloud 35.0.2-apache's rebuilt digest, and
  Picard from `jlesage/musicbrainz-picard` v26.11.1 (Picard 3.0.4), which
  also runs on arm64.

### Security

- The panel answers only on names it knows: addresses, short names,
  `*.ts.net`, this machine's name, `CIRRUS_GIT_URL`'s host and the new
  `CIRRUS_HOSTS`. A web page that points its own name at 127.0.0.1 (DNS
  rebinding) could otherwise reach the gateway from a browser on the same
  machine, set the identity header itself and use the panel and Git
  hosting. With a reverse proxy (`CIRRUS_AUTH=header`), set `CIRRUS_HOSTS`
  to its name: until then any name is still answered, and the gateway
  warns at start.
- The panel can be served on a Unix socket (`CIRRUS_SOCKET`) that only
  the front end can open. Only requests through it are signed in, and
  127.0.0.1 keeps just the agent's routes, so no other program on the
  machine can pose as a signed-in person by sending the identity header to
  127.0.0.1. With `CIRRUS_TAILSCALE_SERVE=yes`, `cirrusux-setup apply` moves
  the panel onto `/run/cirrusux-gateway/gateway.sock` when Tailscale can
  serve a socket, and warns when it can't. A reverse proxy can be pointed at
  it (`CIRRUS_SOCKET_GROUP`, docs/INSTALL.md).
- `CIRRUS_DEV=1`, which signs everyone in, is refused unless
  `CIRRUS_LISTEN` is a loopback address.
- The agent refuses a `CIRRUS_GATEWAY_URL` that would send its token
  unencrypted (plain `http://` to anything but this machine or a Tailscale
  address), and follows no redirects, which could carry the token along.
- A Git import no longer lets git follow redirects: the gateway follows
  them itself, refusing any that lead inside your network, so a public
  address can't redirect an import to the router or another LAN service.
  Renamed repositories that redirect still import.
- An app definition's `website` must be an `https://` address, so a
  third-party CirrusStore source can't put a `javascript:` link in the panel.

## [0.9.0] - 2026-11-18

### Added

- CirrusUX can be upgraded from the panel. The Updates page shows the
  latest release beside what each machine runs, with an Upgrade button when
  a newer one is out and "Back to…" for the release before. Each asks
  first, runs the same `cirrusux-setup upgrade` or `rollback` as at a
  terminal, as a background job, and is logged with its undo. In a split
  setup the gateway machine and the server each have their own button; the
  gateway machine gets the root helper and one sudoers rule for this
  (`/etc/sudoers.d/cirrusux-upgrade`), which `CIRRUS_ACTIONS=no` leaves out.
  Run `sudo cirrusux-setup upgrade` once more at a terminal to get to this
  release; from then on the panel can do it.
- The gateway asks GitHub once a day which CirrusUX release is the latest,
  and whenever you press Check now. This is the one thing CirrusUX looks up
  without being asked; `CIRRUS_UPDATE_CHECK=off` in `gateway.env` stops the
  daily check. Nothing is installed until you confirm it.
- Releases are signed. `install.sh` (and so `cirrusux-setup upgrade` and the
  panel) unpacks a release only if its `SHA256SUMS` carries a signature from
  the release key, which is kept away from GitHub. A release from before
  signing installs with `install.sh --unsigned`. It needs `ssh-keygen`
  (the `openssh-client` package). `scripts/sign-release.sh` signs a release.

### Changed

- The Updates page is shown on every server, not only those with the apps
  module, since CirrusUX's own release is there.
- A version mismatch between the gateway and the server no longer switches
  off the upgrade that ends it, and its notice points to the Updates page.

## [0.8.1] - 2026-11-11

### Fixed

- On a fresh server, setup stopped at the `sleep` module with "cannot stat
  /proc/sys/net/netfilter/nf_conntrack_acct": the kernel hadn't loaded
  connection tracking yet. Setup now loads `nf_conntrack` first, and at
  boot through `/etc/modules-load.d/`. Found on a clean Debian 13 install;
  running `sudo cirrusux-setup apply` after upgrading finishes the setup.
- Setup stopped on Ubuntu 26.04, whose sudo is sudo-rs: it rejected
  CirrusUX's sudoers files over `!requiretty`, a setting it doesn't know,
  and nothing was applied. The files no longer set it (Debian and Ubuntu
  never turn `requiretty` on). Tested on Ubuntu 26.04.1: setup, the agent's
  root calls, logs and app installs all work under sudo-rs.
- A gateway without Tailscale (a reverse proxy signs people in) logged a
  warning every 20 seconds; it now logs it once. The panel's notice about
  it is unchanged.

## [0.8.0] - 2026-11-11

### Changed

- The roadmap has a "Road to 1.0" section: the steps left before 1.0.0, and
  what 1.0 keeps stable (settings, split setups one minor version apart,
  saved boards, the CirrusStore format and the install layout). `.deb`
  packages and built-in accounts move to after 1.0.
- The finished November 2026 audit moved to `docs/history/`.

### Fixed

- Right after setup, or at boot when the agent starts before the gateway,
  the panel said the server wasn't awake for up to 5 minutes: the agent's
  first report failed and it waited a full interval to try again. It now
  retries every 15 seconds for 3 minutes.
- After a quick app install, update or removal, the panel could take up to
  5 minutes to show it, and refused to remove an app it had just installed.
  The agent's report straight after the action could miss the job, whose
  status was only written once it started, so it didn't report again until
  a whole interval later. The job now shows as running as soon as it's
  accepted.
- `cirrusux-setup init` now adds the `store` module along with apps, as do
  the examples in INSTALL.md, so `host.env` shows the catalogue setting.
  (Corrected after release: the official catalogue was already trusted
  without the module; it's only needed to turn it off or add others.)
- Updates could offer an older build as an update: LinuxServer restarts its
  build counter, so Sonarr `4.0.20.3014-ls329` came before `-ls4`. An update
  now has to raise the version numbers; a rebuild of the same version isn't
  offered.

## [0.7.1] - 2026-11-09

### Added

- The official CirrusStore signing key's public half is built in
  (`internal/store/official.pub`, fingerprint
  `SHA256:dkYf4/3zSROcaLiUWxNg72QUjAgz/TymfRKE5bOZq4o`), so panels can check
  and fetch the official catalogue once it's published.

### Fixed

- The release workflow skips build attestations while the repository is
  private, since GitHub only keeps them for public repositories. v0.7.0's
  release stopped at that step and published nothing, so 0.7.1 is the first
  release with bundles.
- Two checks in `cirrusux-setup init` and `rollback` are written as plain
  `if` statements, which newer shellcheck versions require.

## [0.7.0] - 2026-11-07

### Added

- Git hosting, off by default (`CIRRUS_GIT=1`): Git repositories kept by the
  gateway, so your own server is the remote instead of GitHub. Clone, push
  and pull over HTTPS (`git http-backend`), signed in through `tailscale
  serve` or with access tokens made in the panel. The new Git page creates,
  imports, renames and deletes repositories and browses files, commits,
  branches, tags and diffs. Every change is confirmed, logged and undoable
  (deleted repositories wait in Deleted repositories), and works while the
  server sleeps. See docs/GIT.md.
- An easier install:
  - **`install.sh`:** downloads the release for this CPU, checks it against
    `SHA256SUMS` and unpacks it to `/opt/cirrusux/releases/vX.Y.Z`, with a
    `current` link. Then it starts `cirrusux-setup init`. `--from DIR` installs
    a release you've already downloaded.
  - **`cirrusux-setup init`:** asks a few questions, filling in the time zone,
    the Tailscale login and the wired network card where it can find them. It
    writes `host.env`, shows the check, and applies it once you agree.
  - **`cirrusux-setup pair` and `join`:** connect a split setup's gateway
    and server with one code, in place of a token made by hand and copied
    into two files. The server's agent now reports its MAC address
    (`CIRRUS_WAKE_IFACE` picks the card), so `CIRRUS_WAKE=wol` no longer
    needs `CIRRUS_WAKE_MAC`.
  - **`cirrusux-setup upgrade [VERSION]` and `rollback`:** move to another
    release and back. Both show the check and ask first; `-y` skips the
    question.
  - **`CIRRUS_TAILSCALE_SERVE=yes`:** publishes the panel on the tailnet
    with `tailscale serve`, as a logged change.
- Split setups that are part-way through an upgrade: the agent now reports
  which protocol it speaks and which actions it runs. The gateway refuses an
  action the server's older agent doesn't know (409, with a plain message)
  instead of letting it fail as "unknown action". The panel greys those
  buttons out, and a banner names the machine to upgrade. The protocol number
  (`snapshot.Protocol`) changes only when the snapshot or command shapes do.
- `minVersion` in CirrusStore app definitions and index entries: the oldest
  CirrusUX that can install the app. A panel that's older lists the app as
  "Needs CirrusUX X.Y.Z" and won't install it or update to it, instead of
  failing to read the definition. The signature, source and expiry checks
  still come first. Unknown fields in the signed index are now accepted, so
  publishers can add entry fields without breaking older panels; app
  definitions stay strict. See docs/APPS.md.
- A release workflow: pushing a `v*` tag builds a ready-to-install bundle for
  amd64 and arm64 (`scripts/bundle.sh`: binaries, setup and docs). It
  publishes them with `install.sh`, `SHA256SUMS` and build attestations.
  `make build-go` builds the binaries without the UI.
- `CIRRUS_GIT_IMPORT_PRIVATE=1` lets Git import copy from addresses inside
  your own network, which are refused otherwise.

### Changed

- UI dependencies updated: Svelte 5.57.3, svelte-check 4.7.8, Vite 8.3.6,
  Lucide 1.70.0 and the Inter and JetBrains Mono fonts 5.3.0. TypeScript stays
  on 6.0.3 because svelte-check does not support TypeScript 7 yet.
- Setup: `HOST_MODULES` defaults to `base cirrusux`, as in `host.env.example`
  (it was `base`). The default backup paths are defined in one place.
- An OS upgrade records which packages moved, from → to, in the job's detail.
- One reader for the `.env` config files: a `# comment` after a value now
  works in the helper's and the sleep manager's settings too.
- Old job status files in `/run/cirrusux-jobs` are removed after 7 days.
- Sizes use one formatter across the panel; failed Changelog and settings
  loads are logged to the browser console.
- CI runs on pushes to `main` and on pull requests, cancels superseded runs,
  has time limits, and checks Go and npm dependencies for known
  vulnerabilities.
- The private server profile and the original design notes are out of the
  repository: PLAN and PHASES-4-6 now live in `docs/history/`, ROADMAP is the
  one status page, and CONTRIBUTING holds the build and release steps.

### Fixed

- A sleep is no longer lost from the history when `systemctl suspend` times
  out after the machine really slept (it blocks until the resume). The sleep
  manager checks the kernel's suspend counter, or failing that the clocks,
  before rolling the record back.
- On narrow screens the page behind the assistant panel is now inert, so
  screen readers and the keyboard stay in the panel. Its confirm dialogs
  still work.
- The Store's app page greys out Install and Remove when the server's agent
  can't run them yet.
- The base module no longer stops when the machine has no `/etc/localtime`.
- Installing or updating an app with `APPS_BIND` set no longer fails its
  health check. The check was always asked on 127.0.0.1, where nothing
  listens when ports are published on one address, so every install was
  stopped after three minutes and every update rolled back.
- An app job no longer hangs until its 40-minute limit when a command prints
  a very long line.
- A refused app request is recorded at once, instead of waiting for another
  job of the same app to finish first.
- The helper refuses an app request whose job id isn't the one it was sent
  under, so one request can't overwrite another job's status or files.
- Git: merge commits show their files and non-ASCII file names show
  properly; repository sizes are cached for a minute, so the Git page loads
  fast with many repositories; paths starting with `-` can be browsed, log
  path filters aren't treated as patterns, and browsing, downloads and page
  numbers have limits.
- Git: a rename, delete or default-branch change can't race a push, and the
  number of git requests served at once is limited.
- Git: a long import is no longer dropped from the command history, so it is
  always logged with its undo; half-finished imports are cleaned up when the
  gateway starts, and stopping the gateway stops running Git actions.
- CirrusStore keeps the last good copy of an app when its download or
  signature check fails, and swaps its cache so a failed refresh can't empty
  it.
- The assistant's daily token budget is reserved before a question runs, so
  parallel questions can't overshoot it, and providers that report no usage
  are counted by an estimate.
- The sleep manager no longer records a suspend that failed (which logged a
  resume that never happened), and stops commands that hang after 20 s, so a
  stuck `ss` or `conntrack` can't keep the server awake for good.
- Storage: deleted entries no longer come back when a scan finishes at the
  same moment, and Delete only removes what the Storage page lists.
- The helper's log tail skips over-long lines instead of failing, and the
  backup summary reads only the backup script's own "OK" line.
- Firewall: ports in `FIREWALL_PUBLIC_TCP` are open for containers'
  published ports too, not just for services on the host.
- SSH: works with `sshd.service` as well as `ssh.service`, and stops with a
  clear message if neither exists. The timed rollback keeps `CONFIG` and
  `ROOT` when systemd runs it.
- Backup: `*.partial` files left by failed runs are removed after 3 days.
- Panel: a few failed checks while waiting for an action no longer report it
  as failed; overlapping settings saves no longer lose the newest edit; the
  Git "Deleted repositories" list shows an error instead of vanishing; and
  copying an access token says so when the browser blocks it.
- Panel: the assistant closes with Escape and keeps focus while it covers
  the page; the wallpaper and import file pickers have labels.

### Security

- The Docker filter passes on only what the panel shows. Container inspect
  no longer carries each container's variables (passwords and API keys
  among them), mounts or settings, and the container list no longer carries
  command lines. Log reads need a tail of at most 5000 lines.
- The helper runs tools only from root's own folders: the sudoers file sets
  `secure_path` and the helper sets `PATH` itself, so the agent's `PATH`
  can't choose what runs as root.
- Measuring storage moves to the actions part of the sudoers file
  (`CIRRUS_ACT`), so a read-only panel (`CIRRUS_ACTIONS=no`) can't start it.
- The helper checks every subcommand's arguments before it runs, and opens
  an app request so that a file swapped for a pipe can't hold it up.
- The gateway and agent services run with more of systemd's sandbox
  (kernel logs, realtime, set-uid files, personality; and for the gateway
  read-only home folders, kernel settings, the clock and namespaces).
- Git over HTTP asks for sign-in before it says whether a repository exists.
- Git import refuses addresses inside your own network (see
  `CIRRUS_GIT_IMPORT_PRIVATE`), keeps an import password out of git's
  command line, and drops query strings from addresses it logs.
  `GIT_SSL_NO_VERIFY` is no longer read from the environment.
- Pushes over the size limit are refused up front, and the limit holds after
  unzipping too.
- The official CirrusStore source always uses the signing key built into
  CirrusUX, never keys reported by the agent.
- The firewall's lockout guard checks IPv6 SSH sessions against the allowed
  networks instead of assuming they are allowed.

## [0.6.1] - 2026-11-03

### Fixed

- The ftps module's passive port check is written so ShellCheck 0.9 (the
  version CI uses) accepts it. Its behaviour is unchanged. v0.5.2 and v0.6.0
  failed CI on this lint step only.

## [0.6.0] - 2026-11-03

### Added

- CirrusStore's online catalogue: apps and newer versions published as
  signed static files, so they arrive without a CirrusUX release. Each app
  is an Ed25519-signed envelope with its source, a serial and an expiry;
  the index is signed too. Nothing is fetched until the owner presses
  **Check CirrusStore**, through `HTTPS_PROXY` if it's set, and verified
  files are cached in `CIRRUS_DATA_DIR/store/`.
- Third-party sources: the `store` setup module writes `STORE_SOURCES` to
  `/etc/cirrusux/store.d/` (root only), and `STORE_OFFICIAL=no` leaves the
  official catalogue out. The panel's Sources card lists each source's URL,
  key fingerprint and status (ok, expired or unreachable), but can't add one.
- The root helper verifies every signed definition again (signature,
  source, expiry, serial) before an install or update runs, so a
  compromised gateway or panel can't add an app or replay an old one. App
  records keep the source, serial and exact definition installed, plus the
  previous ones for a rollback.
- Definition updates: an app whose source has a newer serial (new ports,
  settings or pin) shows on the Updates page as a new definition.
- `cirrusstore`, the publisher tool: `keygen`, `sign`, `index` and
  `verify`. `make store-site KEY=…` builds the official catalogue from the
  built-in apps.
- Source badges on apps, search on the CirrusStore page, and apps from two
  sources with the same id listed with the reason one is unavailable.
- Docs: APPS.md is now "Publishing to CirrusStore" (envelopes, serials,
  expiry, hosting your own source), SECURITY.md describes the trust model,
  and CONFIG.md the store settings.

### Changed

- The app store is called CirrusStore wherever people see it. Routes,
  packages and settings keep their names.
- An official definition with the same id as a built-in one replaces it
  once the catalogue has been checked; the built-in apps stay as the
  offline fallback.

## [0.5.2] - 2026-11-03

### Added

- Idle: an `IGNORE_CLIENTS` peer that streams more than
  `SLEEP_IGNORE_CLIENTS_PLAY_MB` a minute counts as playback, from the
  conntrack byte counters (setup switches on `nf_conntrack_acct`). After a
  wake that only an ignored client caused, the server sleeps again
  `SLEEP_IGNORE_WAKE_GRACE_MIN` minutes later. IPv6 connections are read
  too, and traffic that reaches a container through the host (Podman's
  bridge, Tailscale serve) counts.
- Backups: `BACKUP_REQUIRE_MOUNT` makes the unit wait for that mount and the
  script refuse to write when the folder isn't on it, so a missing disk
  never fills the system disk.
- Router: `ROUTER_PROXY` (socks5h, socks5 or http) for a router reached
  through a proxy, and `cirrusux-router-wake`, a wake through the
  FRITZ!Box's TR-064 Wake-on-LAN request (`CIRRUS_WAKE=command`).
- The gateway runs without systemd: `-env FILE` reads its settings the way
  `EnvironmentFile` does, and `deploy/gateway/runit/` has a runit service
  with svlogd. Setup detects runit (`CIRRUS_INIT`) and leaves systemd-only
  steps out.
- `APPS_MEDIA_UID`/`APPS_MEDIA_GID` create the apps user with the media
  files' owner. `NET_TAILSCALE_SET` applies `tailscale set` preferences
  (undo restores the old ones) and `NET_TAILSCALED_FLAGS` sets tailscaled's
  flags.
- Optional modules: `ssh` (restrict SSH to `SSH_ALLOW`, with the firewall's
  confirm-or-rollback), `ftps` (pure-ftpd with TLS only and a virtual user;
  `cirrusux-setup ftps-passwd` sets the password without storing it), and
  fail2ban settings (`SEC_FAIL2BAN_*`). The sleep module adds a resume
  service and `SLEEP_NO_WAKEUP_DEVICES`.
- Apps: tinyMediaManager and MusicBrainz Picard, with writable media.
  Jellyfin's Trakt 33 plugin is checked on the pinned image.
- An example profile: example settings for every component and an
  install guide for the reinstall.

### Security

- The root helper takes the app request the agent names (`app-job <id>`)
  and reads it only through a handle on its own folder, so a link there
  can't make root read or delete other files; a request the helper never
  got to is removed instead of running with a later job. Replace
  `/etc/sudoers.d/cirrusux` when upgrading (`cirrusux-setup apply` does).
- The gateway keeps its files in `/var/lib/cirrusux-gateway`. Its systemd
  state folder was `/var/lib/cirrusux`, which systemd handed to the
  gateway's user although setup and the root helper keep their own state
  there. Setup moves an older gateway's files and updates gateway.env.
- The agent's token never appears on a command line while setup writes it.
- The firewall's SSH lockout guard now works under sudo and run0 (which
  drop `SSH_CONNECTION`): it also looks at the session's parent processes
  and the logged-in SSH sessions. The tailnet counts as 100.64.0.0/10,
  not any 100.x address.
- The Docker filter refuses a POST with a body, or one naming an API
  version before 1.24. The registry client follows the next page of tags
  only on the registry's own host.
- Setup warns when root would run CirrusUX from a folder another user can
  change.

### Fixed

- Two jobs for the same app no longer run at once: the second waits, then
  is checked against what the first left.
- An update whose rollback couldn't put the app's folders back says so, and
  where the backup is, instead of starting the old version on half its data.
- A job killed on the way (out of memory, stopped, past its time limit)
  shows as failed instead of running for ever; jobs now have a real time
  limit (`RuntimeMaxSec`).
- The firewall: its rollback is set up before the new rules load; a second
  apply before confirming goes back past both; a manual rollback becomes
  what loads at boot; a changed boot unit is reloaded.
- fail2ban restarts when its jail changes. Setup installs sudo when it's
  missing, refuses paths and addresses the helper would reject (which broke
  every module), and points the Docker filter back at Docker when
  `APPS_RUNTIME` changes from podman.
- The router check works with a password containing `"` or `\`.
- The daily digest counted one wake too many, mentioned backups without the
  backup module, and called the disk "Media disk".
- A server whose zone has no name shows as UTC+hh:mm; an unknown zone falls
  back to UTC everywhere, not only in the browser.
- The agent no longer reports a slow cycle as a resume, and no longer races
  on its Docker client.
- In the panel: the install form no longer resets every poll; the sleep
  timeline is cut at midnight; Follow stops when the server sleeps; Wake
  isn't offered without a wake method; Undo of an app action loads the
  catalogue first; a gateway that answers 5xx shows as unreachable instead
  of demo data; picking a theme keeps the wallpaper's glass; a failed save
  is reported as one; app tiles say "no reports" or "waking" when that's
  the state.
- Leftovers from the owner's server: the default Media board's note, a
  fixed memory total on Services, the assistant's note about a USB disk,
  and the Media page's prototype text.

### Changed

- Duplicated code is shared: one atomic file writer (`internal/fsutil`,
  replacing four, three of which could collide on a fixed temporary name),
  the unit and job-ID patterns (`helperapi`), the helper's job launcher,
  the setup modules' "start this unit" step, and one size formatter and one
  set of power-state labels in the UI.
- No source file may be over 400 lines: `make test` (and so CI) checks it.
  The five that were longer are split by what their parts do: the gateway's
  wake, router check, command queue and app-store helpers, the app jobs'
  update, removal and records, and the agent's Docker, system and report
  readers each have a file of their own. No behaviour changed.

## [0.5.1] - 2026-11-02

### Added

- Licence: the GNU AGPL 3.0 or later (`LICENSE`), shown in Settings → About.
- CI on GitHub Actions: `make test`, the race detector, the host script
  tests and the build, on every push and pull request.
- `SECURITY.md`, `CONTRIBUTING.md` and issue templates.
- `docs/APPS.md`: how to write an app definition for the store.

### Changed

- Removing an app also removes its downloaded images (the current one and
  the one kept for going back), and an update removes the image that falls
  out of use; a failed update removes the version that didn't work. Its
  folder still goes to the archive. Images hold none of the owner's data,
  and a reinstall downloads them again.
- Setup keeps one previous copy of each program it updates, in
  `/var/lib/cirrusux/previous/`, instead of a dated `.bak-` copy beside it
  on the PATH every time. Config and unit files still keep dated copies.

- `docs/INSTALL.md` walks through both setups from a fresh machine, and
  explains each `cirrusux-setup` module. `docs/CONFIG.md` adds `sleep.env`
  and `router.env`.

### Fixed

Found by installing on clean Debian 13 VMs, in both setups:

- Setup refreshes the package lists before its first install: a fresh cloud
  image has none, so every module that installs a package failed.
- The agent couldn't reach the Docker filter: systemd made the socket's
  folder `/run/cirrusux` root-only.
- The Docker filter couldn't start on a Podman server (its sandbox named
  `/run/docker.sock`). Setup now restarts the filter's socket after changing
  it, which also clears a failed socket.
- Podman apps couldn't start: Debian's Podman needs nftables, which setup
  didn't install (it skips "recommends"). The apps module installs it and
  aardvark-dns; the firewall module installs nftables itself.
- OS updates held kernel security fixes back for ever: a new kernel is a new
  package, and `apt-get upgrade` never adds one. Upgrades now use
  `--with-new-pkgs` (still never removing anything).
- "A restart is needed" stayed after the restart.
- `cirrusux-setup` wasn't on the PATH, though its messages say
  `sudo cirrusux-setup …`; the cirrusux module now links it there.
- The firewall's checks reached the Security page only after a second setup
  run; the firewall module now writes them when its ruleset is confirmed.
- No backups yet, no virus scan yet and a machine without temperature
  sensors were reported as errors.
- Backups card: the next run was unknown on a server that doesn't sleep,
  backups under 1 GB showed as "0 GB", a new server showed a red warning
  before its first backup, and an unencrypted backup showed a leftover date.
- A new gateway showed the demo's sample data until the server's first
  report, with "as of 01:00" on its widgets.
- The wake confirmation described a router and a command whatever the wake
  driver was; Allow sleep always said "30-minute".
- The command palette offered sleep controls on a server that doesn't sleep,
  and the Apps widget was blank with no apps installed.

### Removed

- A stray `helper` binary and the local `.claude/` preview config from the
  repository.

## [0.5.0] - 2026-11-02

### Added

- A router power check for the split setup (Phase 6d, optional): the gateway
  asks a TR-064 router (a FRITZ!Box, for one) whether it sees the server,
  every `CIRRUS_POWER_CHECK_SECS` (60), through `cirrusux-router-check` and
  one sudoers line. The router password stays in a root-only file and never
  reaches the gateway. It makes the power state clearer when Tailscale
  can't tell, and points at Tailscale when the router sees the server but
  Tailscale doesn't.
- Custom widgets: a title and up to six values from a fixed list, as tiles
  or a list, set up in Edit layout.

- The Storage page (Phase 6c): "Measure now" sizes the media, apps, backup
  and archive folders (and any `STORAGE_ROOTS`) as a job, with each disk's
  free space; the result is kept. The Storage widget shows it.
- Archive review: removed apps' folders, backups taken before updates and
  system backups, each with its size and date. Deleting one is the only
  deletion in CirrusUX and takes two steps: a review of exactly what goes,
  then typing its name. The gateway and the helper both check the name is
  in the archive the server last reported.
- Sudoers: `storage-scan` (read) and `archive-delete *` (action; the helper
  checks the name).

- OS updates, on request (Phase 6b): "Check now" refreshes the package
  lists and lists what's upgradable (security updates marked); "Install
  updates" runs `apt-get upgrade`, keeping changed config files and never
  removing or adding packages. Both run as jobs on the server with live
  progress, and a needed restart is shown. The confirmation says plainly
  that package upgrades can't be undone from the panel.
- The Logs page: recent lines of any container (through the Docker filter,
  which allows the logs endpoint but never `follow`) or of CirrusUX's own
  units (`cirrusux-helper journal`), "Follow" for up to 5 minutes, and
  "Explain this" sending the lines you pick to the assistant, redacted.
- Sudoers: `journal *` (read; the helper checks the unit name), `os-check`
  and `os-upgrade` (actions). Replace `/etc/sudoers.d/cirrusux` when
  upgrading.

- App updates, on request (Phase 6a). "Check now" on the new Updates page
  asks the registries from the gateway (standard registry API, anonymous
  tokens; a sleeping server isn't woken) and offers the newest release of
  the same shape as each app's pinned version: same suffix, never betas or
  `:latest`. An update is a job: download → back up the app's settings and
  data → restart on the new version → health check → record. If the new
  version doesn't answer, the previous version and its data come back by
  themselves. The gateway only lets an update move to a version the check
  found, or back to the previous one; each update's undo goes back.
- Installed apps' records keep their digest and the version before the
  last update.
- A live update test, `go test -tags live -run TestLivePodmanUpdate
  ./internal/appjob`: installs Syncthing 2.1.6 on rootless Podman, updates
  it to 2.1.7 with its data intact and backed up, rolls it back, removes it.

### Fixed

- A finished update's status said the app was removed.
- Confirmations for actions with no undo no longer mention an undo command.

### Changed

- Podman apps are started with `systemctl restart`, so an update moves a
  running app to its new unit.

## [0.4.0] - 2026-11-02

### Added

- `cirrusux-setup` (roadmap Phase 4, first part): re-runnable host modules
  with a check mode that reports what apply would change. Every change is
  logged with its undo and replaced files keep a dated copy.
  - base: the cirrusux user, time zone, no automatic updates.
  - firewall: an nftables table of its own, LAN and tailnet only, closing
    containers' published ports to everything else. A new ruleset rolls
    back by itself unless confirmed, setup refuses one that would cut off
    the SSH session running it, and every ruleset is kept.
  - cirrusux: binaries, units, a visudo-checked sudoers rule and config
    files (created once, with a shared token in the single setup); services
    start once their config has no placeholders left.
- More `cirrusux-setup` modules (Phase 4b):
  - network: Wake-on-LAN kept on across reboots (a `.link` file that keeps
    the card's name), tailscaled started at boot, login reported.
  - backup: `cirrusux-backup`, tar + zstd encrypted with age to a public
    key, written as `.partial` and renamed only when complete; a timer that
    wakes a sleeping server; `BACKUP_KEEP` retention (0 keeps all).
  - security: fail2ban's `sshd` jail on the journal, a weekly ClamAV scan
    that updates its signatures just before it runs (no daemon).
- The App store page (Phase 5c): browse and search the catalogue; each
  app's page shows exactly what it can reach (ports, its own folders, the
  media folders you choose and whether it can write there, devices, its
  memory needs) with your choices; the confirmation shows the exact file
  the server will write, rendered by the gateway with the server's own
  settings; installs and removals show live progress. App tiles come from
  the app store's records. Demo mode has the full catalogue and simulated
  jobs.
- `cirrusux-helper apps-info` (read-only, in sudoers) and
  `POST /api/apps/preview`.
- The dev server's proxy now passes the gateway's same-origin check, so
  actions work through `npm run dev`.
- App-store installs and removals as background jobs (Phase 5b). The
  gateway checks the app and the options' shape; the agent writes the
  request as a file in its own folder (built from parsed parts, so options
  can't carry an action or app of their own) and runs one fixed sudoers
  line, `cirrusux-helper app-job`; the helper checks everything again
  against its built-in catalogue and the server (free ports, existing media
  folders) and starts a `cirrusux-job-*` unit, which keeps a sleeping server
  awake. The job creates the app's folders, pulls the pinned image, writes
  the compose file or Quadlet unit, starts it and waits for its health
  check, stopping it again if that fails. Removing stops it and archives
  its folder. Jobs and installed apps are in the agent's reports.
- The `apps` setup module: Podman (default) or Docker, folders, the
  `cirrusux-apps` user, and with Podman the Docker filter pointed at its
  API socket, so the panel's containers work on either runtime.
- Ports can be published on one address only (`APPS_BIND`).
- Containers pulled by digest show their version from the app store's
  label (or the digest), not `:latest`.
- A live test, `go test -tags live ./internal/appjob`, installs and removes
  Syncthing with rootless Podman for real.
- The app store's catalogue (Phase 5a): nine app definitions (Jellyfin,
  Navidrome, Audiobookshelf, Kavita, Nextcloud, Home Assistant, Syncthing,
  Vaultwarden, Uptime Kuma), each pinned to a release tag and digest. A
  strict loader refuses unknown fields (so no privileged mode or host
  networking), `:latest`, missing digests and devices off a short
  allow-list. The owner's choices are checked (ports, media folders inside
  the allowed roots and read-only by default, env choices, optional
  devices), and one definition renders to a Docker compose file or a
  Podman Quadlet unit, both checked against the real tools.
- `cirrusux-idle`, CirrusUX's own sleep manager (Phase 4c), and the `sleep`
  setup module that installs it on a split setup's server. Once a minute it
  counts inbound connections (and, through conntrack, connections to
  containers' published ports), logins, busy units and stay-awake holds;
  outbound connections never count. It suspends after the quiet time with
  a grace period after each wake, records wakes through a systemd sleep
  hook, and writes the state files and log the agent already reads.
  Anything it can't read counts as activity, and `--dry-run` writes
  nothing. It also answers as `cirrusux-stay-awake` and
  `cirrusux-allow-sleep` for the panel's stay-awake buttons.
- The agent splits activity reasons on `; ` too, and reads
  `/etc/cirrusux/sleep.env` by default.
- The helper reads `/etc/cirrusux/helper.d/*.env` after `helper.env`, so
  setup modules switch panel modules on without touching the owner's file.
- `docs/PHASES-4-6.md` (now `docs/history/`): the build plan for phases 4–6.
- `make test-host`: shellcheck plus each module tested as root in a private
  namespace, never on the real machine.
- The helper can check nftables chains (`family/table/chain:pattern`).
- A read-only capture script in the private profile: a copy of the old server's own
  scripts and settings before the reinstall.

### Changed

- The power card in the single setup shows the server's vitals (containers
  running, disk, CPU temperature, last report) instead of standing empty.
- The assistant's starter questions follow the server's modules and setup.
- Test fixtures use generic names instead of a real server's.

### Fixed

- App tiles cut a four-letter suffix off any container name (`cirrus-test`
  became "Cirrus"); only the old panel's own names get that treatment now.

### Tested

- The single setup on a second machine with real data and Podman's
  Docker-compatible API behind the filter: containers, disk, temperature
  and a confirmed restart all work, and the filter refuses a delete.

## [0.3.0] - 2026-11-02

Fixes from the full code review of 0.2.0, a new roadmap, and its Phase 3:
CirrusUX now works for any server, not just one particular server.

### Changed (Phase 3: generalise the core)

- Everything that named one particular server and gateway now comes from config: server
  and gateway names, the host apps open on, the time zone (shown with its
  own abbreviation) and a description for the assistant. See docs/CONFIG.md.
- Two setups: `single` (everything on a server that doesn't sleep) and
  `split` (a sleeping server beside an always-on gateway, as before).
  `CIRRUS_SETUP` defaults to `single`.
- Wake methods: Wake-on-LAN sent by the gateway itself (`CIRRUS_WAKE=wol`)
  or a command (`command`, as before).
- Sign-in: Tailscale as before, or a trusted header from a reverse proxy
  (`CIRRUS_AUTH=header`). The identity header is now only believed from
  `CIRRUS_TRUSTED_PROXIES`.
- The assistant has presets for xAI, OpenAI, Anthropic and
  Ollama (`ASSISTANT_*` settings replace `XAI_*`; the digest switch is now
  `CIRRUS_DIGEST_ASSISTANT`). The API moved to `/api/assistant`; saved boards
  with the old assistant widget carry over.
- The root helper reads its paths from `/etc/cirrusux/helper.env` (root-owned)
  instead of built-in homeserver paths, and reports which modules the server
  has: sleep, stay-awake, backup, virus scan, security, egress. The panel
  hides pages and widgets for modules a server doesn't have.
- Firewall checks are a configurable list instead of the two homeserver
  chains; the backup unit, idle files and port names are configurable too.
- App tiles come from the containers that publish a port, instead of a fixed
  list.
- `deploy/` is split into `server/`, `gateway/` and a private profile
  folder; docs/INSTALL.md is now a general guide.

### Fixed

- The agent leaked a Docker connection on every collection: it built a new
  HTTP client per call, and the Docker filter never closed idle connections.
  It now reuses one client (idle connections close after 30 s), and the
  filter closes connections idle for 60 s.
- An action whose result report failed once was never logged. The agent now
  retries the report for about a minute.
- The egress report could be cut off by the helper's 30 s limit; it now gets
  150 s. The gateway waits 4 minutes for a result, and the UI waits 5.
- The gateway exited without waiting for requests in flight to finish, and
  the agent's long poll could hold up a shutdown.
- A wake is logged as "Sent a wake to homeserver" when asked for, plus a
  "(failed)" entry with the error if the wake command fails, instead of
  "Woke homeserver" whether or not it worked.
- The assistant's disk sizes are no longer rounded down to whole GB.
- Settings changed while the gateway is unreachable are kept and saved when
  it's back (retried every 30 s and when the browser comes online), instead
  of being lost without a word. The service worker also updates its saved
  copy of the settings after each save, so a reload while offline no longer
  starts from an older version whose first save is then refused as a
  conflict (found while testing this fix).
- The accent contrast fix could push a colour the wrong way on mid-tone
  backgrounds (possible in a custom theme) and never reach 4.5:1. It now
  heads towards whichever of white or black can contrast more. Found by
  the new contrast tests.
- Settings → Layouts said "in the real panel" in live mode too.
- Failed assistant replies are no longer sent back to the assistant as its own answers.
- The digest and the wallpaper now work offline.

### Changed

- The 08:00 digest only asks the assistant for a summary when `CIRRUS_DIGEST_ASSISTANT=1`.
  By default the assistant is called only when you use it.
- Wallpaper images are stored on the gateway on their own
  (`GET`/`PUT /api/wallpaper`: PNG, JPEG, WebP, GIF or AVIF up to 5 MB,
  checked from the bytes; no SVG), not inline in the settings, which every
  change re-sent and the 20 kept versions each copied. Demo mode says the
  image isn't kept after a reload.
- The audit log keeps its last 200 entries in memory instead of re-reading
  the whole file for every request. Past 5 MB, `audit.jsonl` is archived as
  `audit-YYYYMMDD-HHMMSS.jsonl` (never deleted).
- App tiles come from `web/src/lib/apps.ts`, matched to containers by app
  name; `lib/fake` is now `lib/demo` and holds only demo data.
- The CSP comes from the gateway's header only. The dev server sends its own,
  with the websocket hot reload needs; the copy in `index.html` is gone.
- PLAN, README, INSTALL and the Docker filter units no longer describe the
  helper and filter as read-only or tell you to run
  the old idle checker's `--dry-run`. INSTALL has upgrade steps from 0.2.0.

### Added

- `docs/ROADMAP.md`: CirrusUX becomes a general panel for any server, with
  host setup modules, an app store for Docker and Podman, and a public
  release; the first server's setup becomes a private profile and is reinstalled from scratch.
- Tests: Docker client reuse, result retries, audit memory and rotation,
  UI-history pruning, the wallpaper endpoint, the helper's pure functions,
  the digest opt-in, and (with Node's built-in runner, no new dependencies)
  contrast maths and container-to-app names. `make test` runs them all.

### Known

- Dependabot reports a low-severity advisory in `deepmerge`, pulled in at
  build time only by `@sveltejs/vite-plugin-svelte`. No fixed version exists
  yet; nothing from it ships in the UI.

## [0.2.0] - 2026-11-01

### Added
- Phase 2 actions, each confirmed in the panel and logged with who asked:
  stay awake (30 min, 2 h, until allowed to sleep), allow sleep, start,
  stop and restart a container, run a backup now.
- Command channel: the agent fetches actions over an outbound long poll,
  checks them against its own list and reports results; homeserver still opens
  no port.
- Undo on changelog entries that have a safe inverse.
- Security page: ClamAV, firewall lockdown, fail2ban, and an on-demand
  outbound-traffic (egress) report.
- Daily digest at 08:00 UK from cached data, with an assistant summary when
  configured, and a Daily digest widget.
- The assistant can propose any of the actions; the gateway drops proposals that
  couldn't run, and you confirm the rest.

### Changed
- Container actions and backups keep homeserver awake for at least 10 minutes
  (decision D3).
- The sudoers rule is split into read and action parts; remove the action
  part to keep the panel read-only.

### Fixed
- The UI dropped the body of 202 replies, which actions use for their ID.
- The settings-conflict reply was sent without its JSON content type.

## [0.1.1] - 2026-11-01

### Added
- Installable app (PWA): web manifest, app icons (regular, maskable and
  Apple touch, rendered by `scripts/make-icons.sh`) and a service worker.
- Offline mode: the panel opens without a connection and shows the last data
  the gateway sent, with an "Offline · saved data" badge, a dated notice on
  the power card and "as of" labels. No countdown and no wake while offline.
  Only reads are saved; anything that changes state always goes to the
  network.

## [0.1.0] - 2026-11-01

### Added
- Phase 0.5 design prototype: Svelte 5 UI with four themes, a theme editor
  with contrast checks, editable boards with per-device layouts, a widget
  catalogue, command palette, the assistant panel and a component gallery.
- Phase 1 read-only panel:
  - gateway: serves the UI, caches agent snapshots, tracks
    power state from Tailscale, wakes homeserver, stores UI settings with
    versions, keeps an audit log, and runs the assistant over cached data with
    redaction and a daily token cap;
  - agent (homeserver): pushes snapshots, opens no listening port;
  - root helper and Docker filter with fixed, read-only access;
  - systemd units, sudoers rules and example env files.
- Live mode in the UI, with demo data when no gateway answers.
- Versioning: `VERSION` file, `make bump`, versions stamped into every
  binary (`-version`), reported by the agent and gateway, and shown in
  Settings → About with a mismatch warning.

### Changed
- Project renamed to CirrusUX.
- Parsers fitted to the real log formats of the first server.
- The agent reads the idle checker's state files; it never runs
  the old idle checker's `--dry-run`, which writes state.
- Waking goes through `cirrusux-wake`, which reads the router password from
  a root-only file.

### Fixed
- The gateway no longer reports homeserver as asleep while the gateway itself is
  offline from Tailscale, and the agent retries failed pushes after a minute.
