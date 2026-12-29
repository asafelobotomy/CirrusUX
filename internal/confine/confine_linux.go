//go:build amd64 || arm64

package confine

import (
	"fmt"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// Landlock's system calls, which have the same numbers everywhere.
const (
	sysCreateRuleset = 444
	sysAddRule       = 445
	sysRestrictSelf  = 446

	rulePath = 1
	rulePort = 2

	accessConnect = 1 << 1
	scopeAll      = 1<<0 | 1<<1 // abstract sockets, signals
)

// Landlock's file rights.
const (
	fsExecute = 1 << iota
	fsWrite
	fsRead
	fsReadDir
	fsRemoveDir
	fsRemoveFile
	fsMakeChar
	fsMakeDir
	fsMakeFile
	fsMakeSock
	fsMakeFifo
	fsMakeBlock
	fsMakeLink
	fsMove // between folders
	fsTruncate
	fsIoctl

	fsAll = fsIoctl<<1 - 1
	// fsOfFile are the rights that mean something for a file by itself.
	fsOfFile = fsExecute | fsWrite | fsRead | fsTruncate | fsIoctl

	canRead = fsRead | fsReadDir
	canRun  = canRead | fsExecute
	// Not among them: links, devices, sockets and pipes, which a program
	// could leave for something outside its walls to follow or wait on.
	canWrite = canRead | fsWrite | fsRemoveDir | fsRemoveFile | fsMakeDir | fsMakeFile | fsMove | fsTruncate
)

// abi is the kernel's Landlock version, 0 for none.
var abi = sync.OnceValue(func() int {
	n, _, errno := syscall.Syscall(sysCreateRuleset, 0, 0, 1)
	if errno != 0 {
		return 0
	}
	return int(n)
})

// Supported reports whether Start can work here. Version 2 is the first
// that lets files move between folders, which git does with every push.
func Supported() bool { return abi() >= 2 }

// Start is cmd.Start with r around the program. Use cmd.Wait as usual.
//
// The walls are put around one thread, the program is started from it and
// inherits them, and the thread ends: the rest of this process never has
// them.
func Start(cmd *exec.Cmd, r Rules) error {
	if !Supported() {
		return ErrUnsupported
	}
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread() // never unlocked: the thread ends with the goroutine
		if err := enter(r); err != nil {
			done <- fmt.Errorf("confine: %w", err)
			return
		}
		done <- cmd.Start()
	}()
	return <-done
}

// enter confines the calling thread.
func enter(r Rules) error {
	v := abi()
	attr := struct{ fs, net, scope uint64 }{fs: fsAll}
	size := uintptr(8)
	if v < 3 {
		attr.fs &^= fsTruncate
	}
	if v < 5 {
		attr.fs &^= fsIoctl
	}
	if v >= 4 {
		attr.net, size = 1<<0|accessConnect, 16
	}
	if v >= 6 {
		attr.scope, size = scopeAll, 24
	}
	fd, _, errno := syscall.Syscall(sysCreateRuleset, uintptr(unsafe.Pointer(&attr)), size, 0)
	if errno != 0 {
		return fmt.Errorf("making the rules: %w", errno)
	}
	defer syscall.Close(int(fd))
	for _, g := range []struct {
		paths []string
		may   uint64
	}{{r.Run, canRun}, {r.Read, canRead}, {r.Write, canWrite},
		{r.Devices, fsRead | fsWrite | fsIoctl}, {[]string{"/dev/null"}, fsRead | fsWrite}} {
		for _, p := range g.paths {
			if err := allowPath(fd, p, g.may&attr.fs); err != nil {
				return fmt.Errorf("allowing %s: %w", p, err)
			}
		}
	}
	if v >= 4 {
		for _, port := range r.Ports {
			rule := struct{ may, port uint64 }{accessConnect, uint64(port)}
			if _, _, errno := syscall.Syscall6(sysAddRule, fd, rulePort, uintptr(unsafe.Pointer(&rule)), 0, 0, 0); errno != 0 {
				return fmt.Errorf("allowing port %d: %w", port, errno)
			}
		}
	}
	const prSetNoNewPrivs = 38
	if _, _, errno := syscall.Syscall6(syscall.SYS_PRCTL, prSetNoNewPrivs, 1, 0, 0, 0, 0); errno != 0 {
		return fmt.Errorf("no_new_privs: %w", errno)
	}
	if _, _, errno := syscall.Syscall(sysRestrictSelf, fd, 0, 0); errno != 0 {
		return fmt.Errorf("putting the rules in force: %w", errno)
	}
	return filterCalls(len(r.Ports) > 0, r.Unix)
}

// allowPath adds a rule for a file or a folder and all in it.
func allowPath(ruleset uintptr, path string, may uint64) error {
	const oPath = 0x200000
	fd, err := syscall.Open(path, oPath|syscall.O_CLOEXEC, 0)
	if err == syscall.ENOENT || err == syscall.ENOTDIR || err == syscall.EACCES {
		return nil // not there, or out of reach anyway
	}
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		return err
	}
	if st.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		may &= fsOfFile
	}
	// The kernel's struct is packed: 12 bytes, read as such.
	rule := struct {
		may uint64
		fd  int32
	}{may, int32(fd)}
	if _, _, errno := syscall.Syscall6(sysAddRule, ruleset, rulePath, uintptr(unsafe.Pointer(&rule)), 0, 0, 0); errno != 0 {
		return errno
	}
	return nil
}
