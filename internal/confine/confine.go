// Package confine runs a program behind walls the kernel keeps, with
// nothing installed and no root: Landlock says which files and ports it
// may use, a seccomp filter which sockets it may open, and no_new_privs
// keeps sudo and other set-user-ID programs from raising it. All of it
// holds for whatever the program starts, and can't be taken off again.
//
// Git hosting runs git this way (githost/sandbox.go): git reads bytes
// strangers wrote, and it runs as the gateway's own user. The terminal
// runs ssh and sftp this way (gateway/terminal_sandbox.go), so sftp's
// commands for "this machine" find nothing to read, write or run.
package confine

import "errors"

// Rules are what a confined program may use. Everything else is refused.
// A path that isn't there is left out.
type Rules struct {
	Run   []string // read and execute, folders with all in them
	Read  []string // read only
	Write []string // read, write, make and delete; never execute or link
	// Ports are the TCP ports it may connect to, on any address. With
	// none it can open no network socket at all.
	Ports []uint16
	// Devices are terminals and the like: read, write and their own
	// controls (a password prompt turns the echo off with one).
	Devices []string
	// Unix lets it open Unix sockets too, which a program that asks an
	// agent for a signature needs. The kernel has no rule yet for which
	// ones, so only for a program that connects where we tell it to.
	Unix bool
}

// ErrUnsupported is Start's answer where the kernel has no usable Landlock.
var ErrUnsupported = errors.New("this machine's kernel can't confine programs (Landlock, Linux 5.19 or newer)")
