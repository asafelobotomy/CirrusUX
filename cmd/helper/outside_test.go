package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cirrusux/internal/helperapi"
)

// The unit a command moves to keeps every protection the agent's unit has,
// other than the two it is there to open.
func TestOutsideKeepsTheAgentsProtection(t *testing.T) {
	b, err := os.ReadFile("../../deploy/server/cirrusux-agent.service")
	if err != nil {
		t.Fatal(err)
	}
	unit := string(b)
	var want []string
	for _, line := range strings.Split(unit, "\n") {
		k, _, _ := strings.Cut(line, "=")
		for _, p := range []string{"Protect", "Private", "Restrict", "Lock", "SystemCall", "NoNew", "Capability"} {
			// Restart and RestartSec don't match "Restrict".
			if strings.HasPrefix(k, p) && k != "ProtectSystem" && k != "ProtectHome" {
				want = append(want, line)
			}
		}
	}
	slices.Sort(want)
	got := slices.Sorted(slices.Values(keptProtection))
	if !slices.Equal(got, want) {
		t.Errorf("kept %v\nthe agent's unit has %v", got, want)
	}
	// These are what makes the separate units necessary. Loosening them is a
	// decision about the agent, not a way to make a helper command work.
	for _, line := range []string{"ProtectSystem=full", "ProtectHome=yes"} {
		if !strings.Contains(unit, "\n"+line+"\n") {
			t.Errorf("the agent's unit no longer has %s", line)
		}
	}
}

// Every command that changes accounts, keys or DNS runs outside, each with
// a rule for /etc and /usr.
func TestOutsideCommands(t *testing.T) {
	for sub, opens := range outside {
		if !slices.Contains(helperapi.Commands, sub) {
			t.Errorf("%s isn't a command the agent runs", sub)
		}
		if !slices.ContainsFunc(opens, func(p string) bool { return strings.HasPrefix(p, "ProtectSystem=") }) {
			t.Errorf("%s: %v leaves /usr writable", sub, opens)
		}
	}
	rules, _ := sudoersRules(t)
	for _, r := range rules {
		sub := strings.Fields(r)[1]
		if strings.HasPrefix(sub, "ssh-key-") || strings.HasPrefix(sub, "account-") {
			if _, ok := outside[sub]; !ok {
				t.Errorf("%s can't work inside the agent's sandbox", sub)
			}
		}
	}
}

func TestNeedsOutside(t *testing.T) {
	old := systemdDir
	t.Cleanup(func() { systemdDir = old })
	systemdDir = t.TempDir()
	if !needsOutside(helperapi.CmdAccessStatus) || needsOutside(helperapi.CmdFeatures) {
		t.Error("only the listed commands move to their own unit")
	}
	t.Setenv(outsideEnv, "1")
	if needsOutside(helperapi.CmdAccessStatus) {
		t.Error("the second run would start a third")
	}
	t.Setenv(outsideEnv, "")
	systemdDir = filepath.Join(systemdDir, "gone")
	if needsOutside(helperapi.CmdAccessStatus) {
		t.Error("without systemd there is nothing to start a unit with")
	}
}

func TestOutsideArgs(t *testing.T) {
	args := []string{helperapi.CmdSSHKeyAdd, "alice", "c3No"}
	got := outsideArgs("/usr/local/sbin/cirrusux-helper", "0123456789abcdef", args)
	// The command line comes last, after "--", exactly as it was checked.
	if tail := got[len(got)-5:]; !slices.Equal(tail, append([]string{"--", "/usr/local/sbin/cirrusux-helper"}, args...)) {
		t.Errorf("ends with %v", tail)
	}
	for _, want := range []string{"--wait", "--pipe", "--collect", "--setenv=CIRRUS_HELPER_OUTSIDE=1",
		"--property=ProtectSystem=full", "--property=PrivateTmp=yes", "--property=RuntimeMaxSec=30"} {
		if !slices.Contains(got, want) {
			t.Errorf("no %s in %v", want, got)
		}
	}
	// Not a job: reading the accounts mustn't keep a server awake.
	if slices.ContainsFunc(got, func(a string) bool { return strings.HasPrefix(a, "--unit=cirrusux-job-") }) {
		t.Error("the unit counts as a running job")
	}
}
