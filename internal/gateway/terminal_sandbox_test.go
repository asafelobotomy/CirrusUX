//go:build linux

package gateway

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/access"
	"cirrusux/internal/confine"
)

// The walls name two programs and their loader to run, and nothing of the
// gateway's own but the two files ssh needs.
func TestTermBoxRules(t *testing.T) {
	b := termBox{ssh: "/usr/bin/ssh", sftp: "/usr/bin/sftp", loader: "/lib64/ld-linux-x86-64.so.2"}
	data := "/var/lib/cirrusux-gateway"
	r := b.rules("/tmp/cirrusux-term-1", data+"/terminal/id_ed25519.pub", data+"/terminal/known_hosts", "homeserver", 2222)
	if want := []string{"/usr/bin/ssh", "/usr/bin/sftp", "/lib64/ld-linux-x86-64.so.2"}; !slices.Equal(r.Run, want) {
		t.Errorf("may run %v, want %v", r.Run, want)
	}
	if want := []string{data + "/terminal/known_hosts"}; !slices.Equal(r.Write, want) {
		t.Errorf("may write %v, want %v", r.Write, want)
	}
	for _, p := range slices.Concat(r.Run, r.Read, r.Write, r.Devices) {
		for _, never := range []string{data, data + "/terminal", data + "/terminal/id_ed25519", "/etc", "/etc/cirrusux", "/", "/usr", "/usr/bin", "/bin", "/bin/sh", "/tmp", "/run", "/var", "/home", "/proc"} {
			if p == never {
				t.Errorf("%s is inside the walls", p)
			}
		}
	}
	if !slices.Contains(r.Read, data+"/terminal/id_ed25519.pub") || !slices.Contains(r.Read, "/tmp/cirrusux-term-1") {
		t.Errorf("may read %v", r.Read)
	}
	if !slices.Equal(r.Ports, []uint16{2222, 53}) || !r.Unix || !slices.Equal(r.Devices, []string{"/dev/tty"}) {
		t.Errorf("ports %v, unix %v, devices %v", r.Ports, r.Unix, r.Devices)
	}
	if r := b.rules("/tmp/x", "", "", "192.0.2.7", 22); !slices.Equal(r.Ports, []uint16{22}) {
		t.Errorf("an address needs no name lookup: %v", r.Ports)
	}
	// A static ssh has no loader, and a gateway may have no sftp.
	if r := (termBox{ssh: "/usr/bin/ssh"}).rules("/tmp/x", "", "", "homeserver", 22); !slices.Equal(r.Run, []string{"/usr/bin/ssh"}) {
		t.Errorf("may run %v", r.Run)
	}
}

// Without a sandbox there is no sftp, and the page is told why.
func TestSFTPNeedsSandbox(t *testing.T) {
	s, ts := terminalServer(t)
	s.termCmd = nil
	s.terms.boxOnce.Do(func() { s.terms.box = termBox{why: "this machine's kernel has no Landlock (Linux 5.19 or newer)"} })
	res := call(t, ts, "POST", "/api/terminal", `{"user":"alice","kind":"sftp"}`, actor)
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusConflict || !strings.Contains(string(body), "sandbox") || !strings.Contains(string(body), "File manager") {
		t.Errorf("sftp without a sandbox: %d %s", res.StatusCode, body)
	}
	var info struct{ SftpOff string }
	json.NewDecoder(call(t, ts, "GET", "/api/terminal", "", actor).Body).Decode(&info)
	if !strings.Contains(info.SftpOff, "Landlock") {
		t.Errorf("the page isn't told: %q", info.SftpOff)
	}
	s.terms.mu.Lock()
	n := len(s.terms.sessions)
	s.terms.mu.Unlock()
	if n != 0 {
		t.Error("a session was opened")
	}
}

// testSSHD runs an sshd of our own on a local port, which lets this user
// in with the panel's key. The test is skipped where that can't be done.
func testSSHD(t *testing.T, panelKey string) (port int, hostKeyLine string) {
	t.Helper()
	sshd, err := exec.LookPath("sshd")
	if err != nil {
		t.Skip("no sshd here")
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen here")
	}
	dir := t.TempDir()
	hostKey := filepath.Join(dir, "host")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", hostKey).CombinedOutput(); err != nil {
		t.Skipf("ssh-keygen: %v: %s", err, out)
	}
	pub, _ := os.ReadFile(hostKey + ".pub")
	os.WriteFile(filepath.Join(dir, "keys"), []byte(panelKey+"\n"), 0o600)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	port = l.Addr().(*net.TCPAddr).Port
	l.Close()
	conf := filepath.Join(dir, "sshd_config")
	os.WriteFile(conf, fmt.Appendf(nil, "Port %d\nListenAddress 127.0.0.1\nHostKey %s\nPidFile none\nAuthorizedKeysFile %s\nStrictModes no\n"+
		"UsePAM no\nPasswordAuthentication no\nKbdInteractiveAuthentication no\nSubsystem sftp internal-sftp\n", port, hostKey, filepath.Join(dir, "keys")), 0o600)
	cmd := exec.Command(sshd, "-D", "-e", "-f", conf)
	var log strings.Builder
	cmd.Stderr = &log
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	for i := 0; ; i++ {
		if c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
			c.Close()
			break
		}
		if i > 100 {
			t.Skipf("sshd didn't start: %s", log.String())
		}
		time.Sleep(30 * time.Millisecond)
	}
	return port, strings.TrimSpace(string(pub))
}

