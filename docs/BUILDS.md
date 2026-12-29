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
when someone pushes to it. Every build is in Activity.

## Turning it on

`cirrusux-setup init` asks for them, along with Git hosting. Later, add
`git builds` to `CIRRUS_FEATURES` and `features` to `HOST_MODULES` (after
`apps`) in host.env, and run `sudo cirrusux-setup apply`. By hand:

Builds need Git hosting on the gateway, and the app store's container
runtime on the server (`CONTAINER_RUNTIME`, Docker or Podman), plus
nftables (`nft`) for the firewall rules below. In the server's
`/etc/cirrusux/helper.env`:

```sh
BUILDS=yes
# Optional, with their defaults:
#BUILD_MEMORY_MB=4096     # each step's memory, swap included; unset, half the server's, from 2048 to 4096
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
  (`node:24@sha256:…`) to be sure what runs. The server downloads an image
  the first time a step names it and uses that copy from then on, without
  asking the registry: see [Images](#images).
- **commands**: run one after another with `sh -e`, each shown in the log
  before it runs. A `|` block is one command over several lines.
- **root**: `true` runs the step as root inside its container, so it can
  install packages. Only on a server that allows it; see [Steps that
  install packages](#steps-that-install-packages).
- **timeout**, **retries**, **matrix**, **services**: see [Tests](#tests).
- **env**: plain variables. `HOME`, `CI`, `PATH` and names starting with
  `CIRRUS_` are CirrusUX's. Don't put secrets in the file: anyone who can
  read the repository can read them.

The file is a small part of YAML: mappings, lists, plain or quoted text
and `|` blocks. Anything else (`[a, b]` lists, anchors, `>` blocks) is
refused with the line number, as is any setting CirrusUX doesn't know.

A repository without a pipeline gets one to start from on its Builds tab,
going by its files (Go, Node.js, Python or Rust). Nothing is added to the
repository: copy it, change it and push it.

Each step gets `CI=true`, `CIRRUS_REPO`, `CIRRUS_REF`, `CIRRUS_COMMIT`,
`CIRRUS_STEP` and `CIRRUS_BUILD`.

## Images

A step's image is downloaded the first time, and the log shows it. After
that the server uses the copy it has, and the log says `Using the image …
that is already on the server`. So a build doesn't count against a
registry's download limit each time, and builds while the registry or the
internet is away. A service's image is handled the same way.

A tag that moves, such as `latest` or `3`, therefore stays at what it was
when it was first downloaded. To follow it, say so at the top of the
pipeline file:

```yaml
images: fresh
steps: …
```

Then the registry is asked before every step. If it can't be reached, the
step still runs with the copy the server has, and the log says so. An
image pinned by digest never changes, so it needs neither. To fetch a
tag again once, remove the image on the server (`docker image rm` or
`podman image rm`, as root); the next build downloads it.

In the split setup the server must be on this release or newer to run a
pipeline that says `images:`.

## Secrets and caches

```yaml
cache: true             # or a name, such as go-1
steps:
  - name: deploy
    image: alpine:3
    secrets:
      - DEPLOY_TOKEN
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
  request or in an API answer. The file that carries it to the server is
  deleted when the build starts. For the step that names it, the helper
  writes it to a file only the build user can read, mounted read-only in
  that step's container, and the step's own shell puts it in the
  environment; the file goes when the step ends. Nothing a secret is
  called or holds reaches the environment of anything running as root.
- Output that holds a secret has it replaced with `***`. That's
  best-effort: a step that encodes or splits a value can still reveal it.
- The gateway keeps secrets encrypted in its data folder
  ([SECRETS.md](SECRETS.md)).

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

## Tests

### Results and coverage

```yaml
reports:
  tests: junit.xml        # or a list, one per line; * and ? work
  coverage: coverage.xml
  min_coverage: 80        # optional: a build that covers less fails
steps: …
```

