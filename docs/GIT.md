# Git hosting

CirrusUX can keep your Git repositories, so your own server is the remote
you push to instead of GitHub. You create, import, rename and delete
repositories on the panel's **Git** page and browse their files, commits,
branches, tags and diffs there. From any computer that can reach the panel,
you clone, push and pull with ordinary `git` over HTTPS. A
[pull request](#pull-requests) shows everything a branch would change
before it goes into another.

It is off until you turn it on.

When something fails, the message ends with a code such as `CG-301`, in
git's output and in the panel. [GIT-ERRORS.md](GIT-ERRORS.md) says what each
one means and what to do.

To build and test a repository on the server, see [BUILDS.md](BUILDS.md).

Not there yet: SSH access and issues. The panel
has one user, its owner ([PEOPLE.md](PEOPLE.md)), who can change every repository. An access token
can be limited to one repository, or to reading.

## Turning it on

`cirrusux-setup init` asks for it. Later, add `git` to `CIRRUS_FEATURES` and
`features` to `HOST_MODULES` in host.env, and run `sudo cirrusux-setup apply`.
By hand:

The gateway needs `git` 2.30 or newer (`apt install git` on Debian). In
`gateway.env`:

```sh
CIRRUS_GIT=1
# Optional:
#CIRRUS_GIT_DIR=/var/lib/cirrusux-gateway/git
#CIRRUS_GIT_URL=https://homeserver.example.ts.net
#CIRRUS_GIT_MAX_PUSH_MB=1024
```

Restart the gateway. If git is missing or too old, the gateway logs why
and leaves Git hosting off; the rest of the panel works as before.

`CIRRUS_GIT_URL` is the address shown in clone URLs. Without it, the panel
uses the address you opened it on.

## Where the repositories are

They are bare repositories in `CIRRUS_GIT_DIR`, by default the `git` folder
in the gateway's data folder, owned by the gateway's own user. Nothing runs
as root.

In the **split** setup the gateway runs on the always-on machine, so the
repositories live there, not on the server that sleeps. You can push and
pull while the server is asleep, and pushing never wakes it.

**Backups:** in the single setup, the backup module's default
`BACKUP_PATHS` already includes the gateway's data folder, so the
repositories and `git-tokens.json` are backed up with no change. If you set
`CIRRUS_GIT_DIR` somewhere else, add that folder to `BACKUP_PATHS`, and keep
it outside `/home`: the gateway's service sees home folders read-only. In the
split setup, back up the gateway machine's data folder from that machine.

## Cloning, pushing and pulling

The clone address is on each repository's page, for example:

```sh
git clone https://homeserver.example.ts.net/git/notes.git
```

To push an existing project:

```sh
cd my-project
git remote add homeserver https://homeserver.example.ts.net/git/notes.git
git push homeserver main
```

`homeserver` here is the name your clone gives the server. An empty
repository's page shows these commands with your server's name made into
one git takes: lower case, with dashes for spaces.

Shallow clones (`--depth 1`) and partial clones (`--filter=blob:none`,
which leaves file contents on the server until you need them) both work.

**On the local address** (`https://homeserver:8443`, or the server's IP
address) the panel's certificate is one it made itself, and git stops with
`SSL certificate problem: self-signed certificate`. The repository's page
says so under the clone command. Either:

- Clone with the [command line tool](CLI.md): `cirrusux repos clone notes`.
  It checks the certificate by its fingerprint, which you accepted when you
  ran `cirrusux login`, and git needs no token.
- Open the panel at an address with a certificate git trusts, its Tailscale
  name or your reverse proxy's, and copy the clone command there.
- Or tell git to trust that one certificate for that one address. Save the
  certificate, compare its fingerprint with the one on the panel's
  **Command line** page, then name the file:

  ```sh
  openssl s_client -connect homeserver:8443 </dev/null 2>/dev/null | openssl x509 > cirrusux.pem
  openssl x509 -in cirrusux.pem -noout -fingerprint -sha256
  git config --global http.https://homeserver:8443/.sslCAInfo "$PWD/cirrusux.pem"
  ```

Don't turn the check off (`http.sslVerify=false`): the token git sends
would then go to whoever answers at that address.

### Signing in

- **Through `tailscale serve`** (the default sign-in), git needs no
  password. Tailscale tells the gateway who you are, the same as for the
  panel, and the owner may clone and push everything.
- **Through a reverse proxy with its own login page** (Authelia, Authentik,
  oauth2-proxy), git can't get past the login page. Make an **access token**
  on the Git page and use it as the password when git asks. The user name
  can be anything. Let the reverse proxy pass `/git/` through without its
  login; the gateway checks the token itself. On `/git/` the gateway never
  believes the proxy's identity header (`CIRRUS_AUTH_HEADER`), since a
  client could send it on a route the proxy doesn't log in: only tokens
  count there.

Tokens can **read and write** or **read only**. A token reaches every
repository unless you make it for **only one**: to such a token the others
don't exist. It follows its repository through a rename, and is deleted
if a new repository later takes the name. A token can also have an **end
date** (30 days, 90 days or a year), after which it is refused; make
tokens for scripts and other machines this way. Each of your tokens has a
name of its own (`CG-105`); the list shows when each was made.

A token is shown once, when you make it; only a hash of it is kept. Revoke
a token on the Git page when you no longer need it. A token stops working
by itself if its owner has no account any more, and one made while signed
in with the home network password is deleted when that password is switched
off.

With the command line tool, git needs no token: `cirrusux repos clone NAME`,
or `cirrusux git setup` for clones you have ([CLI.md](CLI.md)).

With a token, let git remember it, so you aren't asked every time:

```sh
git config --global credential.helper store      # in a file in your home folder
# or your system's keychain: osxkeychain on macOS, manager on Windows,
# libsecret on Linux desktops
```

## Protected branches and tags

A forced push (`git push --force`) replaces a branch's history with
another. On each repository's **Settings** tab, **Protected branches**
says where that is allowed:

- **The default branch can't be rewritten** (what every repository starts
  with). Other branches can, so you can still rebase your own work.
