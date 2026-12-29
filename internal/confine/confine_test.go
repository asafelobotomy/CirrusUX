//go:build linux && (amd64 || arm64)

package confine

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"unsafe"
)

// The test program is also the confined one: it tries what its arguments
// say and prints what came of each.
func TestMain(m *testing.M) {
	if os.Getenv("CONFINE_TRY") == "" {
		os.Exit(m.Run())
	}
	for _, a := range os.Args[1:] {
		what, arg, _ := strings.Cut(a, "=")
		if err := try(what, arg); err != nil {
			fmt.Println(what, "no")
		} else {
			fmt.Println(what, "yes")
		}
	}
}

func try(what, arg string) error {
	switch what {
	case "read":
		_, err := os.ReadFile(arg)
		return err
	case "write":
		return os.WriteFile(arg, []byte("x"), 0o700)
	case "move":
		return os.Rename(arg, filepath.Join(filepath.Dir(arg), "sub", "moved"))
	case "link":
		return os.Symlink("/etc/passwd", arg)
	case "hardlink":
		return os.Link(arg, arg+".link")
	case "truncate":
		return os.Truncate(arg, 0)
	case "run":
		return exec.Command(arg).Run()
	case "unix", "tcp":
		c, err := net.Dial(what, arg)
		if err == nil {
			c.Close()
		}
		return err
	case "control":
		// A terminal's own controls: which one a new one would be.
		f, err := os.OpenFile(arg, os.O_RDWR|syscall.O_NOCTTY, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		var n uint32
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TIOCGPTN, uintptr(unsafe.Pointer(&n))); errno != 0 {
			return errno
		}
		return nil
	case "raised":
		raw, err := os.ReadFile("/proc/self/status")
		if err == nil && strings.Contains(string(raw), "NoNewPrivs:\t1") {
			err = fmt.Errorf("held")
		}
		return err
	}
	return fmt.Errorf("unknown")
}

func attempt(t *testing.T, r Rules, tries ...string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r.Run = append(r.Run, exe, "/usr", "/bin", "/lib", "/lib64")
	cmd := exec.Command(exe, tries...)
	cmd.Env = []string{"CONFINE_TRY=1"}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := Start(cmd, r); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	return strings.Join(strings.Fields(out.String()), " ")
}

func TestWalls(t *testing.T) {
	if !Supported() {
		t.Skip("no Landlock here")
	}
	in, out := t.TempDir(), t.TempDir()
	os.Mkdir(filepath.Join(in, "sub"), 0o700)
	secret, mine := filepath.Join(out, "secret"), filepath.Join(in, "mine")
	os.WriteFile(secret, []byte("secret"), 0o600)
	os.WriteFile(mine, []byte("#!/bin/sh\n"), 0o700)

	got := attempt(t, Rules{Write: []string{in}, Read: []string{"/proc"}},
		"read="+secret, "write="+filepath.Join(out, "new"), "truncate="+secret, "hardlink="+secret,
		"read="+mine, "write="+filepath.Join(in, "new"), "run="+mine, "link="+filepath.Join(in, "link"), "move="+filepath.Join(in, "new"),
		"run=/bin/true", "raised")
	if want := "read no write no truncate no hardlink no read yes write yes run no link no move yes run yes raised no"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if raw, _ := os.ReadFile(secret); string(raw) != "secret" {
		t.Error("the file outside was changed")
	}
	if got := attempt(t, Rules{Read: []string{in}}, "read="+mine, "write="+mine); got != "read yes write no" {
		t.Error("read only:", got)
	}
}

func TestSockets(t *testing.T) {
	if !Supported() {
		t.Skip("no Landlock here")
	}
	dir := t.TempDir()
	sock := filepath.Join(dir, "s")
	unix, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close()
	open, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer open.Close()
	other, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()

	tries := []string{"unix=" + sock, "tcp=" + open.Addr().String(), "tcp=" + other.Addr().String()}
	if got := attempt(t, Rules{Write: []string{dir}}, tries...); got != "unix no tcp no tcp no" {
		t.Error("without ports:", got)
	}
	if got := attempt(t, Rules{Unix: true}, tries...); got != "unix yes tcp no tcp no" {
		t.Error("with Unix sockets:", got)
	}
	want := "unix no tcp yes tcp no"
	if abi() < 4 {
		want = "unix no tcp yes tcp yes" // no rules for ports yet
	}
	port := uint16(open.Addr().(*net.TCPAddr).Port)
	if got := attempt(t, Rules{Write: []string{dir}, Ports: []uint16{port}}, tries...); got != want {
		t.Errorf("with one port: got %s, want %s", got, want)
	}
}

// A terminal that is only readable and writable can't be told to stop
// echoing a password; one named as a device can.
func TestDevices(t *testing.T) {
	if !Supported() {
		t.Skip("no Landlock here")
	}
	if _, err := os.Stat("/dev/ptmx"); err != nil {
		t.Skip("no terminals here")
	}
	if got := attempt(t, Rules{Devices: []string{"/dev/ptmx"}}, "control=/dev/ptmx"); got != "control yes" {
		t.Error("as a device:", got)
	}
	if abi() < 5 {
		return // the kernel has no rule for controls yet
	}
	if got := attempt(t, Rules{Write: []string{"/dev/ptmx"}}, "control=/dev/ptmx"); got != "control no" {
		t.Error("as a file:", got)
	}
}

// The walls are the program's alone: this process goes on as before.
func TestStartLeavesUsFree(t *testing.T) {
	if !Supported() {
		t.Skip("no Landlock here")
	}
	outside := filepath.Join(t.TempDir(), "outside")
	os.WriteFile(outside, []byte("x"), 0o600)
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() {
			if got := attempt(t, Rules{}, "read="+outside); got != "read no" {
				t.Error(got)
			}
			if _, err := os.ReadFile(outside); err != nil {
				t.Error(err)
			}
			if out, err := exec.Command("/bin/cat", outside).CombinedOutput(); err != nil {
				t.Errorf("%v: %s", err, out)
			}
		})
	}
	wg.Wait()
}
