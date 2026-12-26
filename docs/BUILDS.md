# Builds

CirrusUX can build and test the repositories it keeps (see
[GIT.md](GIT.md)). A repository says what to run in `.cirrus/build.yml`;
you pick a branch or tag on its **Builds** tab and press **Run build**. The
server runs each step in a fresh container, and the panel shows each step's
result and the whole log as it runs.

If your repositories use GitHub Actions today, [Coming from GitHub
Actions](#coming-from-github-actions) says what moves over and how.

It is off until you turn it on. Builds start when you press Run build and
confirm it, or, for a repository where you've turned on **Builds on push**,
when someone pushes to it. Every build is in the Changelog.

## Turning it on

Builds need Git hosting on the gateway, and the app store's container
runtime on the server (`CONTAINER_RUNTIME`, Docker or Podman), plus
nftables (`nft`) for the firewall rules below. In the server's
`/etc/cirrusux/helper.env`:

```sh
BUILDS=yes
# Optional, with their defaults:
#BUILD_MEMORY_MB=2048     # each step's memory, swap included
#BUILD_CPUS=2             # each step's CPUs
#BUILD_MAX_MINUTES=60     # the longest timeout a pipeline may ask for
#BUILD_MAX_PARALLEL=2     # builds running at once; the rest wait their turn
#BUILD_SUBNET=10.231.0.0/24
#BUILD_CACHE_MB=5120     # the most one cache folder may hold before it starts empty
#BUILD_ARTIFACTS_MB=256  # the most the files one build keeps may add up to
#BUILD_ROOT=no           # yes lets a step ask to run as root in its container
#BUILD_PRIVILEGED=       # repositories whose steps may ask for the whole machine, such as uq,kyko
```

The agent runs the helper's `build-job` and `build-cancel` through sudo.
Installing or upgrading with `cirrusux-setup` puts those lines in
`/etc/sudoers.d/cirrusux`; on a server set up by hand, copy them from
`deploy/server/sudoers-cirrusux`. Restart `cirrusux-agent`, and the Builds
tab appears once the server's next report says it can build.

## The pipeline file

```yaml
# .cirrus/build.yml
timeout: 20m            # optional; 30m if left out
steps:
  - name: test
    image: golang:1.25
    env:
      CGO_ENABLED: "0"
    commands:
      - go vet ./...
      - go test ./...
  - name: web
    image: node:24
    commands:
      - |
        cd web
        npm ci
        npm test
```

- **steps** run in order, up to 50. A step that fails stops the build; the
  steps after it are skipped.
- **always**: `true` runs the step even when an earlier one failed, for
  clearing up or collecting reports. It doesn't run when the build is
  cancelled or runs out of time. The build still fails.
- **allow_failure**: `true` lets the build carry on, and pass, when this
  step fails. The step shows as failed.
- **name**: lower-case letters, digits, `.`, `_` and `-`.
- **image**: any image with `/bin/sh`, by tag or digest. Pin a digest
  (`node:24@sha256:…`) to be sure what runs.
- **commands**: run one after another with `sh -e`, each shown in the log
  before it runs. A `|` block is one command over several lines.
- **root**: `true` runs the step as root inside its container, so it can
  install packages. Only on a server that allows it; see [Steps that
  install packages](#steps-that-install-packages).
- **env**: plain variables. `HOME`, `CI`, `PATH` and names starting with
  `CIRRUS_` are CirrusUX's. Don't put secrets in the file: anyone who can
  read the repository can read them.

The file is a small part of YAML: mappings, lists, plain or quoted text
and `|` blocks. Anything else (`[a, b]` lists, anchors, `>` blocks) is
refused with the line number, as is any setting CirrusUX doesn't know,
`services:` among them.

Each step gets `CI=true`, `CIRRUS_REPO`, `CIRRUS_REF`, `CIRRUS_COMMIT`,
`CIRRUS_STEP` and `CIRRUS_BUILD`.

## Secrets and caches

```yaml
cache: true             # or a name, such as go-1
steps:
  - name: deploy
    image: alpine:3
    secrets: [DEPLOY_TOKEN]   # or a list, one per line
    commands:
      - ./deploy.sh
```

**Secrets.** Set them on the repository's Settings tab (name and value;
the value can't be read back). A step gets only the secrets it names, as
environment variables. Names are capitals, digits and `_`; values are 8
characters to 8 KB. Up to 20 a step and 50 a repository.

- **Builds from pushes never get secrets.** Anyone who can push could
  change the pipeline and print them. A pipeline with secrets that a push
  starts shows as a failed build that says so; press Run build to run it.
- The value is never on a command line, in the audit log, in the stored
  request or in an API answer. The runtime gets it through its environment
  by name, and the file that carries it to the server is deleted when the
  build starts.
- Output that holds a secret has it replaced with `***`. That's
  best-effort: a step that encodes or splits a value can still reveal it.
- The gateway keeps secrets in plain text in its data folder (mode 0600),
  so they're in backups of it. Treat the backup like the secrets.

**Caches.** `cache:` gives every step `/cache`, a folder that stays between
builds (set `GOCACHE` and `GOPATH`, `CARGO_HOME`, `npm_config_cache` and the like to point there;
`CIRRUS_CACHE` holds the path). Pushed and hand-started builds have separate
caches, so a push can't plant something a build with secrets then uses. A
cache over `BUILD_CACHE_MB` starts empty (the log says so), and one unused
for 30 days is removed. To clear a cache, change its name.

**Turns.** The server runs up to `BUILD_MAX_PARALLEL` builds at once (2
unless set), and only one build at a time uses a cache folder. A build that
has to wait says why in its log and starts when its turn comes; its time
limit counts from then. One that has waited an hour fails and says so.
Cancel works while it waits.

## Files a build keeps

```yaml
artifacts:
  - dist              # a folder, with everything in it
  - build/*.tar.gz    # * and ? stand for parts of a name
  - report.html
steps: …
```

When the steps are over, passed or failed, the server packs the files
these paths name into one `.tar.gz`, and the build's page offers it as a
download. Screenshots from a failed test are kept as well as a passed
build's binaries; a cancelled build keeps nothing.

- Paths are in the repository's folder (`/workspace`). Up to 20 of them.
  Links are left out, so a build can't make the server pack a file from
  outside its workspace.
- A build keeps up to `BUILD_ARTIFACTS_MB` (256 MB unless set, 1024 at
  most) and 5,000 files. Over that, nothing is kept and the log says so.
- The panel keeps the files of each repository's 10 newest builds that
  have any; older builds keep their log but lose their files. The pack
  stays on the server, readable by the agent only, for a day.
- Whoever can open the panel can download them. Don't keep a file that
  holds a secret.

## More than one pipeline

`.cirrus/build.yml` is the pipeline pushes run. A repository can keep
others beside it, such as `.cirrus/release.yml` or `.cirrus/nightly.yml`
(lower-case letters, digits, `_` and `-`). When the branch or tag you
picked has any, the Builds tab shows a **Pipeline** choice next to it.
These run when you press Run build, so they are where steps that use
secrets belong: a release, a deploy, a package upload. A push starts one
only if the file names what it builds, with `branches:` or `tags:` (see
[Builds on push](#builds-on-push)).

## History and other repositories

A build's source is the commit's files and nothing else, unless the
pipeline asks for more at the top of the file:

```yaml
git: true               # a .git folder with the last 50 commits
sources:
  - repo: shared-checks # another repository on this CirrusUX
    ref: v1.4.0         # a branch, tag or commit; the default branch if left out
    path: deps/shared-checks
steps: …
```

- **git**: `true` adds a `.git` folder holding the commit and the 49
  before it, so `git ls-files`, `git diff --exit-code` and `git log` work
  in an image that has git. `full` brings every branch and tag, for `git
  describe` and changelog tools; on a big repository that is slow. The
  folder has no remote and no hooks, and `HEAD` is the commit, not a
  branch. A build can't push.
- **sources**: up to 10 other repositories kept here, each unpacked into
  its own folder of the workspace before the first step, without history.
  This is how several repositories share scripts: keep them in one
  repository and name it here. Pin a tag or commit for a build that
  doesn't change when the other repository does. Whoever can push to one
  repository here can already read the others, so this opens nothing new.
  A build can't start if a repository it names isn't here.

## Steps that install packages

A step runs as an ordinary user and can't change its image, so it can't
`apt-get install` or `pacman -S`. Where an image with the tools already in
it exists, use that. Where it doesn't, a step can ask to be root:

```yaml
steps:
  - name: test
    image: archlinux:latest
    root: true
    commands:
      - pacman -Syu --noconfirm --needed base-devel cmake ninja qt6-base
      - cmake -B build -G Ninja && cmake --build build
      - ctest --test-dir build --output-on-failure
```

This is off until the server's owner sets `BUILD_ROOT=yes` in helper.env;
without it, a pipeline with such a step fails before anything runs and says
why. A root step:

- is root only inside its own container, with the image's files writable,
  and may own and change files, switch user and chroot (what package
  managers need). It gets nothing else: no privileged mode, no devices, no
  mounting, no network settings, no other containers' processes;
- is on the same closed network, with the same limits, as any step;
- can't install for later steps: each step starts from its image again.
  Install and use in the same step. What it writes in `/workspace` and
  `/cache` stays, and is handed back to the ordinary user afterwards.

What changes is how much stands between a pipeline and the server. An
ordinary step is an unprivileged user in a container; a root step is the
kernel's root user held in by the container alone, so a flaw in the
container runtime or the kernel that lets root out is worth more to
whoever can push to a repository. Turn it on if you trust everyone who can
push as you would with a shell on the server's containers, which is what
GitHub's own `container:` jobs assume. `sudo` isn't needed in a root step
(and `sudo` from another user doesn't work in any step).

## Steps that need the machine

Some jobs can't run in a closed container at all: GUI tests that load a
kernel module (`modprobe vkms`), `docker build` or `docker run` inside the
job, Flatpak's builder, anything that makes user namespaces or mounts. For
those a step can ask for the whole machine:

```yaml
steps:
  - name: gui
    image: archlinux:latest
    privileged: true
    commands:
      - pacman -Syu --noconfirm --needed kmod mesa weston
      - modprobe vkms
      - ./scripts/gui-test.sh
```

Such a step is root with every kernel call, the host's `/dev` (so a
device a module makes shows up as soon as it is loaded), the host's
`/lib/modules` (read-only, so `modprobe` works), and room at
`/var/lib/docker` and `/var/lib/containers` for a container runtime of its
own. Start that runtime in the step (`dockerd &` in an image that has
Docker, such as `docker:dind`); the server's own runtime is never handed
in. A module the step loads stays loaded on the server after the build.
The step is still on the build network, with the same memory, CPU and
time limits, and still gets secrets only in a build started by hand.

**Nothing holds a privileged step in.** It can read the server's disks,
load kernel code and reach everything root can. It is off for every
repository until the server's owner names the repository in helper.env:

```sh
BUILD_PRIVILEGED=uq,kyko
```

A pipeline with such a step in any other repository fails before anything
runs and says why. Name a repository only if you would give everyone who
can push to it (each person, and each read-write access token) root on the
server, because with builds on push that is what a push can now do. Keep
`privileged: true` to the steps that need it; the rest of the pipeline
stays as closed as before.

## Builds at set times

A pipeline can list times to build by itself:

```yaml
# .cirrus/nightly.yml
schedule:
  - daily 03:00
  - weekly mon 12:30
  - hourly
steps: …
```

`hourly` is on the hour; times are by the gateway's clock, up to five a
pipeline. They count only once you turn them on for the repository:
**Settings**, **Builds by themselves**, **At the times its pipelines
list**, with or without waking the server. That is confirmed, logged and
can be undone, like builds on push.

- What builds is the default branch, under each pipeline there that lists
  a time that has come. Other branches' schedules are not read.
- The build waits for the server like one from a push, for up to a day,
  and replaces an earlier scheduled build of the same pipeline that is
  still waiting.
- These builds never get secrets.
- A time that passes while the gateway is stopped is not made up later.

## Builds on push

Off for every repository. To turn it on, open the repository's **Settings**
tab, **Builds by themselves**, and choose:

- **On every push, once the server is awake.** A push makes a build that
  waits on the gateway until the server is awake, then goes to it. It waits
  up to a day.
- **On every push, waking the server if it sleeps.** The same, and the
  gateway also sends the wake you'd send from the panel. This is the only
  thing that wakes the server for a build.

Both are confirmed once, logged, and can be undone from the Changelog.

What a push builds:

- A branch it moved, and only if the commit has a `.cirrus/build.yml`.
  Deleted branches don't build.
- Only branches the file lists under `branches:` (a name, or a prefix with
  `*` at the end), or every branch if it has no list:

  ```yaml
  branches:
    - main
    - release/*
  steps: …
  ```

  Pressing **Run build** ignores the list.
- A tag it made or moved, only under a pipeline that lists it under
  `tags:` (the same kind of list). A pipeline with no `tags:` builds no
  tags.

  ```yaml
  # .cirrus/release.yml
  tags:
    - v*
  artifacts:
    - dist
  steps: …
  ```
- The repository's other pipelines build a branch only when they list it
  under `branches:`. So one push can start `build.yml` and, say,
  `nightly.yml`, each as its own build.
- Builds a push starts never get secrets, tags included. A release that
  uploads somewhere is started by hand.
- A pipeline file that doesn't read shows as a failed build, with the
  reason, so the push that broke it is noticed.
- A newer push to a branch replaces its build that is still waiting for the
  server. A build already sent to the server isn't stopped.
- At most 5 builds per push, however much it moved. The Changelog says
  when some were left out.

Anyone who can push to the repository (every person you've allowed, and
every read-write access token) can start builds this way, and decides what
the steps run, as they could by pressing Run build. The steps are as
restricted as any build (below).

## What a step can and can't do

Every step's container runs with settings the pipeline can't change:

| | |
|---|---|
| User | 65532, not root, with no capabilities and `no-new-privileges` |
| Files | The source at `/workspace`, which later steps see too, and `$HOME` (`/workspace/.cirrus-home`) for caches. The image's own files are read-only; `/tmp` is a 1 GB scratch space |
| Network | Its own network, `cirrusux-build`: the internet, but not this machine, your local network, Tailscale addresses or cloud metadata. DNS is allowed through |
| Limits | `BUILD_MEMORY_MB`, `BUILD_CPUS`, 1024 processes, and the pipeline's timeout |
| Never | Privileged mode (unless the step asks and the server names its repository), the host's network, the Docker or Podman socket, devices, other folders |

So a step can download packages and run tests. Installing system packages
takes a [root step](#steps-that-install-packages), and building container
images or anything else that needs the machine takes a
[privileged step](#steps-that-need-the-machine); both are off until the
server's owner allows them, and the table above is what every other step
gets. The runtime's socket is never handed to any step.

The firewall rules are an nftables table, `inet cirrusux_build`, loaded
before every build; if they can't be loaded, the build stops before
anything runs. Builds use the same container runtime as your apps, but
their own network, and each container is removed after its step.

The source is the commit as `git archive` makes it: no `.git` folder, and
no submodules. A script that asks git which files are the project's
(`git ls-files`, `git diff --exit-code`), or wants history, tags or `git
describe`, needs `git: true` or `git: full` in the pipeline ([History and
other repositories](#history-and-other-repositories)) and an image that
has git. A submodule kept on this CirrusUX can be named under `sources:`
with the submodule's folder as its `path:`. The commit is always in
`CIRRUS_COMMIT`.

## While it runs

The server keeps the build's job unit (`cirrusux-job-<id>`) running, which
also keeps a sleeping server awake until it ends. **Cancel** stops the step
that is running and skips the rest. A build that is still waiting to start
is cancelled on the gateway.

In the split setup the repositories are on the gateway and builds run on
the server, so the server must be awake to start one: wake it first.

The panel keeps the first 4 MB of a build's log, and the last 30 builds of
each repository. The server keeps each build's status and log for a week in
`/var/lib/cirrusux/builds/`, and removes the workspace when the build
ends. A repository that is renamed keeps its old builds under the old
name.

## Limits

- One step at a time per build; you can start several builds, and they
  run side by side.
- The source is up to 1 GB packed and 2 GB unpacked.
- The workspace has no size limit of its own: it uses the server's disk.
- A pipeline file is up to 64 KB, with up to 50 commands a step.

## Coming from GitHub Actions

A workflow file doesn't run here as it is: there are no `uses:` actions, and
a pipeline is one list of steps. Most of what a workflow does has a direct
counterpart.

| In a workflow | Here |
|---|---|
| `.github/workflows/ci.yml` | `.cirrus/build.yml` |
| Other workflows (`release.yml`, …), `workflow_dispatch` | [Other pipelines](#more-than-one-pipeline), started with Run build |
| `on: push`, `branches:` | [Builds on push](#builds-on-push), `branches:` in the pipeline |
| `on: push: tags:` | `tags:` in the pipeline |
| `on: schedule:` with a cron line | [`schedule:`](#builds-at-set-times) in the pipeline: `hourly`, `daily 03:00`, `weekly mon 03:00` |
| `options: --privileged`, `modprobe`, `docker run` in a job, Flatpak's builder | A [privileged step](#steps-that-need-the-machine), for repositories the server names |
| A workflow that pushes the repository on to another host | [Copies to GitHub](GIT.md#copying-to-github), done by the gateway, not by a build |
| `if: always()`, `if: failure()` clean-up steps | `always: true` on the step |
| `continue-on-error: true` | `allow_failure: true` on the step |
| `fetch-depth: 0`, `git describe` | `git: full`; `git: true` for the last 50 commits |
| A workflow or scripts shared between repositories (`uses: you/shared/.github/workflows/x.yml@v1`) | Keep the scripts in one repository here and name it under [`sources:`](#history-and-other-repositories) |
| Submodules, a second `actions/checkout` of another repository | `sources:` |
| `on: pull_request` | There are no pull requests: push the branch, and it builds |
| `jobs:` side by side, `needs:` | Steps, one after another, sharing `/workspace` |
| `runs-on:` + `container:` | Each step's `image:` |
| `actions/checkout` | Not needed: the source is already in `/workspace` |
| `actions/setup-go`, `setup-node`, `setup-python`, `dtolnay/rust-toolchain` | An image that has it: `golang:1.27`, `node:26`, `python:3.14`, `rust:1` |
| `sudo apt-get install`, `pacman -S` in a `container:` job | A [root step](#steps-that-install-packages), or an image with the packages |
| `actions/cache`, `Swatinem/rust-cache` | `cache: true`, and point the tool at `/cache` (`CARGO_HOME`, `GOCACHE`, `npm_config_cache`) |
| `actions/upload-artifact` | [`artifacts:`](#files-a-build-keeps) |
| `actions/download-artifact` between jobs | Not needed: later steps see earlier steps' files |
| `secrets.NAME` | `secrets: [NAME]` on the step, in a pipeline you start by hand |
| `secrets.GITHUB_TOKEN`, `gh release create` | A token of your own as a secret, in an image with `gh` |
| `env:`, `working-directory:` | `env:`, and `cd` in the command |
| `timeout-minutes:` | `timeout:` for the whole pipeline |
| `$GITHUB_SHA`, `$GITHUB_REF_NAME`, `$GITHUB_REPOSITORY` | `$CIRRUS_COMMIT`, `$CIRRUS_REF`, `$CIRRUS_REPO` |
| `$GITHUB_WORKSPACE`, `$RUNNER_TEMP` | `/workspace`, `/tmp` |

A job that sets up a tool and runs a few commands becomes one step:

```yaml
# .github/workflows/ci.yml                 # .cirrus/build.yml
jobs:                                      cache: true
  test:                                    steps:
    runs-on: ubuntu-latest                   - name: test
    steps:                                     image: rust:1
      - uses: actions/checkout@…               env:
      - uses: dtolnay/rust-toolchain@…           CARGO_HOME: /cache/cargo
        with: { components: clippy }             CARGO_TARGET_DIR: /cache/target
      - uses: Swatinem/rust-cache@…            commands:
      - run: cargo clippy -- -D warnings         - rustup component add clippy
      - run: cargo test --locked                 - cargo clippy -- -D warnings
                                                 - cargo test --locked
```

What has no counterpart yet, so those jobs stay where they are or run by
hand:

- **A matrix.** Write a step per variant.
- **Jobs side by side.** Steps run one after another.
- **Secrets in a build a push or tag starts.** Start those by hand.
- **Pushing from a build** (a bot commit, a tag). A build has no way in
  to this server's Git, by design.
- **Services beside a job** (`services:`). Start the service in the step,
  or in a privileged step with its own container runtime.
- **GitHub's own services**: build attestations, Pages, code scanning
  uploads, Dependabot. Publishing a GitHub release from a step works with
  a token, since a step can reach the internet.

CirrusUX's own `.cirrus/build.yml` and `.cirrus/release.yml` are worked
examples of a workflow moved over.