- **No branch can be rewritten.**
- **Any branch can be rewritten.**

The default branch can also be held to commits that passed their builds:
[Only tested commits on the default branch](BUILDS.md#only-tested-commits-on-the-default-branch).

A refused push says `non-fast-forward` and `CG-201`, and Activity lists it as
refused. git's switch for this covers a whole push, so one push that
rewrites the default branch together with another branch is refused for
both: push the other one by itself. Deleting the default branch by a push
is always refused; pick another default first.

Beside it, the same card says which **tags** a push may move or delete:

- **Version tags can't be moved or deleted** (what every repository
  starts with): tags that begin with a digit, or `v` and a digit, such as
  `v1.2` and `1.0.0`. A tag like `nightly` can still be moved.
- **No tag can be moved or deleted.**
- **Any tag can be moved or deleted.**

New tags can always be pushed. A push that would move or delete a
protected tag is refused whole, with `this tag is protected` beside the
tag, so push the rest by itself. A tag pushed by mistake can still be
deleted on the panel's Tags tab, which can be undone.

Both are worth keeping on a repository that is copied to GitHub: nothing
there is ever overwritten, so a branch or tag rewritten here stops being
copied, and a release would no longer match its tag.

## Changes in the panel

Small changes need no clone. Each is confirmed first, written to Activity, and counts as a push afterwards: builds start, pull requests follow, copies go.

- **New branch**, on the **Branches** tab: a name, and the branch it starts from. The form says why a name can't be used: one git refuses, `HEAD` (`CG-307`), or one in the way of a branch that is there, as `feature` is beside `feature/one` (`CG-308`). A push can't make a branch or tag called `HEAD` either (`CG-207`).
- **Edit**, on a text file's page while a branch is shown: change the text, say what changed, and it is committed to that branch in your name (your Git profile needs a name and an e-mail address). Text files up to 1 MiB. If the branch got new commits while you were editing, nothing is changed and you are asked to reload (`CG-714`).
- **Revert**, on a commit's page: adds a commit to the branch you choose that takes back what that commit did. Nothing is lost, and reverting the new commit undoes it. A merge can't be reverted here, nor a commit whose lines were changed again since (`CG-711`).
- **Rebase**, beside a branch on the **Branches** tab: replays the branch's own commits on top of the default branch, each kept in its author's name, so the branch follows straight on from it. This replaces the branch's commits, so a clone of it must be reset afterwards. Activity keeps the old commit's id and the command that goes back to it. A branch with a merge in it, with more than 200 commits of its own, or that clashes, is left as it was.

They are held to what a push is held to. A default branch set to **Require passing builds** isn't edited or reverted here (`CG-220`): make the change on another branch and merge it. A branch that a push may not rewrite isn't rebased (`CG-201`). Revert and Rebase need git 2.40 on the server. The push rules don't look at commits made here.

## To-do list

Each repository has a **To do** tab: one line for each thing left to do, ticked when it is done. Lines can be reworded and deleted, and **Clear done…** removes every ticked one. Up to 500 lines of 500 characters.

The list is the file `cirrus-todo.json` in the repository's folder on the server. It follows a rename, a delete and a restore, and it is in every backup. It isn't part of the code, so a clone doesn't have it.

## Webhooks

A repository can tell up to five addresses when something happens to it. Add them under **Webhooks** on its **Settings** tab. Each message is a `POST` of JSON from the gateway's machine, named by the `X-Cirrus-Event` header:

| Event | When | What it says |
| --- | --- | --- |
| `push` | Branches or tags changed: a push, a merge, a bring-in or a change in the panel | `by`, and `changes`: each `ref` with the commit `before` and `after` (a new one has no `before`, a deleted one no `after`) |
| `build` | A build ended | `id`, `ref`, `commit`, `state` (`passed`, `failed` or `cancelled`), `pipeline`, `by`, `error` |
| `ping` | **Send a test** was pressed | nothing more |