When the steps are over, passed or failed, the server reads these files
from the workspace, and the build's page gets a **Tests** card: how many
ran, each failure with its message, the slowest tests, and the coverage.
Each failure says whether it is new or also failed in the last 10 builds
of the same pipeline, and coverage is set beside the default branch's last
passed build.

| Tool | Write the results | Write the coverage |
|---|---|---|
| Go | `go test -json ./... > tests.json` | `-coverprofile=cover.out` |
| pytest | `--junitxml=junit.xml` | `--cov --cov-report=xml` (pytest-cov) |
| Vitest | `--reporter=junit --outputFile=junit.xml` | the `lcov` reporter |
| Node's own runner | `--test-reporter=junit --test-reporter-destination=junit.xml` | `--test-reporter=lcov` |
| Gradle, Maven | the XML files they write anyway | JaCoCo's XML report |
| Anything else | JUnit XML, which most test tools can write | Cobertura, JaCoCo, LCOV |

- A build passes or fails by its steps' exit codes, not by these files.
  Only `min_coverage` can fail a build by itself; it also fails one whose
  coverage can't be read.
- `go test -json` sends its words to the file, so the log is short; the
  failures are on the card.
- Up to 500 files, 16 MB each and 64 MB together. The card names the first
  50 failures and counts them all. Secrets are hidden as in the log.
- A file that is missing or can't be read is named on the card. Coverage
  of several files is added up; for Go it counts statements, not lines.

### Several versions at once: a matrix

```yaml
steps:
  - name: test
    image: golang:{GO}
    matrix:
      GO:
        - 1.26
        - 1.27
    commands:
      - go test ./...
```

The step runs once for each value, as `test-1.26` and `test-1.27`, one
after another. With several variables it runs for every combination, up to
25. Each variable is in the step's environment, and `{GO}` stands for it in
the image's name and in the images of its services. When one variant
fails the others still run, so one build tells you which versions are
broken; the steps after the matrix are skipped. The variants share
`/workspace`, so give their report files different names
(`tests-$GO.json`).

### Databases and other services

```yaml
steps:
  - name: test
    image: python:3.14
    services:
      - name: db
        image: postgres:18
        env:
          POSTGRES_PASSWORD: test
        ready: pg_isready -h localhost -U postgres
    commands:
      - ./run-tests.sh postgresql://postgres:test@db/postgres
```

Each service runs in its own container beside the step, starts before its
first command and is removed after its last. The step reaches it by name
(`db`) or at `localhost`, on the port the program listens on; nothing
outside the build can. Up to 5 a step.

- **ready**: a command run inside the service, every second for up to 2
  minutes, until it succeeds. Without it the step starts straight away,
  often before a database takes connections.
- **env** and **args**: variables, and arguments for the image's own start
  command. Not for secrets: use a password made up for the test.
