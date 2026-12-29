package gateway

import (
	"debug/elf"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"

	"cirrusux/internal/confine"
)

// The terminal's sandbox. ssh and sftp run as the gateway's own user, whose
// files hold the panel's keys, and sftp has a side for "this machine":
// !command, lls, lcd, get and put. That machine is the gateway, not the
// person's computer. So each session's program gets walls of its own
// (internal/confine): it can run ssh and sftp and nothing else, read the
// system's libraries and the few files ssh needs to find and trust the
// server, add to known_hosts, and reach the server's SSH port. Its working
// folder is an empty one made for the session, which it can list and not
// write to. The gateway's data folder and /etc/cirrusux are out of reach.
//
// Without Landlock ssh runs as before, since it has no such side with the
// options terminalArgv gives it, and sftp isn't offered.

// termBox is what was found for the sandbox on this machine.
type termBox struct {
	ssh, sftp string // full paths; sftp is "" when it isn't installed
	loader    string // the program that starts them, "" for static ones
	// why says why there is no sandbox, "" when there is one.
	why string
}

// termLibs is where programs' libraries and terminal descriptions are, and
// termEtc what ssh reads to start and to find the server. Not /etc as a
// whole, and not /etc/ssh/ssh_config: ssh runs with -F /dev/null.
var (
	termLibs = []string{"/usr/lib", "/usr/lib64", "/usr/lib32", "/usr/local/lib", "/lib", "/lib64", "/lib32",
		"/usr/share/terminfo", "/usr/share/locale", "/usr/share/zoneinfo", "/usr/share/crypto-policies", "/nix/store", "/gnu/store"}
	termEtc = []string{
		"/etc/ld.so.cache", "/etc/ld.so.conf", "/etc/ld.so.conf.d", "/etc/localtime", "/etc/passwd", "/etc/group", "/etc/nsswitch.conf",
		"/etc/hosts", "/etc/host.conf", "/etc/resolv.conf", "/etc/gai.conf", "/etc/services", "/etc/terminfo",
		"/etc/ssl", "/etc/pki", "/etc/crypto-policies", "/etc/ssh/ssh_known_hosts", "/etc/ssh/ssh_known_hosts2",
		"/dev/urandom", "/dev/random", "/dev/zero",
	}
)

// noLocalSide are the options that keep ssh from running or opening
// anything on the gateway for the person at the keyboard. All are ssh's
// defaults today; they are spelled out so a changed default can't open one.
// EnableEscapeCommandline is newer than some ssh in use, hence IgnoreUnknown.
var noLocalSide = []string{
	"-o", "PermitLocalCommand=no", "-o", "IgnoreUnknown=EnableEscapeCommandline", "-o", "EnableEscapeCommandline=no",
	"-o", "ProxyCommand=none", "-o", "ForwardAgent=no", "-o", "ForwardX11=no", "-o", "UpdateHostKeys=no",
}

// loaderOf is the dynamic loader a program names, which the kernel starts
// in its place and so must be allowed to run.
func loaderOf(program string) string {
	f, err := elf.Open(program)
	if err != nil {
		return ""
	}
	defer f.Close()
	for _, p := range f.Progs {
		if p.Type != elf.PT_INTERP {
			continue
		}
		b := make([]byte, p.Filesz)
		if _, err := p.ReadAt(b, 0); err != nil {
			return ""
		}
		for i, c := range b {
			if c == 0 {
				b = b[:i]
				break
			}
		}
		return string(b)
	}
	return ""
}

