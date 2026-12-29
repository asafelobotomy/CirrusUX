//go:build amd64 || arm64

package confine

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

// The seccomp filter covers what Landlock doesn't: sockets other than TCP
// (the panel's own Unix socket and the container runtime's among them),
// io_uring, which can open sockets unseen, and doors into the kernel that
// git never uses.

// Classic BPF, as seccomp reads it.
const (
	bpfLoad = 0x20 // ld [k]
	bpfJeq  = 0x15
	bpfJge  = 0x35
	bpfRet  = 0x06

	retAllow = 0x7fff0000
	retErrno = 0x00050000

	atNumber = 0
	atArch   = 4
	atArg0   = 16 // its low half; both machines are little-endian
)

// numbers are the system calls named here, by machine.
type numbers struct {
	arch, socket uint32
	refused      []uint32
}

var machines = map[string]numbers{
	"amd64": {arch: 0xc000003e, socket: 41, refused: []uint32{
		101,      // ptrace
		310, 311, // process_vm_readv, process_vm_writev
		425, 426, 427, // io_uring
		272, 308, // unshare, setns
		321, 298, 323, // bpf, perf_event_open, userfaultfd
		248, 249, 250, // add_key, request_key, keyctl
		76, // truncate by name, which Landlock before version 3 misses
	}},
	"arm64": {arch: 0xc00000b7, socket: 198, refused: []uint32{
		117, 270, 271, 425, 426, 427, 97, 268, 280, 241, 282, 217, 218, 219, 45,
	}},
}

type instruction struct {
	code   uint16
	jt, jf uint8
	k      uint32
}

// filter is the program. Each test that fails returns on the spot, so no
// jump is longer than two instructions.
func filter(m numbers, network, unix bool) []instruction {
	refuse := func(e syscall.Errno) instruction { return instruction{code: bpfRet, k: retErrno | uint32(e)} }
	p := []instruction{
		{code: bpfLoad, k: atArch},
		{bpfJeq, 1, 0, m.arch},
		refuse(syscall.EPERM), // 32-bit calls, whose numbers differ
		{code: bpfLoad, k: atNumber},
		{bpfJge, 0, 1, 0x40000000}, // x32's numbers
		refuse(syscall.EPERM),
	}
	for _, nr := range m.refused {
		p = append(p, instruction{bpfJeq, 0, 1, nr}, refuse(syscall.EPERM))
	}
	p = append(p, instruction{bpfJeq, 1, 0, m.socket}, instruction{code: bpfRet, k: retAllow})
	var families []uint32
	if network {
		families = []uint32{syscall.AF_INET, syscall.AF_INET6, syscall.AF_NETLINK}
	}
	if unix {
		families = append(families, syscall.AF_UNIX)
	}
	if len(families) > 0 {
		p = append(p, instruction{code: bpfLoad, k: atArg0})
		for _, family := range families {
			p = append(p, instruction{bpfJeq, 0, 1, family}, instruction{code: bpfRet, k: retAllow})
		}
	}
	return append(p, refuse(syscall.EAFNOSUPPORT))
}

// filterCalls puts the filter on the calling thread, which must have
// no_new_privs already.
func filterCalls(network, unix bool) error {
	p := filter(machines[runtime.GOARCH], network, unix)
	prog := struct {
		n uint16
		p *instruction
	}{uint16(len(p)), &p[0]}
	const prSetSeccomp, modeFilter = 22, 2
	if _, _, errno := syscall.Syscall(syscall.SYS_PRCTL, prSetSeccomp, modeFilter, uintptr(unsafe.Pointer(&prog))); errno != 0 {
		return fmt.Errorf("the system call filter: %w", errno)
	}
	return nil
}