- A service runs as an ordinary user without capabilities, like a step.
  PostgreSQL 18, MySQL, Redis and RabbitMQ are fine with that. An image
  that insists on its own user or folders needs either its data somewhere
  it can write (`PGDATA: /tmp/pg` for PostgreSQL 17 and older) or `root:
  true` on the service, which the server has to allow as for [a
  step](#steps-that-install-packages).
- With Podman a service runs without `no-new-privileges`, which on Debian
  stops PostgreSQL from starting. The step itself keeps it.
- Two services of one step can't listen on the same port.
- Each has the step's memory and CPU limits to itself. When the step or a
  service fails, the end of each service's log is in the build's log.

### Tries and time limits

```yaml
  - name: browser-tests
    image: …
    timeout: 10m      # this step's own, within the pipeline's
    retries: 2        # up to 5 more tries when it fails
```

A step that passed on a later try says how many it took, so a test that
only sometimes passes isn't hidden. The files earlier tries left in
`/workspace` are still there. Services start afresh for each try.

### Only tested commits on the default branch

On the repository's Settings tab, **Require passing builds** makes
the gateway refuse a push that moves the default branch to a commit whose
builds haven't passed (`CG-220`). So the way in is:

```sh
git push origin my-work            # builds, with builds on push on
# once it has passed:
git push origin my-work:main
```

- The newest build of that commit under every pipeline that built it has to
  have passed, `.cirrus/build.yml`'s among them if the commit has one.
  Builds of tags don't count.
- It is the exact commit that counts. If the default branch has moved on,
  bring that into your branch and let it build again: what passed is then
  what lands.
- A [pull request](GIT.md#merge-when-builds-pass) does this for you:
  **Merge when builds pass** builds what the merge would put on the
  branch and lands exactly that. With this setting on, it is the only way
  to merge one into the default branch from the panel.
- The push that first makes the branch is let through. So is **Bring in from GitHub**, which you press yourself.
- A commit's builds count while they are listed, the newest 30 of the
  repository. Run it again if they are gone.
- Whoever can push can also change the pipeline in the same commit, as on
  other Git hosts. It guards against mistakes, not against someone you let
  in.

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
  Because that user owns `/workspace`, git refuses to work there as root
  ("dubious ownership") until the step runs
  `git config --global --add safe.directory /workspace`.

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

### Tests that need systemd

A step's first process is its shell, so `systemctl`, `loginctl` and user
units have nothing to talk to. A privileged step can start a container of
its own whose first process is systemd, and run the test in that:

```yaml
steps:
  - name: units
    image: docker:dind
    privileged: true
    commands:
      - |
        dockerd >/tmp/dockerd.log 2>&1 &
        until docker info >/dev/null 2>&1; do sleep 1; done
        printf '%s\n' 'FROM debian:13' \
          'RUN apt-get update && apt-get install -y --no-install-recommends systemd systemd-sysv dbus dbus-user-session && useradd -m tester' \
          > /tmp/Dockerfile
        docker build -q -t with-systemd -f /tmp/Dockerfile /tmp
        docker run -d --name sys --privileged --cgroupns=private --tmpfs /run --tmpfs /run/lock \
          -v /workspace:/workspace with-systemd /sbin/init
        until docker exec sys systemctl is-system-running 2>/dev/null | grep -Eq 'running|degraded'; do sleep 1; done
        docker exec sys loginctl enable-linger tester
        until docker exec sys test -S /run/user/1000/bus; do sleep 1; done
        docker exec -u tester -w /workspace \
          -e XDG_RUNTIME_DIR=/run/user/1000 -e DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus \
          sys sh tests/units.sh
```

The inner container has a system manager, and after `enable-linger` a
user manager with its own bus, which is what a test of a user unit and its
sandbox needs. Build the program in an earlier, ordinary step with an
image of the same distribution, so it runs in the inner one. This needs
the server to use cgroup v2, as every current distribution does.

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
**Settings**, **Automatic builds**, **At the times its pipelines
list**, with or without waking the server. That is confirmed, logged and
can be undone, like builds on push.

- What builds is the default branch, under each pipeline there that lists
  a time that has come. Other branches' schedules are not read.
- The build waits for the server like one from a push, for up to a day,
  and replaces an earlier scheduled build of the same pipeline that is
  still waiting.
- These builds never get secrets.
- A time that passes while the gateway is stopped is not made up later.

## Pull requests a build opens

A pipeline can propose the files it keeps as a change to the repository.
With a schedule and a package manager's own update command, that keeps
dependencies up to date, as Dependabot does on GitHub:

```yaml
# .cirrus/updates.yml
schedule:
  - weekly mon 05:00
cache: true
artifacts:
  - package-lock.json
pull_request:
  title: Update dependencies   # this is the title if you leave it out
  #files:                      # some of the kept files; all if left out
  #  - package-lock.json
steps:
  - name: update
    image: node:26
    env:
      npm_config_cache: /cache/npm
    commands:
      - npm update --package-lock-only --ignore-scripts
```

| Packages | Commands | Keep |
|---|---|---|
| npm | `npm update --package-lock-only --ignore-scripts` in `node:26` | `package-lock.json` |
| Rust | `cargo update` in `rust:1`, with `CARGO_HOME: /cache/cargo` | `Cargo.lock` |
| Go | `go get -u ./...` and `go mod tidy` in `golang:1.27`, with `GOPATH: /cache/go` | `go.mod`, `go.sum` |
| Python, with pip-tools | `python -m venv /tmp/v`, `/tmp/v/bin/pip install pip-tools`, `/tmp/v/bin/pip-compile --upgrade requirements.in` in `python:3.14` | `requirements.txt` |

These stay within the versions your project allows, so a new major version
is still yours to pick. Turn the times on under **Settings**, **Automatic
builds**, or press **Run build** and pick the pipeline.

- When a build of the default branch passes and a file differs, the gateway
  commits the files to the branch `cirrus/<pipeline>` and opens a pull
  request. For the lock files the
  [dependency check](GIT.md#dependency-check) reads, it lists each package's
  old and new version. With builds on push, the branch is built like any other.
- The next build that finds more brings the same pull request up to date. The
  branch only moves forward. If somebody else committed to it, it is left as it
  is, and the build's page says so.
- Close the pull request to turn those versions down. The same files aren't
  proposed again; newer ones are.
- The gateway makes the commit, so the steps get nothing to push with. A change
  under `.cirrus/` or `.github/` is refused, since the branch is built before
  you have read it.
- Up to 100 files, 16 MiB together. Files are changed or added, never deleted.
- The pull request is on this server. [Copies to
  GitHub](GIT.md#copying-to-github) take the branch there, not the pull request.

## Builds on push

Off for every repository. To turn it on, open the repository's **Settings**
tab, **Automatic builds**, and choose:

- **On every push, once the server is awake.** A push makes a build that
  waits on the gateway until the server is awake, then goes to it. It waits
  up to a day.
- **On every push, waking the server if it sleeps.** The same, and the
  gateway also sends the wake you'd send from the panel. This is the only
  thing that wakes the server for a build.

Where the gateway and the server are one machine, nothing sleeps, so the
card has the one choice, **On every push**.

Both are confirmed once, logged, and can be undone from Activity.

To push without starting builds, say so with the push:
`git push -o ci.skip`. Or say so in the commit: a branch whose newest
commit has `[skip ci]` in its message (also `[ci skip]`, `[no ci]`,
`[skip actions]`, `[actions skip]`) builds nothing when it is pushed. A
pushed tag still builds, since that is usually the release. Activity
notes either.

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
- Builds a push starts never get secrets, tags included. A release on
  this server or on GitHub needs none ([Releases](#releases)); one that
  uploads somewhere else with a secret is started by hand.
- A pipeline file that doesn't read shows as a failed build, with the
  reason, so the push that broke it is noticed.
- A newer push to a branch replaces its build that is still waiting for the
  server. A build already sent to the server isn't stopped.
- At most 5 builds per push, however much it moved. Activity says
  when some were left out.

Anyone who can push to the repository (every person you've allowed, and
every read-write access token) can start builds this way, and decides what
the steps run, as they could by pressing Run build. The steps are as
restricted as any build (below).

## Start a build with a token

A script can start a build and ask how it went, with a read and write [access token](GIT.md#cloning-pushing-and-pulling) as the password, beside the clone address:

```sh
curl -u me:$TOKEN -H 'Content-Type: application/json' \
  -d '{"ref": "main"}' https://server.example.ts.net/git/notes/builds
curl -u me:$TOKEN https://server.example.ts.net/git/notes/builds/<id>
```

`ref` is a branch, tag or commit, and `"pipeline": "name"` picks `.cirrus/name.yml` instead of `build.yml`. The answer is the build, with its `id` and `state`. A token for one repository starts builds of that one only, and a read-only token can ask but not start.

A build started this way gets no secrets, like one from a push: a pipeline whose steps list any is refused, and is started with **Run build** in the panel.

## Release tags

A tag made on the Tags tab, or by a release made by hand, builds like a
pushed one. A repository can also tag its own releases. On its **Settings** tab, under
**Automatic builds**, name the file that holds the version:

- `Cargo.toml` (anywhere in the repository): its first `version = "…"`
  line;
- `package.json`: its `version`;
- any other file, such as `VERSION`: its first line.

When a push changes that version on the default branch, the gateway tags
the commit `v<version>`, and the tag builds like one you pushed: under
every pipeline that lists it under `tags:`, if builds on push are on.
The setting is confirmed and can be undone, and each tag made is in Activity.

If the push started builds of that commit, the tag waits until they have
passed, so a release never goes out from a commit whose own checks fail:

- When one fails or is cancelled, Activity says the tag is held back. Run
  the build again, or push a fix: the first commit on the default branch
  that passes with the same version gets the tag.
- A commit nothing builds is tagged at once.
- To release anyway, make the tag yourself on the Tags tab.

- Only a version such as `1.4.0` or `1.4.0-rc.1` is tagged.
- A tag that exists is never moved. Delete it on the Branches tab first if
  you mean to tag again.
- A push that leaves the version as it was tags nothing, so turning this
  on doesn't tag what is already there.

## Signed records

When a build passes and keeps files, the gateway writes a record of it
and signs the record with its own key. The build's page offers both:
`cirrus-build.json` and `cirrus-build.json.sig`.

```json
{
  "cirrusuxBuildRecord": 1,
  "server": "homeserver",
  "repository": "notes",
  "ref": "v1.4.0",
  "tag": true,
  "commit": "9f2c…",
  "pipeline": ".cirrus/release.yml",
  "build": "5d0e1c…",
  "startedBy": "push",
  "finished": "2026-12-26T03:10:00Z",
  "files": [
    { "path": "dist/notes-1.4.0.tar.gz", "size": 48211, "sha256": "ab34…" }
  ]
}
```

It says that this server built these files from that commit under that
pipeline, which is what a build attestation on GitHub says. To check a
file you were given:

```sh
# allowed_signers holds the line the build's page shows under "Show key"
ssh-keygen -Y verify -f allowed_signers -I cirrusux-builds -n cirrusux-build \
  -s cirrus-build.json.sig < cirrus-build.json
sha256sum notes-1.4.0.tar.gz     # the sum must be the one in cirrus-build.json
```

- The key is an Ed25519 key the gateway makes the first time it signs,
  kept encrypted in its data folder as `build-signing-key`. Publish the
  **Show key** line where people who check your releases will find
  it, such as the repository's README. The key is in the encrypted
  system backup too, for a server that has to be replaced
  ([SECRETS.md](SECRETS.md)).
- A record is only as good as the pipeline: it says what ran and what
  came out, not that the commit is one you approve of. Anyone who can
  push can get a record for what they pushed.
- Failed and cancelled builds get no record. A record stays as long as
  the build is listed, also after its files are dropped.

## Releases

A pipeline can ask for its build to become a release: a page for the tag
with notes and the files to download, on the repository's **Releases** tab.

```yaml
# .cirrus/release.yml
tags:
  - v*
artifacts:
  - dist
release:
  title: Notes {version}      # {tag} is v1.4.0, {version} is 1.4.0
  notes: dist/NOTES.md        # a kept file; written from the commits if left out
  files:                      # which kept files the release offers; all if left out
    - dist
steps:
  - name: build
    image: golang:1.27
    commands:
      - ./scripts/dist.sh     # fills dist/
```

`release: true` is enough for a release named after its tag that lists the
commits since the release before. Three more settings go under `release:`

- **draft**: `true` leaves the release as a draft. Look it over on the
  Releases tab, then publish it.
- **prerelease**: `true` or `false`. Left out, a tag such as `v1.4.0-rc.1`
  makes a pre-release and `v1.4.0` doesn't.
- **github**: `false` keeps the release on this server, though the
  repository is copied to GitHub.

When a build of a **tag** under such a pipeline passes and its files have
reached the gateway, the gateway makes a release for the tag, or takes the
one that is there, and adds every kept file under its own name
(`dist/a/x.tar.gz` becomes `x.tar.gz`; two files of one name stop the
release), and the build's signed record as `cirrus-build-<pipeline>.json`
with its `.sig` (`cirrus-build-release.json` for `release.yml`). A file
the release already has is left as it is.

The files are copies of their own, kept with the repository for as long as
the release is, also after the build has dropped its files. The release
needs no server awake and no GitHub. [Releases](GIT.md#releases) in GIT.md
says how to make one by hand and how scripts download from one.

- A build of a branch makes no release, whatever its pipeline says.
- Anyone who can push a tag a release pipeline lists can make a release.
- Several pipelines can list the same tags and each ask for a release:
  the first to pass makes it, with its title and notes, and the others
  add their files to it. That is how an AppImage or a Flatpak bundle
  built by its own pipeline joins the release.
- To try again after a failure, press Run build on the tag with the same
  pipeline. To replace a file, delete it from the release first.

### Releases on GitHub

For a repository whose [copying to GitHub](GIT.md#copying-to-github) is set
up and not set to *Never*, the gateway then publishes the release
there too: it copies the tag if it isn't there, makes the release or takes
the one that is there, and uploads the files it lacks. A draft goes when
you publish it. Where the notes were written from the commits, GitHub
writes its own.

The Releases tab and the build's page say where the copy is, or why it
wasn't published, and so does Activity. **Try GitHub again** on the
Releases tab sends what is missing.

- **No step sees a token.** The gateway publishes with the token of
  [Copies to GitHub](GIT.md#copying-to-github), which needs read and
  write access to the repository's *Contents*. So a release needs no
  secret, and a tag a push made can be released without anyone pressing a
  button.
- A step that needs the tag on GitHub while it builds (to take the
  checksum of GitHub's own archive of it, say) can wait for it: with
  copies set to **once all builds pass** or **whatever the builds say**,
  the tag is copied within a minute of its commit's branch builds
  passing, without waiting for the build the tag itself started.

  ```sh
  until git ls-remote --exit-code --tags "https://github.com/me/notes" "refs/tags/$CIRRUS_REF" >/dev/null; do sleep 15; done
  ```

### AUR packages

A release can carry packages for the
[Arch User Repository](https://aur.archlinux.org/), which you then submit
from its page. A step makes each package's folder, and `aur:` names them:

```yaml
# .cirrus/release.yml, added to the one above
artifacts:
  - dist
aur:
  - dist/aur/notes            # the folder is named after the package
  - dist/aur/notes-bin
```

Each folder holds a `PKGBUILD`, a `.SRCINFO` (`makepkg --printsrcinfo`) and
whatever else belongs to the package, such as an install script. No folders
inside it, and no file over 256 KB. These files aren't among the release's
downloads. Up to 10 packages.

**Once, for the server:** on the Repositories page, press **Create key…**
under *AUR key*, and add the line it shows to *SSH Public Key* under *My
Account* on aur.archlinux.org. Set your name and e-mail address in your Git
profile too: the AUR shows them on every commit.

**For each version:** open the release, and press **Check and submit…**
beside a package. The gateway fetches the AUR's copy, shows what would
change, and says what is wrong. It won't submit a package when

- its version isn't the release's, or isn't newer than the AUR's;
- `.SRCINFO` is for another package, or doesn't match the `PKGBUILD`;
- a checksum is missing, `SKIP`, a placeholder or wrong. Each `https`
  source is downloaded to see (up to 2 GB each), so a source on GitHub has
  to be public by then. `SKIP` is fine for a signature, and for a Git
  source that names a commit or a tag. Use `sha256sums` or `sha512sums`:
  `b2sums` alone can't be checked here;
- a file it names isn't in its folder;
- the release is a draft or a pre-release, or its tag has moved.

**Submit…** asks once more, checks everything again, and pushes one commit.
It never forces: if the package changed on the AUR since you looked, nothing
is sent and you compare again. If the AUR is down, the package stays ready
on the release.

- **Nothing is submitted by itself**, and the AUR isn't asked anything until
  you open a package.
- **A PKGBUILD is never run** on the gateway. The checks read text, so they
  don't say that the package builds: have a step do that, or build it with
  `makepkg` before you submit. A version the script works out can't be
  compared with `.SRCINFO`, which the page says.
- **The key** is an Ed25519 key used for nothing else. It is kept encrypted
  in `<data>/aur`, and opened to the gateway's memory for a submission: ssh
  gets it through a pipe, never from a file. Without a way to encrypt it, no
  key is made. No build sees it. Whoever fully controls the running server
  can still use it. The system backup leaves
  that folder out when the gateway's data is in `/var/lib/cirrusux-gateway`;
  elsewhere, add it to `BACKUP_EXCLUDE`. If the server is lost or taken, remove
  the key from your AUR account.
- **The AUR's host key** is built in (`SHA256:RFzBCUItH9LZS0cKB5UE6ceAYhBD5C8GeOBip8Z11+4`).
  A server that shows another gets nothing (`CG-566`).
- The gateway's machine needs the `ssh` program, and to reach
  aur.archlinux.org on ports 443 and 22.
- A fix to the packaging alone (a higher `pkgrel` for the same version) needs
  a release of its own, or a push by hand.

From the command line, `GET /api/git/repos/{name}/releases/{id}/aur/{package}`
gives the comparison and the action `git_aur_submit` submits it, with a key
that may do anything. The AUR key itself is made and deleted in the panel only.

## What a step can and can't do

Every step's container runs with settings the pipeline can't change:

| | |
|---|---|
| User | 65532, not root, with no capabilities and `no-new-privileges` |
| Files | The source at `/workspace`, which later steps see too, and `$HOME` (`/workspace/.cirrus-home`) for caches. The image's own files are read-only; `/tmp` is a 1 GB scratch space |
| Network | Its own network, `cirrusux-build`: the internet, but not this machine, your local network, Tailscale addresses or cloud metadata. DNS is allowed through |
| Limits | `BUILD_MEMORY_MB`, `BUILD_CPUS`, 1024 processes, and the pipeline's timeout |
| Never | Privileged mode (unless the step asks and the server names its repository), the host's network, the Docker or Podman socket, devices, other folders |

Where the server has AppArmor and Podman, as Debian does, steps run with a
profile of CirrusUX's own. It is Podman's, and also lets a step stop the
programs it started. If it can't be loaded, the log says so and `kill` fails
with `Permission denied`. Without the server's `apparmor` package, steps run
without AppArmor, as all of Podman's containers do, and the log says that.
Podman also wants some images' full names on a step, such as
`docker.io/library/postgres:18`.

A step that fails after a program was stopped for using too much memory
says so in its log. Raise `BUILD_MEMORY_MB` if that happens.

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

**Run again** on a finished build's page builds the same commit under the
same pipeline once more. As a build you start, it gets the secrets its
steps ask for.

The server keeps the build's job unit (`cirrusux-job-<id>`) running, which
also keeps a sleeping server awake until it ends. **Cancel** stops the step
that is running and skips the rest. A build that is still waiting to start
is cancelled on the gateway.

In the split setup the repositories are on the gateway and builds run on
the server, so the server must be awake to start one: wake it first.

The panel keeps the first 4 MB of a build's log, and the last 30 builds of
each repository. The server keeps each build's status and log for a week in
`/var/lib/cirrusux/builds/`, and removes the workspace when the build
ends.

A repository's builds follow it. Renamed, it keeps them, with their logs,
kept files and signed records. Deleted, they wait with it in Deleted
repositories and come back when it is restored; they are deleted when it
is deleted for good. A new repository starts with no builds, also under a
name another one had. Its cache folders on the server are by name, though:
give `cache:` a new name in the pipeline if an earlier repository of that
name used one.

A build that is no longer there answers with `CG-601`
([GIT-ERRORS.md](GIT-ERRORS.md)).

## The Builds page

**Builds** in the sidebar shows every repository's builds together:

- **The last 14 days**: how many builds passed and failed each day.
  **Usual time** is the middle one of the builds that passed in the last
  90 days, **Next scheduled** the next [set time](#builds-at-set-times),
  and **Most often fails** the step that failed most in the last 50.
- **Running now**, with each build's step.
- **Pipelines**: every pipeline file on a default branch, what starts it
  (a push, a tag, a set time, or **By hand**), how its last build went and
  how long it usually takes. The play button runs it on the default branch.
- **History**: finished builds, newest first, with **Failed**,
  **Scheduled** and **Mine** to narrow them.
- **Build limits** and **Build files**: what the server lets a step use
  (the `BUILD_…` settings above), and the newest files builds kept, to
  download.

On a phone the tables keep their first column in view: each row starts
with a mark for how the build ended, and each pipeline has its play button
there. The rest is a swipe to the side.

## Limits

- One step at a time per build, a matrix's variants too; you can start several builds, and they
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
| `strategy: matrix:` | [`matrix:`](#several-versions-at-once-a-matrix) on the step. No `include:` or `exclude:`: write those as steps |
| `services:` | [`services:`](#databases-and-other-services) on the step |
| Test report actions, coverage uploads (Codecov) | [`reports:`](#results-and-coverage) |
| Required status checks | [Only tested commits on the default branch](#only-tested-commits-on-the-default-branch) |
| Re-run jobs | **Run again** on the build's page |
| `on: pull_request` | Push the branch, and it builds: a [pull request](GIT.md#pull-requests) shows the builds of its newest commit |
| Dependabot, Renovate | [`pull_request:`](#pull-requests-a-build-opens) in a pipeline with a schedule |
| Auto-merge, merge queues | [Merge when builds pass](GIT.md#merge-when-builds-pass) on a pull request: the merged result is built, then lands |
| `jobs:` side by side, `needs:` | Steps, one after another, sharing `/workspace` |
| `runs-on:` + `container:` | Each step's `image:` |
| `actions/checkout` | Not needed: the source is already in `/workspace` |
| `actions/setup-go`, `setup-node`, `setup-python`, `dtolnay/rust-toolchain` | An image that has it: `golang:1.27`, `node:26`, `python:3.14`, `rust:1` |
| `sudo apt-get install`, `pacman -S` in a `container:` job | A [root step](#steps-that-install-packages), or an image with the packages |
| `actions/cache`, `Swatinem/rust-cache` | `cache: true`, and point the tool at `/cache` (`CARGO_HOME`, `GOCACHE`, `npm_config_cache`) |
| `actions/upload-artifact` | [`artifacts:`](#files-a-build-keeps) |
| `actions/download-artifact` between jobs | Not needed: later steps see earlier steps' files |
| `secrets.NAME` | `secrets:` on the step, a list of names, in a pipeline you start by hand |
| `gh release create`, `softprops/action-gh-release` | [`release:`](#releases) in the pipeline: the gateway makes it here from what the build kept, and on GitHub too if the repository is copied there |
| A workflow that tags a release when the version changes | [Release tags](#release-tags), a setting of the repository |
| `actions/attest-build-provenance`, `gh attestation verify` | [Signed records](#signed-records), checked with `ssh-keygen -Y verify` |
| A job that needs systemd (`loginctl enable-linger`, user units) | [A container with systemd](#tests-that-need-systemd) inside a privileged step |
| `secrets.GITHUB_TOKEN` for anything else | A token of your own as a secret, in a pipeline you start by hand |
| `env:`, `working-directory:` | `env:`, and `cd` in the command |
| `timeout-minutes:` | `timeout:` for the whole pipeline, or on a step |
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

- **Jobs side by side.** Steps run one after another.
- **Secrets in a build a push or tag starts.** Start those by hand.
- **Pushing from a build** (a bot commit). A build has no way in to this
  server's Git, by design. Release tags are made by the gateway, not by a
  build.
- **GitHub's own services**: Pages, code scanning uploads, Dependabot,
  and attestations GitHub itself vouches for (a signed record is this
  server's word, checked with its key, not GitHub's).

CirrusUX's own `.cirrus/build.yml` and `.cirrus/release.yml` are worked
examples of a workflow moved over.