// findTermBox looks for ssh and sftp and tries ssh inside the walls.
func findTermBox() termBox {
	if !confine.Supported() {
		return termBox{why: "this machine's kernel has no Landlock (Linux 5.19 or newer)"}
	}
	full := func(name string) string {
		p, err := exec.LookPath(name)
		if err != nil {
			return ""
		}
		if q, err := filepath.EvalSymlinks(p); err == nil {
			p = q
		}
		if p, err = filepath.Abs(p); err != nil {
			return ""
		}
		return p
	}
	b := termBox{ssh: full("ssh"), sftp: full("sftp")}
	if b.ssh == "" {
		return termBox{why: "ssh isn't installed on the gateway (the openssh-client package)"}
	}
	b.loader = loaderOf(b.ssh)
	scratch, err := os.MkdirTemp("", "cirrusux-term-*")
	if err != nil {
		return termBox{why: "no folder for it: " + err.Error()}
	}
	defer os.RemoveAll(scratch)
	cmd := exec.Command(b.ssh, "-V")
	cmd.Dir, cmd.Env = scratch, []string{"HOME=" + scratch}
	if err := confine.Start(cmd, b.rules(scratch, "", "", "localhost", 22)); err == nil {
		err = cmd.Wait()
	} else {
		return termBox{why: err.Error()}
	}
	if err != nil {
		return termBox{why: "ssh doesn't start in it: " + err.Error()}
	}
	return b
}

// rules are the walls of one session: scratch is its empty working folder,
// pub the panel's public key and known the server's host keys, two files.
func (b termBox) rules(scratch, pub, known, host string, port int) confine.Rules {
	r := confine.Rules{
		Run:     []string{b.ssh, b.sftp, b.loader},
		Read:    append(append([]string{scratch, pub}, termLibs...), termEtc...),
		Write:   []string{known},
		Devices: []string{"/dev/tty"},
		Ports:   []uint16{uint16(port)},
		Unix:    true, // the agent that signs with the panel's key (terminal_key.go)
	}
	if _, err := netip.ParseAddr(host); err != nil {
		r.Ports = append(r.Ports, 53) // a name: looked up over TCP when the answer is long
	}
	r.Run = nonEmpty(r.Run)
	r.Read, r.Write = nonEmpty(r.Read), nonEmpty(r.Write)
	return r
}

func nonEmpty(list []string) []string {
	out := list[:0]
	for _, p := range list {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// termBox finds the sandbox once.
func (s *Server) termBox() termBox {
	t := &s.terms
	t.boxOnce.Do(func() {
		t.box = findTermBox()
		if t.box.why != "" {
			slog.Warn("the terminal runs ssh without a sandbox, and offers no sftp (docs/CONFIG.md)", "why", t.box.why)
		}
	})
	return t.box
}

// sftpRefused says why a Files (sftp) session can't be opened here, "" when
// it can.
func (s *Server) sftpRefused() string {
	if s.termCmd != nil {
		return ""
	}
	switch b := s.termBox(); {
	case b.why != "":
		return "Files (sftp) is off on this gateway: it only runs inside a sandbox, and " + b.why + ". Use the File manager instead."
	case b.sftp == "":
		return "Files (sftp) is off: sftp isn't installed on the gateway (the openssh-client package)."
	}
	return ""
}

// startBoxed starts a session's program inside its walls, in a new empty
// folder that the caller removes when the session ends.
func (s *Server) startBoxed(b termBox) (start func(*exec.Cmd) error, scratch string, err error) {
	scratch, err = os.MkdirTemp("", "cirrusux-term-*")
	if err != nil {
		return nil, "", err
	}
	// ssh adds a new host key to the end of this file; it can't make it.
	known := filepath.Join(s.termDir(), "known_hosts")
	f, err := os.OpenFile(known, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		os.RemoveAll(scratch)
		return nil, "", fmt.Errorf("the host key file: %v", err)
	}
	f.Close()
	rules := b.rules(scratch, s.terminalPubFile(), known, s.cfg.Terminal.Host, s.cfg.Terminal.Port)
	return func(cmd *exec.Cmd) error {
		cmd.Dir = scratch
		cmd.Env = append(cmd.Env, "HOME="+scratch)
		return confine.Start(cmd, rules)
	}, scratch, nil
}
