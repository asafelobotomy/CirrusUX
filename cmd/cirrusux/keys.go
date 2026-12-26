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
// what secret-tool reaches (GNOME's keyring, KWallet). Elsewhere they are
// in the settings file.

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

// keep puts a server's key in the password store if it can, and otherwise
// leaves it for the settings file.
func (t *tool) keep(s server) server {
	s.Keep = ""
	if t.keys == nil || t.flags.on("in-file") {
		return s
	}
	if err := t.keys.set(s.URL, s.Key); err != nil {
		return s
	}
	// Some stores say yes and keep nothing.
	if got, err := t.keys.get(s.URL); err != nil || got != s.Key {
		return s
	}
	s.Keep, s.Key = inSystem, ""
	return s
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
		return s, exitError{exitSignin, fmt.Sprintf("your key is in this computer's password store, which didn't give it: %v. Run cirrusux login again, with --in-file where nobody can unlock the store", err)}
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
