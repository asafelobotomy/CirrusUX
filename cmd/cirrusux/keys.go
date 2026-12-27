package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// The computer's own password store keeps the keys where there is one:
// the keychain of macOS, the Credential Manager of Windows, or on Linux
// what secret-tool reaches (GNOME's keyring, KWallet). They go nowhere else:
// a computer without one uses CIRRUSUX_TOKEN.

type keyStore interface {
	get(account string) (string, error)
	set(account, key string) error
	remove(account string) error
}

// keyService is what the keys are filed under.
const keyService = "cirrusux"

// inSystem is a server's Keep when its key is in the password store.
const inSystem = "system"

// keyWait is how long the password store may take: it can ask the person
// to unlock it.
const keyWait = time.Minute

// canKeep sees that the password store keeps something, before a key is
// made that would have nowhere to go.
func (t *tool) canKeep() error {
	err := errors.New("there is none on this computer")
	if t.keys != nil {
		const at = "test"
		want := random()
		if err = t.keys.set(at, want); err == nil {
			var got string
			// Some stores say yes and keep nothing.
			if got, err = t.keys.get(at); err == nil && got != want {
				err = errors.New("it kept nothing")
			}
			_ = t.keys.remove(at)
		}
	}
	if err == nil {
		return nil
	}
	hint := ""
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		hint = " On Linux that is the desktop's keyring, reached with secret-tool (Debian and Ubuntu: libsecret-tools)."
	}
	return exitError{exitSignin, fmt.Sprintf("a key is only kept in this computer's password store, which can't be used: %v.%s Without one, make a key in the panel (Settings, Command line), and give it in CIRRUSUX_TOKEN with the panel's address in CIRRUSUX_URL", err, hint)}
}

// keep puts a server's key in the password store.
func (t *tool) keep(s server) (server, error) {
	if t.keys == nil {
		return s, t.canKeep()
	}
	err := t.keys.set(s.URL, s.Key)
	if err == nil {
		var got string
		if got, err = t.keys.get(s.URL); err == nil && got != s.Key {
			err = errors.New("it kept nothing")
		}
	}
	if err != nil {
		return s, fmt.Errorf("this computer's password store didn't take the key: %w", err)
	}
	s.Keep, s.Key = inSystem, ""
	return s, nil
}

// fromFile moves a key that an earlier version left in the settings file to
// the password store. Until there is one it goes on working from there.
func (t *tool) fromFile(set settings, name string) {
	kept, err := t.keep(set.Servers[name])
	if err == nil {
		set.Servers[name] = kept
		err = t.save(set)
	}
	if err != nil {
		fmt.Fprintf(t.err, "Warning: your key for %s is unencrypted in %s, and can't move to the password store: %v\n", name, t.file(), err)
	}
}

// withKey is a server with its key, wherever that is kept.
func (t *tool) withKey(s server) (server, error) {
	if s.Keep != inSystem || s.Key != "" {
		return s, nil
	}
	err := errors.New("there is none on this computer")
	if t.keys != nil {
		s.Key, err = t.keys.get(s.URL)
	}
	if err == nil && s.Key == "" {
		err = errors.New("it isn't there")
	}
	if err != nil {
		return s, exitError{exitSignin, fmt.Sprintf("your key is in this computer's password store, which didn't give it: %v. Run cirrusux login again, or give a key in CIRRUSUX_TOKEN where nobody can unlock the store", err)}
	}
	return s, nil
}

// drop removes a server's key from the password store.
func (t *tool) drop(s server) {
	if s.Keep == inSystem && t.keys != nil {
		_ = t.keys.remove(s.URL) // gone, or of no use once the panel forgot it
	}
}

// keyTool runs the store's own command, with in as what is typed: what is
// on a command line, others on the computer can see.
func keyTool(in, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), keyWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = time.Second
	cmd.Stdin = strings.NewReader(in)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		if said := strings.TrimSpace(errs.String()); said != "" {
			return "", errors.New(said)
		}
		return "", err
	}
	return strings.TrimRight(out.String(), "\r\n"), nil
}

// secretTool is libsecret's command, on Linux and the like.
type secretTool struct{}

func (secretTool) get(account string) (string, error) {
	return keyTool("", "secret-tool", "lookup", "service", keyService, "account", account)
}

func (secretTool) set(account, key string) error {
	_, err := keyTool(key, "secret-tool", "store", "--label=CirrusUX at "+account, "service", keyService, "account", account)
	return err
}

func (secretTool) remove(account string) error {
	_, err := keyTool("", "secret-tool", "clear", "service", keyService, "account", account)
	return err
}

// keychain is that of macOS.
type keychain struct{}

const security = "/usr/bin/security"

func (keychain) get(account string) (string, error) {
	return keyTool("", security, "find-generic-password", "-s", keyService, "-a", account, "-w")
}

func (keychain) set(account, key string) error {
	if strings.ContainsAny(account+key, "\"\\\r\n") {
		return errors.New("it can't be written there")
	}
	_, err := keyTool(fmt.Sprintf("add-generic-password -U -s \"%s\" -a \"%s\" -w \"%s\"\n", keyService, account, key), security, "-i")
	return err
}

func (keychain) remove(account string) error {
	_, err := keyTool("", security, "delete-generic-password", "-s", keyService, "-a", account)
	return err
}

// ownKeys is systemKeys; tests, which start this program too, replace it.
var ownKeys = systemKeys

// systemKeys is this computer's password store, or nil.
func systemKeys() keyStore {
	switch runtime.GOOS {
	case "darwin":
		return keychain{}
	case "windows":
		return windowsKeys()
	}
	if _, err := exec.LookPath("secret-tool"); err != nil {
		return nil
	}
	return secretTool{}
}
