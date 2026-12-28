package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"cirrusux/internal/helperapi"
)

// The agent's unit hides home folders and makes /etc read-only
// (ProtectHome=yes, ProtectSystem=full), and what it starts through sudo is
// inside that too, root or not. The few subcommands that need a home folder
// or /etc run again in a short unit of their own, so the agent's protection
// needn't be loosened for them. Each unit opens only what its subcommand
// needs; the rest of the agent's protection is kept.

// outsideEnv marks the second run. sudo drops it from the agent's
// environment, and setting it by hand only keeps the command where it is.
const outsideEnv = "CIRRUS_HELPER_OUTSIDE"

// systemdDir exists while systemd is the init system; tests replace it.
var systemdDir = "/run/systemd/system"

var (
	// Reads in home folders, writes nothing.
	opensHomesToRead = []string{"ProtectSystem=strict", "ProtectHome=read-only"}
	// Writes ~/.ssh, as the account itself. A home can be anywhere.
	opensHomes = []string{"ProtectSystem=full"}
	// Writes the account files in /etc, and a new account's home.
	opensEtcAndHomes = []string{"ProtectSystem=yes"}
	// Writes systemd-resolved's settings in /etc.
	opensEtc = []string{"ProtectSystem=yes", "ProtectHome=yes"}
)

// outside is the subcommands that run in their own unit, and what each opens.
var outside = map[string][]string{
	helperapi.CmdAccessStatus:  opensHomesToRead,
	helperapi.CmdAppMedia:      opensHomesToRead, // media may be in a home folder
	helperapi.CmdSSHKeyAdd:     opensHomes,
	helperapi.CmdSSHKeyRemove:  opensHomes,
	helperapi.CmdAccountLock:   opensEtcAndHomes, // reads other admins' keys
	helperapi.CmdAccountUnlock: opensEtcAndHomes,
	helperapi.CmdAccountCreate: opensEtcAndHomes,
	helperapi.CmdAccountRemove: opensEtcAndHomes,
	helperapi.CmdNetDNS:        opensEtc,
	helperapi.CmdNetTailscale:  opensEtc, // may first undo an old DNS change
	helperapi.CmdNetRevert:     opensEtc,
}

// keptProtection is the agent unit's other protection, kept in every one of
// these units (a test compares the two).
var keptProtection = []string{
	"PrivateTmp=yes",
	"ProtectKernelModules=yes",
	"ProtectKernelLogs=yes",
	"ProtectControlGroups=yes",
	"ProtectHostname=yes",
	"RestrictRealtime=yes",
	"RestrictSUIDSGID=yes",
	"LockPersonality=yes",
	"SystemCallArchitectures=native",
	"RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6 AF_NETLINK",
}

// needsOutside is whether a subcommand has yet to move to its own unit.
// Without systemd there is no sandbox to leave.
func needsOutside(sub string) bool {
	if _, ok := outside[sub]; !ok || os.Getenv(outsideEnv) != "" {
		return false
	}
	_, err := os.Stat(systemdDir)
	return err == nil
}

// outsideArgs is systemd-run's command line for a checked helper command
// line. systemd stops the unit if the helper's own time limit doesn't.
func outsideArgs(self, id string, args []string) []string {
	argv := []string{"--quiet", "--collect", "--wait", "--pipe",
		"--unit=cirrusux-helper-" + id,
		"--description=CirrusUX helper: " + args[0],
		"--setenv=" + outsideEnv + "=1",
		// The panel asks for the accounts every few minutes: without this
		// each time puts "Started" and "Deactivated" in the journal.
		"--property=LogLevelMax=notice",
		fmt.Sprintf("--property=RuntimeMaxSec=%d", int(timeoutFor(args[0])/time.Second)),
	}
	for _, p := range append(append([]string{}, outside[args[0]]...), keptProtection...) {
		argv = append(argv, "--property="+p)
	}
	return append(append(argv, "--", self), args...)
}

// runOutside runs a checked command line in its own unit, on this process's
// input and output, and returns its exit code.
func runOutside(args []string) (int, error) {
	self, err := os.Executable()
	if err != nil {
		return 1, err
	}
	// A little longer than the unit gets, so its own message comes through.
	ctx, cancel := context.WithTimeout(context.Background(), timeoutFor(args[0])+5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "systemd-run", outsideArgs(self, newJobID(), args)...)
	var said strings.Builder
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, &said
	err = cmd.Run()
	fmt.Fprint(os.Stderr, said.String())
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return 1, errors.New("no answer in time")
	case errors.As(err, &exit) && exit.ExitCode() > 0:
		if said.Len() == 0 {
			return 1, fmt.Errorf("its unit stopped with code %d", exit.ExitCode())
		}
		return exit.ExitCode(), nil
	case err != nil:
		return 1, fmt.Errorf("starting its unit: %v", err)
	}
	return 0, nil
}

// timeoutFor gives the slow egress report and an app that stops slowly
// longer than everything else. The
// agent waits a little longer than this for each subcommand.
func timeoutFor(sub string) time.Duration {
	if sub == helperapi.CmdEgressReport {
		return 150 * time.Second
	}
	if sub == helperapi.CmdAppService {
		return helperapi.ServiceTime
	}
	return 30 * time.Second
}