Every message also has `event`, `repo` and `at`. No code, token or secret is ever in one.

With a **Secret**, each message carries `X-Cirrus-Signature: sha256=` followed by the HMAC-SHA256 of the body in hex, keyed with the secret, so the receiver can tell the message is yours:

```sh
echo -n "$BODY" | openssl dgst -sha256 -hmac "$SECRET"
```

A webhook's address may be plain `http://`, and may be inside your own network (`http://192.168.1.20:9000/hook`, a container beside the gateway): the receiver is often a script on a machine at home. That is meant, and it is unlike imports and copies, which refuse addresses inside the network. Only people who may change the repository can add one. Over plain http the message and its signature can be read on the way, so use https where the address leaves your network.

An address can hold a key of its own, so the panel shows only its host again. Give a webhook a **Name** to tell apart two on the same host. A message is tried once, waits 10 seconds at most, and follows no redirect; the card shows how the last one went (`CG-542`). A receiver that took longer may have got the message all the same, and the card says so. They aren't kept for later if the address is down.

## Signed commits

A commit's page says whether the commit is signed. List your public keys under **Signing keys** on the Repositories page, and a commit signed with one of them shows **Signed with one of your keys**. To sign with the SSH key you already have:

```sh
git config --global gpg.format ssh
git config --global user.signingkey ~/.ssh/id_ed25519.pub
git config --global commit.gpgsign true
```

The gateway checks SSH signatures made with Ed25519 keys itself, with nothing else installed. A commit signed with a key that isn't listed says so, with the key's fingerprint. One signed with GPG, or with an SSH key of another kind (RSA, ECDSA, a hardware key), shows as signed but not checked. A signature that names one of your keys but doesn't match the commit is shown as a warning. Only public keys are kept, in `git-signing-keys.json` in the gateway's data folder. Nothing is refused for being unsigned.

## Links in messages

In a commit's message and in to-dos, `#12` links to the repository's pull request 12. **Links in messages** on a repository's **Settings** tab adds rules of your own, one a line: a prefix, and an address with `<num>` where the number goes.

```
TICKET- https://tracker.example.com/browse/TICKET-<num>
```

With that, `TICKET-48` opens `https://tracker.example.com/browse/TICKET-48` in a new tab. Up to 10 rules, kept in the repository's config so they follow a rename. Only how the panel shows text changes, never a commit.

## Dependency check

**Dependency check** on a repository's **Settings** tab looks up the packages the repository depends on in [OSV](https://osv.dev), a public database of known vulnerabilities run by Google. It reads these files at the top of the default branch:

| File | Packages |
| --- | --- |
| `go.mod` | Go modules it requires |
| `package-lock.json` | npm packages, all of them |
| `requirements.txt` | Python packages pinned with `==` |
| `Cargo.lock` | Rust crates from crates.io |

It runs only when you press **Check…**, and says first what is sent: the names and versions of those packages, from the gateway's machine to `api.osv.dev`. No code and not the repository's name. The card then lists each package something is known against, with links to what; the result is kept until the next check. Files in folders further down aren't read, nor are files over 16 MiB, and at most 5,000 packages are asked about. A clean result means nothing is known today (`CG-551`, `CG-552`).