// A real sftp and a real ssh, through the sandbox, to an sshd of our own.
// sftp's commands for "this machine" get nowhere, and ssh still works.
func TestTerminalSandbox(t *testing.T) {
	if !confine.Supported() {
		t.Skip("no Landlock here")
	}
	me, err := user.Current()
	if err != nil || !access.UserRe.MatchString(me.Username) {
		t.Skip("no plain user name to log in as")
	}
	s, ts := terminalServer(t)
	s.termCmd = nil
	key, err := s.terminalKey()
	if err != nil {
		t.Fatal(err)
	}
	port, _ := testSSHD(t, key)
	s.cfg.Terminal = TerminalConfig{On: true, Host: "127.0.0.1", Port: port}
	if b := s.termBox(); b.why != "" || b.sftp == "" {
		t.Skipf("no sandbox or no sftp here: %+v", b)
	}
	secret := filepath.Join(s.cfg.DataDir, "people.json")
	os.WriteFile(secret, []byte("the panel's own"), 0o600)
	os.WriteFile(filepath.Join(s.cfg.DataDir, "local-password"), nil, 0o600)
	outside := t.TempDir()

	var all strings.Builder // whatever the page was sent
	open := func(kind string) (string, *bufio.Reader, func(string)) {
		res := call(t, ts, "POST", "/api/terminal", `{"user":"`+me.Username+`","kind":"`+kind+`"}`, actor)
		if res.StatusCode != http.StatusCreated {
			b, _ := io.ReadAll(res.Body)
			t.Fatalf("open %s: %d %s", kind, res.StatusCode, b)
		}
		var opened struct{ ID string }
		json.NewDecoder(res.Body).Decode(&opened)
		out := call(t, ts, "GET", "/api/terminal/"+opened.ID+"/output", "", actor)
		return opened.ID, bufio.NewReader(io.TeeReader(out.Body, &all)), func(text string) {
			if res := call(t, ts, "POST", "/api/terminal/"+opened.ID+"/input", text, actor); res.StatusCode != http.StatusNoContent {
				t.Fatalf("input %q: %d", text, res.StatusCode)
			}
		}
	}

	id, r, typed := open("sftp")
	s.terms.mu.Lock()
	scratch := s.terms.sessions[id].scratch
	s.terms.mu.Unlock()
	// The host key question is asked on the terminal, and the answer kept.
	readUntil(t, r, "(yes/no")
	typed("yes\n")
	readUntil(t, r, "sftp> ")
	stolen, planted := filepath.Join(outside, "stolen"), filepath.Join(s.cfg.DataDir, "planted")
	typed("!id; echo shell-$((40+2))\n")
	typed("lls -la " + s.cfg.DataDir + "\n")
	typed("put " + secret + " " + stolen + "\n")
	typed("get " + hostsFile + " " + planted + "\n")
	typed("get " + hostsFile + " here\n")
	typed("lmkdir " + filepath.Join(s.cfg.DataDir, "made") + "\n")
	typed("lpwd\n")
	readUntil(t, r, "Local working directory: "+scratch)
	// The other side works: this is still an SFTP client.
	typed("ls " + hostsFile + "\n")
	typed("bye\n")
	io.Copy(io.Discard, r)
	rest := all.String()
	if !strings.Contains(rest[strings.LastIndex(rest, "sftp> ls"):], "\n"+hostsFile) {
		t.Errorf("the server's side didn't answer: %q", rest)
	}
	for _, bad := range []string{"uid=", "shell-42", "local-password", "100%"} {
		if strings.Contains(rest, bad) {
			t.Errorf("sftp reached this machine (%s): %q", bad, rest)
		}
	}
	for _, p := range []string{stolen, planted, filepath.Join(s.cfg.DataDir, "made")} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s was made", p)
		}
	}
	waitFor(t, "the scratch folder to go", func() bool { _, err := os.Stat(scratch); return err != nil })
	if known, _ := os.ReadFile(filepath.Join(s.termDir(), "known_hosts")); !strings.Contains(string(known), "ssh-ed25519") {
		t.Errorf("the host key wasn't kept: %q", known)
	}

	// A shell, in the same walls: the host key is known now.
	_, r, typed = open("ssh")
	typed("echo shell-$((40+2)); exit\n")
	readUntil(t, r, "shell-42")
}

const hostsFile = "/etc/hosts"
