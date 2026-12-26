package files

import (
	"errors"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

var errOtherDisk = errors.New("on another disk")

// renameat2's number, which the frozen syscall package leaves out.
var sysRenameat2 = map[string]uintptr{"amd64": 316, "arm64": 276, "riscv64": 276, "arm": 382, "386": 353}[runtime.GOARCH]

const renameNoReplace = 1

// rename moves from/a to to/b and never replaces what is there. The two
// folders are open already, so nothing can swap them for others meanwhile.
func rename(from *os.Root, a string, to *os.Root, b string) error {
	f, err := from.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	t, err := to.Open(".")
	if err != nil {
		return err
	}
	defer t.Close()
	pa, err := syscall.BytePtrFromString(a)
	if err != nil {
		return err
	}
	pb, err := syscall.BytePtrFromString(b)
	if err != nil {
		return err
	}
	if sysRenameat2 == 0 {
		return errors.New("moving files isn't supported on this kind of computer")
	}
	_, _, e := syscall.Syscall6(sysRenameat2, f.Fd(), uintptr(unsafe.Pointer(pa)), t.Fd(), uintptr(unsafe.Pointer(pb)), renameNoReplace, 0)
	switch e {
	case 0:
		return nil
	case syscall.EXDEV:
		return errOtherDisk
	case syscall.EINVAL:
		return errors.New("a folder can't be moved into itself, and some kinds of disk can't move files safely")
	}
	return e
}
