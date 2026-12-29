package files

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"syscall"
	"unsafe"
)

var errSharedGroup = errors.New("this folder gives its group to what is put in it, and on this disk its permissions can't be changed without losing that. Nothing was changed. On the server, chmod does it")

const accessList = "system.posix_acl_access\x00"

// permOnly sets a folder's owner, group and everyone permissions and leaves
// its other bits alone. chmod can't: it sets all of them at once, and the
// agent's unit may not set the shared-group bit (RestrictSUIDSGID=yes), not
// even to keep it. So this writes the three permissions as the shortest
// access list there is, which the kernel turns straight back into the
// folder's mode and keeps nothing else of. A folder that has a longer list
// already is left alone, since this would replace it.
func permOnly(f *os.File, m fs.FileMode) error {
	name := unsafe.Pointer(unsafe.StringData(accessList))
	if n, _, e := syscall.Syscall6(syscall.SYS_FGETXATTR, f.Fd(), uintptr(name), 0, 0, 0, 0); e == 0 && n > 0 || e != 0 && e != syscall.ENODATA {
		return errSharedGroup
	}
	const version, owner, group, other, noID = 2, 0x01, 0x04, 0x20, 0xffffffff
	list := binary.LittleEndian.AppendUint32(nil, version)
	for i, tag := range []uint16{owner, group, other} {
		list = binary.LittleEndian.AppendUint16(list, tag)
		list = binary.LittleEndian.AppendUint16(list, uint16(m.Perm()>>(6-3*i))&7)
		list = binary.LittleEndian.AppendUint32(list, noID)
	}
	if _, _, e := syscall.Syscall6(syscall.SYS_FSETXATTR, f.Fd(), uintptr(name), uintptr(unsafe.Pointer(&list[0])), uintptr(len(list)), 0, 0); e != 0 {
		return errSharedGroup
	}
	now, err := f.Stat()
	if err != nil {
		return err
	}
	if now.Mode().Perm() != m.Perm() || now.Mode()&fs.ModeSetgid == 0 {
		return errors.New("its permissions didn't come out as asked. Look at them again")
	}
	return nil
}
