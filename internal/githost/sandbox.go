package githost

import (
	"context"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"cirrusux/internal/confine"
)

// The sandbox (docs/GIT.md "What a hostile repository can reach"). git is
// a large C program that reads whatever was pushed, and it runs as the
// gateway's own user, whose files hold the panel's keys. So each git
// process gets walls of its own (internal/confine): the one repository it
// is there for, read-only unless its job is to change it, the system's
// programs, and no network but for a copy or an import. A pushed file that
// took git over would find nothing else.

// box is what one git process needs beyond the system's own programs.
type box struct {
	read, write []string
	ports       []uint16
}

// systemRun is where programs and their libraries are.
var systemRun = []string{"/usr", "/bin", "/sbin", "/lib", "/lib32", "/lib64", "/nix/store", "/gnu/store"}

// systemRead is what programs read to start, and to find and trust a host.
// Not /etc as a whole: settings with passwords in them are kept there.
var systemRead = []string{
	"/etc/ld.so.cache", "/etc/ld.so.conf", "/etc/ld.so.conf.d", "/etc/localtime", "/etc/passwd", "/etc/group", "/etc/nsswitch.conf",
	"/etc/hosts", "/etc/host.conf", "/etc/resolv.conf", "/etc/gai.conf", "/etc/services",
	"/etc/ssl", "/etc/pki", "/etc/ca-certificates", "/etc/crypto-policies", "/etc/alternatives",
	"/dev/urandom", "/dev/random", "/dev/zero",
}

// onlyReads are the git commands that change nothing in a repository.
var onlyReads = map[string]bool{
	"archive": true, "blame": true, "cat-file": true, "diff": true, "for-each-ref": true, "fsck": true, "grep": true, "log": true,
	"ls-tree": true, "merge-base": true, "rev-list": true, "rev-parse": true, "show": true, "version": true,
}

// subcommand is the git command in args, after git's own options.
func subcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-c":
			i++
		case !strings.HasPrefix(args[i], "-"):
			return args[i]
		}
	}
	return ""
}

// boxFor is the box of a command run in a repository's folder.
func boxFor(dir string, args []string) box {
	switch {
	case dir == "":
		return box{}
	case onlyReads[subcommand(args)]:
		return box{read: []string{dir}}
	}
	return box{write: []string{dir}}
}

// reaching is b with the way to another Git server open: the port of its
// address, and names over TCP. Tests use a folder as the other server.
func (b box) reaching(to string) box {
	if filepath.IsAbs(to) {
		b.write = append(b.write, to)
		return b
	}
	b.ports = []uint16{53, 443}
	if u, err := url.Parse(to); err == nil {
		if n, err := strconv.ParseUint(u.Port(), 10, 16); err == nil {
			b.ports = append(b.ports, uint16(n))
		}
	}
	return b
}

// start starts git in its box, or as it is when there is no sandbox.
func (h *Host) start(cmd *exec.Cmd, b box) error {
	if h.noSandbox != "" {
		return cmd.Start()
	}
	return confine.Start(cmd, confine.Rules{
		Run:  append(slices.Clone(h.programs), systemRun...),
		Read: append(append(slices.Clone(b.read), filepath.Join(h.home, ".gitconfig")), systemRead...), Write: b.write, Ports: b.ports,
	})
}

func (h *Host) runCmd(cmd *exec.Cmd, b box) error {
	if err := h.start(cmd, b); err != nil {
		return err
	}
	return cmd.Wait()
}

// Sandboxed reports whether git runs in the sandbox, and if not, why.
func (h *Host) Sandboxed() (bool, string) { return h.noSandbox == "", h.noSandbox }

// NoSandbox runs git without walls from now on (CIRRUS_GIT_SANDBOX=off).
func (h *Host) NoSandbox() { h.noSandbox = "CIRRUS_GIT_SANDBOX is off" }

// trySandbox makes a repository and writes to it from inside the sandbox,
// and checks that a file outside can't be read there. On a machine where
// either goes wrong git runs without it, which the panel says.
func (h *Host) trySandbox(ctx context.Context) {
	if !confine.Supported() {
		h.noSandbox = "the kernel has no Landlock (Linux 5.19 or newer)"
		return
	}
	h.programs = []string{h.git, filepath.Join(h.home, hooksDirName)}
	if out, err := h.run(ctx, "", 4096, "--exec-path"); err == nil {
		h.programs = append(h.programs, strings.TrimSpace(string(out)))
	}
	h.noSandbox = ""
	fail := func(what string, err error) { h.noSandbox = what + ": " + err.Error() }
	tmp, err := os.MkdirTemp(h.home, "sandbox-*")
	if err != nil {
		fail("the trial folder couldn't be made", err)
		return
	}
	defer os.RemoveAll(tmp)
	repo, outside := filepath.Join(tmp, "repo.git"), filepath.Join(tmp, "outside")
	if err = os.Mkdir(repo, 0o700); err == nil {
		err = os.WriteFile(outside, []byte("outside"), 0o600)
	}
	if err != nil {
		fail("the trial folder couldn't be made", err)
		return
	}
	git := func(args ...string) error {
		return h.execIn(ctx, repo, strings.NewReader("inside"), io.Discard, nil, args...)
	}
	for _, args := range [][]string{{"init", "--bare", "-q", "."}, {"hash-object", "-w", "--stdin"}} {
		if err := git(args...); err != nil {
			fail("git doesn't run in it (the gateway's log says why)", err)
			return
		}
	}
	// Not through execIn, which logs a failure: this one is meant to fail.
	cmd := exec.CommandContext(ctx, h.git, "hash-object", "--no-filters", outside)
	cmd.Dir, cmd.Env = repo, h.env()
	if h.runCmd(cmd, boxFor(repo, cmd.Args[1:])) == nil {
		h.noSandbox = "it didn't keep git from a file outside"
	}
}