To get newer versions as pull requests, add a pipeline that looks for them: [BUILDS.md](BUILDS.md#pull-requests-a-build-opens).

## Push rules

Each repository's **Settings** has **Push rules**. A push that breaks one is refused whole, before anything is kept, and git prints which file and why:

- **Refuse keys and tokens** (on unless you turn it off). Files the push adds are read for private keys and for access tokens of common services: GitHub, GitLab, AWS, Google, Slack, Stripe, Anthropic, OpenAI, npm and CirrusUX's own. Only shapes that are hardly ever anything else are looked for, so a password in a config file isn't caught. The message names the file and line, never the secret (`CG-212`). If it isn't a secret, push with `git push -o allow-secrets`.
- **Largest file**, in MiB (`CG-213`). 0 is no limit.
- **Blocked file names**, such as `.env *.pem`, in any folder (`CG-214`).

What is checked is what the push adds: files no branch or tag here has yet. Files over 1 MiB and binary files aren't read for secrets. Imports, bring-ins from elsewhere and merges made in the panel aren't checked. If the check itself can't run, the push is let through with a line saying so, so a fault in it never locks you out.

A secret that reached the server in an earlier push stays in the history until you rewrite it; treat it as known and replace it.

## Tags and releases

**New tag** on the Tags tab names a commit: the newest of a branch, or any
by its ID. With a message it is an annotated tag that says who made it, with
the name and first address of your Git profile. It starts the builds a
pushed tag would, and a tag that is there is never moved.

### Releases

A **release** is a tag with a title, notes and files to download, on the
repository's **Releases** tab. A build can make one
([BUILDS.md](BUILDS.md#releases)), or you can:

- **New release** takes a tag that is there, or a new name and where to
  make it. Notes you leave empty become the list of commits since the
  release before.
- **A draft** is seen only by those who may change the repository. It makes
  no tag until you publish it, and then at the commit it was made at.
- **Pre-release** is for trying out: it is never the *latest* one. A
  tag such as `v1.2.0-rc.1` starts as one. The latest is the highest
  version among the others, or the newest where the tags aren't versions.
- **Add files** takes any file, up to 2 GB each and 200 a release. A file
  that is there isn't replaced: delete it first.
- A repository that is copied to GitHub can have the release there too,
  if you tick it. Later changes to the title or notes aren't sent.

Releases are kept in the repository's own folder, so they follow it through
a rename, a delete and a restore, and are in its backups. They count
towards its size, and stay until you delete them. Git itself never sees
them: a clone doesn't bring them, and an import doesn't either.

### Releases from a script

Releases are served beside the clone address, with the same sign-in: an
access token that can read can download, and one that can write can make
releases. `latest` stands for the latest one.

```sh
at=https://homeserver.example.ts.net/git/notes/releases
curl -fLO -u "x:$TOKEN" $at/latest/download/notes.tar.gz      # or $at/download/v1.4.0/notes.tar.gz
curl -f   -u "x:$TOKEN" $at                                   # all of them, as JSON; also $at/latest, $at/tag/v1.4.0

# Make one, then add a file to it
curl -f -u "x:$TOKEN" -H 'Content-Type: application/json' \
  -d '{"tag": "v1.4.0", "target": "main", "message": "Notes 1.4", "notes": "What changed."}' $at
curl -f -u "x:$TOKEN" -T notes.tar.gz $at/download/v1.4.0/notes.tar.gz
```

Making one takes `tag`, and if you like `target` and `message` (for a tag
that isn't there), `title`, `notes`, `draft`, `prerelease` and `github`.
The JSON gives each file's size and SHA-256. A build step can't reach this
address, since steps can't reach your network: it uses `release:` instead.

## Pull requests

A pull request says "this branch should go into that one", with a number,
a title and a description. Its page shows the branch whole: every commit
it has that the other lacks, and one set of changes for all of them,
counted from where the two parted, so what the other branch did since
isn't shown as undone. With one person on the panel it is a checkpoint
rather than a review by others: the place to look a branch over before it
lands.

Open one on the repository's **Pull requests** tab, or with **Pull request** beside a branch on the Branches tab. Pick the branch to
bring and the branch it goes into, which is the default branch unless you
pick another. The page compares the two straight away, and a branch with
nothing the other lacks can't be opened. The description takes Markdown.

After that the pull request follows its branch:

- **Push more commits** and it shows them. A rewritten branch
  (`git push --force`) shows its new history, and History says so.
- **Merge it** from its page, or on your computer: see below.
- **Delete branch**, or the one it was to go into, and it is closed.
  Restore the branch (Activity, for 30 days) and it can be reopened.
- **Close** it without merging, and **Reopen** it, with the buttons on its
  page. Closing deletes nothing.

Opening, editing, closing, reopening and merging are each written to
Activity. Two branches have one open pull request between them at a time.

### Merging

An open pull request's page says whether its two branches join by
themselves, and **Merge…** does it on the server, once you confirm. There
are three ways, picked each time:

| Way | What lands on the branch it goes into |
|---|---|
| **Merge commit** | The branch's commits, plus one commit that joins them |
| **Squash** | One new commit that holds all the changes, with the pull request's title and description as its message |
| **Move forward** | The branch's own commits and nothing new. Only offered while the other branch has no commits this one lacks |

A merge commit and a squashed commit are made in the name and first
e-mail address on your Git profile. The branch it goes into moves only if
it is still where the merge started from, so a push that arrives at the
same moment is never lost: the merge is refused (`CG-714`) and you try
again.

A merge counts as a push to that branch. It starts what a push starts:
builds, if the repository builds on push, a release tag when the version
changed, and the copy to GitHub by the repository's rule. It never
rewrites history, so branch protection has nothing to refuse.

When both branches changed the same lines, the page names the files and
gives the commands to settle it on your computer: merge the other branch
into yours, fix the files, push. The page then offers the merge. Nothing
can be settled in the panel itself.

**Undo** in Activity puts the branch back where it was and reopens the
pull request. It works only while the merge is still that branch's newest
commit and hasn't been copied to GitHub; after that, revert it with a new
commit (`CG-717`). The pull request's own branch is kept after a merge,
with a **Delete branch** button on the page.

You can still merge on your computer and push: a pull request is marked
merged by itself once the branch it goes into holds its commits, however
they got there. A squash or a rebase made on your computer leaves
different commits, so it isn't seen as a merge; close the pull request
yourself then.

Merging on the server needs git 2.38 or newer on the gateway's machine.
With an older git only **Move forward** is offered.

### Merge when builds pass

The page lists the builds of the branch's newest commit, one for each
pipeline, with what their tests and coverage said. Those are builds of
the branch as it is, not of the merge. **Merge when builds pass…** tests
the merge itself:

1. The commit the merge would put on the other branch is made straight
   away, in the way you picked, and kept on no branch.
2. It is built as a push to that branch would be, by the pipelines that
   build that branch. Like any build a push starts, it gets no secrets.
3. When every build passes, the branch moves to exactly that commit, and
   Activity says so, with an **Undo** as for any merge. Nothing is built
   a second time: what was tested is what landed.
4. When a build fails or is cancelled, the wait ends and nothing moves.
   Fix the branch and ask again.

A push to either branch while it waits makes that commit out of date, so
it is made and built again by itself; if the branches now clash, the wait
ends. **Stop waiting…** ends it by hand, and so does closing the pull
request or merging it another way. The page keeps itself up to date while
it waits. Moving a branch forward to a commit whose builds already passed
lands at once.

It needs builds on this server and a pipeline that builds the branch the
pull request goes into (`CG-719` otherwise).

With [Require passing builds](BUILDS.md#only-tested-commits-on-the-default-branch)
on, a pull request into the default branch can't be merged with plain
**Merge…** (`CG-718`), since that would put an unbuilt commit there: the
page offers only **Merge when builds pass…**. Without that setting, plain
**Merge…** stays, with a warning when the newest commit's builds failed
or haven't finished.

A pull request outlives its branch: the server keeps its commits (under
`refs/cirrus/pr/`, which clones never see), so a merged or closed one can
still be read in full. The records are files in the repository's own
folder (`cirrus-pulls/`), so they follow it through a rename, a delete, a
restore and the backup. They are not copied to GitHub; the merged branch
is, by the rule the repository has.

### Notes

**Notes** on a pull request's page are for what you tried, what is left
and why it waits. They take Markdown, stay with the pull request after it
is merged or closed, and can be deleted one at a time. A pull request has
up to 100 notes of up to 8 KB each.

### From a push

A push tells you where things are, in the lines git prints:

- A push that makes a branch gives the address that opens a pull request
  for it.
- A push to a branch that has an open pull request gives its address.
- `git push -o pr` opens one for each branch it pushes, into the default
  branch, titled with the newest commit's subject. `-o pr.title="..."`
  sets the title and `-o pr.base=next` the branch it goes into.

```sh
git push -o pr origin fix/login
# remote: Opened pull request #4 for fix/login (Fix the login page):
# remote:   https://homeserver.example.ts.net/#/git/notes/pull/4
```

A pull request that can't be opened (nothing to merge, one is open
already) says why, and the push itself still stands.

### Pull requests from a script

Pull requests are served beside the clone address, with the same sign-in:
an access token that can read can list and read them, and one that can
write can open, edit, close and reopen them and add notes. Merging isn't
offered there: a merge is confirmed in the panel.

```sh
at=https://homeserver.example.ts.net/git/notes/pulls
curl -f -u "x:$TOKEN" $at                    # all of them, as JSON; one with $at/4
curl -f -u "x:$TOKEN" -H 'Content-Type: application/json' \
  -d '{"title": "Fix the login page", "head": "fix/login", "body": "Why."}' $at
curl -f -u "x:$TOKEN" -H 'Content-Type: application/json' -X PUT -d '{"state": "closed"}' $at/4
curl -f -u "x:$TOKEN" -H 'Content-Type: application/json' -d '{"body": "Checked on the server."}' $at/4/notes
```

Opening takes `title` and `head`, and if you like `base` and `body`.
Changing takes `title`, `body` or `base`, or `state` as `closed` or
`open`. One pull request's JSON has its commits and changes, and whether
it can be merged.

Reviews and approvals by other people wait until the panel has more than
one person.

Limits: a pull request shows its newest 250 commits and, like a commit,
up to 300 files or 512 KB of changes. A title has up to 200 characters, a
description up to 64 KB.

## Importing from GitHub or elsewhere

**Import** on the Git page copies a repository from an `https://` address:
every branch and tag. The gateway fetches it once, when you press the
button, and never again. For a private repository, put a token for that
site in the address (`https://user:token@github.com/you/project.git`). It is
used for the copy and not kept; it goes to git in its environment, not on
its command line, and a redirect to another address is not followed while
it is in use. Don't put a token in a `?query` part of the address: the
panel drops everything after the path when it writes to Activity, and git
can't use it anyway.

Addresses that point inside your own network (this machine, `10.x`,
`192.168.x`, `169.254.x`, Tailscale's `100.64.x`) are refused, so a
signed-in person can't use the gateway to reach other things on your LAN. To
import from a server of your own, set `CIRRUS_GIT_IMPORT_PRIVATE=1`. A name
that changes its answer between the gateway's check and git's lookup could
still get through. What comes in is checked as a push is:
damaged objects, and the file names and `.gitmodules` tricks that attack
whoever clones, are refused (`CG-429`). Afterwards, point your clones at the new address:

```sh
git remote set-url origin https://homeserver.example.ts.net/git/project.git
```

### Moving a whole account from GitHub

**Import**, then **Many from GitHub…**, lists the repositories of a GitHub account. Tick the ones you want and they are imported one after another, each under its GitHub name in lower case, each its own line in Activity with its own undo.

- With no GitHub token set, type the account's name: its public repositories are listed. GitHub answers only so many such questions an hour.
- With the GitHub token set (under **Copy elsewhere** in any repository's Settings), leave the name empty to list your own, private ones included. The token needs read access to their contents. It signs the imports in too, and is never written into Activity.
- Forks and archived repositories are listed but not ticked. One whose name is already used here, or can't be used here, is skipped.
- **Keep copying each to GitHub** sets each one's GitHub address as its copy, with the default rule, so GitHub goes on as a copy of what is now kept here.

Branches and tags come over. Issues, pull requests, releases and Actions settings stay on GitHub. Up to 500 repositories are listed.

## Copying to GitHub

The gateway can push a repository on to GitHub, so GitHub stays a copy of
what is kept here. It is off until you set three things, each confirmed
and written to Activity:

1. **A GitHub token**, on any repository's **Settings** tab under
   **Copies to GitHub**. A fine-grained token with
   read and write access to *Contents* of only the repositories you copy
   is enough. It is typed once, kept on the gateway in a file only its
   user can read, never shown again, and sent only to `github.com`.
2. **The repository's GitHub address**, under **Copy elsewhere** on its
   Settings tab: `https://github.com/owner/repository`. The repository has
   to exist there already.
3. **When to copy**, for the repository or for every repository that has
   no rule of its own:

   - **Never.** Only when you press **Copy now**.
   - **Every few hours, if builds passed** (1 to 720): what has changed since the last
     copy and passed its builds.
   - **On every change, once builds pass**: a branch goes
     as soon as none of its builds is waiting or running and the newest
     build under each pipeline passed. A commit nothing built counts as
     passed. A tag goes by the builds of the commit it names on its
     branches, not by the builds the tag itself started: those are
     usually the release, which needs the tag on GitHub.
   - **On every change, even if builds fail.**

The gateway looks once a minute. Each branch and tag is judged by itself,
so a failing branch stays here while the others go.

Nothing on GitHub is overwritten or deleted. If a branch there has commits
this server lacks (a pull request merged on GitHub, say), the copy of that
repository fails, Activity and the Settings tab say so once, and it
is tried again every 15 minutes or when something new is pushed here.
Bring the commits here first: pull from GitHub, push to CirrusUX. Branches
and tags deleted here stay on GitHub, and history rewritten here is never
forced onto it.

**Bring in from GitHub** goes the other way, once, when you press it and
confirm: the gateway fetches the repository's GitHub address, moves
forward the branches GitHub is ahead on, and adds the branches and tags
only GitHub has. That is how a pull request merged on GitHub (one of
Dependabot's, say) gets here without a clone in between. A branch whose
history differs here, and a tag that names something else here, are left
as they are and named in the answer (a branch rewritten there is the one
exception: [below](#bringing-in-by-the-clock)).
Nothing is deleted. What comes in is checked like a push, builds start
for it as for a push if the repository builds on push, and it is written
to Activity. It has no undo, but the commits a branch had before
are all still part of it. A public repository needs no token for this.

**Copy now** sends everything GitHub lacks at once, whatever the rule and
the builds say; still without force.

The same token publishes [releases](BUILDS.md#releases-on-github) there,
on repositories whose copying is on.

This is the second thing the gateway does by itself that reaches outside
your network (the first is the daily check for a new CirrusUX release),
and it only happens for repositories you set it for.

### Build results on GitHub

With **Show build results on GitHub** on (Settings, **Copy elsewhere**), the builds of a commit show there as its status checks, named `CirrusUX / build`, or after the pipeline's file. A pull request on GitHub then says whether its branch passed here. Off unless you turn it on, for each repository.

- The token also needs read and write access to **Commit statuses**.
- For pull requests made on GitHub, set **Bring in new commits** to every few minutes and turn on builds on push, so their branches come here and are built. The branch itself is built, not its merge with the target.
- GitHub is told when a build waits, runs, passes, fails or is cancelled, within about a minute. Builds of tags aren't sent.
- Only the pipeline's name and how it ended are sent: no log, and no address of this server. On a public repository, anyone can see them.
- A build is sent for a day after it was made. A commit that isn't on GitHub yet is tried again until then.

### Another Git server

The address doesn't have to be on GitHub. Any Git server reached over HTTPS works: GitLab, Codeberg, a Forgejo or Gitea of your own, a second CirrusUX. Write it as `https://host/owner/repository`, with no name or password in it.

- **A token for this repository.** Under the address, type a token for that server, and a sign-in name if the server wants one (most take any name with a token as the password; Bitbucket wants `x-token-auth`). The server's GitHub token is never sent to another host, so nothing is copied there until this token is set. A repository on GitHub can have its own token as well, which is then used in place of the shared one: handy for a token that can write to that one repository only.
- **The token stays with its host.** It is sent only to the host of the address it was set for, and a redirect to another address isn't followed. Saving an address on another host deletes it.
- **Addresses inside your own network** are refused unless `CIRRUS_GIT_IMPORT_PRIVATE=1` is set, as for importing.
- **Releases** are published on GitHub only. On another server the tag is copied, and the release stays on CirrusUX.
- The error codes that speak of GitHub (`CG-411` to `CG-415`, `CG-521` to `CG-530`) are the same for another server; the message names the host.

### Bringing in by the clock

**Bring in new commits** makes the gateway look at the other place by itself, from every minute to once a day, and bring in what it has and this server lacks. (`cirrusux` and the API take any number of hours, or minutes such as `5m`: the `pull` of `git_mirror`.) It first asks only what branches and tags are there, and fetches when that changed. Nothing made here is overwritten or deleted. Builds start for what comes in, as for a push. Activity gets a line when something came in, and one when it starts failing (not one every round); it is then tried again after 15 minutes at the soonest, and the repository's Settings show the failure.

A branch that was **rewritten there** (a rebase, or a branch started over after its pull request was merged) is followed, if the branch here is exactly what was last brought in. If something was added to it here, it is left alone. The default branch is never rewritten, nor is any branch when the repository protects them all.

With this and a copy rule, a repository can follow one that lives elsewhere, or be the place two machines both push to while GitHub keeps a copy.

## Notices

A build that fails, a copy or timed bring-in that stops working, and damage a health check finds are listed on the **Notices** page, with the server's own problems, and can be sent to your phone: docs/NOTICES.md.

## Search and blame

The Repositories page has a search box. It looks for the words you type, in any case, in the files of every repository's default branch, and in file names. It reads the files as they are at that moment, so nothing is kept on the side and nothing needs rebuilding. Each repository shows up to 40 matches, and a search stops after 20 seconds and says so. Binary files are left out.

On the **Files** tab, the menu beside the branch downloads the files at that branch, tag or commit as a `.zip` or a `.tar.gz`, without the history.

A text file's page has **Show blame**. It puts beside each line the person who last changed it and when, and links to that commit. Files over 1 MiB have no blame.

## Git profile

**Git profile**, from the Repositories page, is yours alone. It holds the name and e-mail addresses that merges, edits and tags made in the panel carry; commits you push keep what `git config user.name` says on your computer. Add every address you commit with, so those commits count as yours. The page shows a calendar of commits for the last year or a year you pick, your figures (commits, busiest day, longest run of days), each repository's share, and the latest commits, each under the default branch when that branch holds it. Nothing on it gives anyone access.

## Health check

The gateway checks every repository once a week: git reads every object
and follows every link between them (`git fsck`), so damage on the disk is
found when it happens and not on the day a clone fails. A repository that
passes is then tidied (`git gc`): what pushes left loose is packed, and
what nothing has named for 30 days is dropped. The first check comes
within an hour of the gateway starting, one repository at a time. Pushes
and clones go on meanwhile; a rename or delete waits until it is done.

Each repository's **Settings** tab says when it was last checked and what
was found, and **Check now…** checks it at once. A damaged repository is
marked **Damaged** in the list, Activity says so, and the check's own words
are kept (`CG-315` says what to do). The list still shows the others when
one can't be read. Nothing here leaves the machine.

`CIRRUS_GIT_CHECK_DAYS` in `gateway.env` sets how often (7 by default); `0`
stops the gateway checking by itself, and **Check now…** still works. One
check may take up to two hours.

A check finds damage; it can't mend it. Your clones and the backup are
what a damaged repository is restored from, so keep both.

## What a hostile repository can reach

Nothing in a repository is ever run or opened by the panel: a file is shown
as text or handed over as a download, and only a [build](BUILDS.md) runs
code, in a container. What does read every byte that was pushed or
imported is `git` itself, so each git process gets a sandbox of its own,
kept by the kernel. If a crafted file ever took git over, it would find:

- **One repository.** Its own, and read-only unless the job is to change it.
  The other repositories, the gateway's tokens and keys and the rest of the
  disk are out of reach.
- **Nothing it can run but the system's programs.** A file it writes can't be
  started, and it can't leave links for the gateway to follow. `sudo` can't
  raise it.
- **No network**, and no way to the panel's or the container runtime's
  socket. Only an import and a copy to or from another server can connect
  out: with Linux 6.7 or newer, to port 443, the port in the address, and
  DNS over TCP. Name lookups (UDP) aren't limited.

It needs Linux 5.19 or newer on the gateway's machine, with Landlock on, as
Debian 13 has it. The gateway tries the sandbox at
each start. Where it doesn't hold, Git hosting works without it, and the
Repositories page and the gateway's log say so and why. `CIRRUS_GIT_SANDBOX=off` in
`gateway.env` turns it off, to find out whether it is behind a problem.

What it doesn't do:

- It holds an infection in; it doesn't look for one. A repository can still
  carry a harmful file to whoever clones it and runs it.
- A taken-over git could still damage the repository it was serving, and
  change the permissions of the gateway's own files, though not read or
  write them.
- A `privileged: true` build step isn't held by anything
  ([BUILDS.md](BUILDS.md#steps-that-need-the-machine)).

## Changes and undo

Every change to a repository on the Git page is confirmed first and written to Activity, with an **Undo** where one is possible:

| Change | Undo |
|---|---|
| Create or import | Delete it (to Deleted repositories) |
| Rename | Rename it back |
| Delete | Restore it from Deleted repositories |
| Description, default branch, protected branches | Set the old one again |
| Copy to GitHub: a repository's address and rule, the server's rule | Set the old one again. What was already copied stays on GitHub |
| Merge a pull request | Put the branch back and reopen the pull request, while the merge is its newest commit and hasn't been copied to GitHub |
| Set a pull request to merge when builds pass | Stop waiting. Once it has merged, as for a merge |
| Delete a branch or tag | Put it back at the same commit, for 30 days: a hidden ref keeps its commits that long, then goes on a later delete |
| Make a tag | Delete it |
| Make a release, or add a file to one | Delete it. The tag stays |
| Delete a release or one of its files | Put it back, for 30 days |
| Delete for good (from Deleted repositories) | None. You type the repository's name to confirm |
| Delete for good everything deleted more than 30 days ago | None |
| Check a repository's health | Nothing to undo |
| Change the push rules | Puts the old rules back |
| Change the link rules | Puts the old rules back |
| Make a branch in the panel | Deletes it |
| Revert a commit | Reverts the new commit |
| Edit a file, rebase a branch | Nothing to press: revert the commit, or use the id Activity kept |

Pushes are written to Activity too, with who pushed (or which token)
and what changed: `Pushed to notes: main, new tag v1.2, side (history
rewritten)`.

A few things aren't asked about first, because they change no repository
and are easy to take back: making an access token (revoking one is
confirmed), a to-do, a note on a pull request, and opening a pull request.
Making and revoking a token are still written to Activity, with the
token's name and never the token.

What is kept for a repository follows it: its builds, with their logs,
kept files and signed records, and its build secrets, build settings,
webhooks, copy address with its token, and access tokens. They go with it
through a rename, into Deleted repositories and back out with a restore,
and are deleted with it when it is deleted for good. A new repository never
gets any of them from an earlier one of the same name.

These changes run on the gateway, so they work while the server sleeps.

## Limits

- A push may send up to `CIRRUS_GIT_MAX_PUSH_MB` (1024 MB by default), and
  any one clone, push or import may take up to 30 minutes.
- The panel shows text files up to 1 MB, and up to 300 files or 512 KB of
  changes per commit. Larger ones can be downloaded, or seen in a clone.
- Pushes take a shared lock on the repository: a rename, delete or
  default-branch change waits (it is refused as busy) until pushes finish,
  and a push is refused for a moment while one of those runs. Up to 16 git
  requests are served at once; others wait up to 10 seconds, then get `CG-902`.
- A push larger than the limit is refused straight away when the client
  states its size, and git also stops reading at the limit after unzipping.
- A push is checked before it is kept: damaged objects, and the file
  names and `.gitmodules` tricks that attack whoever clones, are refused.
  A few old faults that harm nothing (a mode written with a leading zero,
  an odd time zone) are let through with a warning.
- Three options sent with `git push -o` mean something here: `ci.skip`
  starts no builds ([BUILDS.md](BUILDS.md#builds-on-push)), `pr` opens a
  pull request and `allow-secrets` lets a refused key or token through.
  Others are accepted and ignored. Signed pushes (`--signed`) and Git LFS
  are not supported.
- Protection reads the list of changes at the start of a push. If that
  can't be read (more than 1 MiB of it, or a compressed request, which
  git doesn't send), the push is treated as touching the default branch,
  and is refused if the repository protects any tags.
- Browsing a folder, file, log or commit stops after 30 seconds, and a raw
  file or download after 10 minutes. Repository sizes in the list are up to
  a minute old.
- A merge commit shows its changes against its first parent.
- Git clients sign in with a token as the password. In Tailscale mode the
  Tailscale identity is tried first, so a Basic header added by a proxy
  doesn't override it.
- Repository names use lower-case letters, digits, dots, dashes and
  underscores, start with a letter or digit, and are up to 64 characters.
