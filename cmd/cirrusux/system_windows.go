package main

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

// What only Windows has: the Credential Manager, and a console that is
// told not to show what is typed.

var (
	advapi32    = syscall.NewLazyDLL("advapi32.dll")
	credRead    = advapi32.NewProc("CredReadW")
	credWrite   = advapi32.NewProc("CredWriteW")
	credDelete  = advapi32.NewProc("CredDeleteW")
	credFree    = advapi32.NewProc("CredFree")
	kernel32    = syscall.NewLazyDLL("kernel32.dll")
	consoleMode = kernel32.NewProc("SetConsoleMode")
)

const (
	credGeneric      = 1
	credLocalMachine = 2 // kept for this account on this computer
	echoInput        = 0x4
)

// credential is CREDENTIALW.
type credential struct {
	Flags, Type        uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        syscall.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

type credentialManager struct{}

func windowsKeys() keyStore { return credentialManager{} }

func target(account string) (*uint16, error) {
	return syscall.UTF16PtrFromString(keyService + ":" + account)
}

func (credentialManager) get(account string) (string, error) {
	name, err := target(account)
	if err != nil {
		return "", err
	}
	var c *credential
	if ok, _, err := credRead.Call(uintptr(unsafe.Pointer(name)), credGeneric, 0, uintptr(unsafe.Pointer(&c))); ok == 0 {
		return "", err
	}
	defer credFree.Call(uintptr(unsafe.Pointer(c)))
	return string(unsafe.Slice(c.CredentialBlob, c.CredentialBlobSize)), nil
}

func (credentialManager) set(account, key string) error {
	if key == "" {
		return errors.New("there is no key to keep")
	}
	name, err := target(account)
	if err != nil {
		return err
	}
	user, err := syscall.UTF16PtrFromString(keyService)
	if err != nil {
		return err
	}
	b := []byte(key)
	c := credential{Type: credGeneric, TargetName: name, CredentialBlobSize: uint32(len(b)), CredentialBlob: &b[0], Persist: credLocalMachine, UserName: user}
	if ok, _, err := credWrite.Call(uintptr(unsafe.Pointer(&c)), 0); ok == 0 {
		return err
	}
	return nil
}

func (credentialManager) remove(account string) error {
	name, err := target(account)
	if err != nil {
		return err
	}
	if ok, _, err := credDelete.Call(uintptr(unsafe.Pointer(name)), credGeneric, 0); ok == 0 {
		return err
	}
	return nil
}

// echo turns showing what is typed on or off.
func echo(on bool) error {
	h := syscall.Handle(os.Stdin.Fd())
	var mode uint32
	if err := syscall.GetConsoleMode(h, &mode); err != nil {
		return err
	}
	if mode &^= echoInput; on {
		mode |= echoInput
	}
	if ok, _, err := consoleMode.Call(uintptr(h), uintptr(mode)); ok == 0 {
		return err
	}
	return nil
}
