package main

import (
	"os"
	"path/filepath"
	"testing"

	"cirrusux/internal/helperapi"
)

// A password is asked for by an app's id and nothing else, and a log is
// masked as soon as the app has secrets, before it is recorded as installed.
func TestVaultArguments(t *testing.T) {
	for arg, ok := range map[string]bool{"picard": true, "Picard": false, "picard.web": false, "../picard": false, "": false} {
		if got := argChecks[helperapi.CmdVaultShow]([]string{arg}); got != ok {
			t.Errorf("vault-show %q: %v", arg, got)
		}
	}
	if !argChecks[helperapi.CmdVaultMask]([]string{"picard.web"}) || argChecks[helperapi.CmdVaultMask]([]string{"a/b"}) {
		t.Error("vault-mask takes a container's name")
	}

	old := appSecretsDir
	appSecretsDir = t.TempDir()
	t.Cleanup(func() { appSecretsDir = old })
	if hasSecrets("picard") || hasSecrets("picard.web") {
		t.Error("secrets where there are none")
	}
	if err := os.WriteFile(filepath.Join(appSecretsDir, "picard.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !hasSecrets("picard") || !hasSecrets("picard.web") || hasSecrets("kavita") {
		t.Error("an app's secrets weren't found by its containers' names")
	}
}

// Settings are listed by name, and it shows when one isn't locked.
func TestVaultSettings(t *testing.T) {
	f := filepath.Join(t.TempDir(), "agent.env")
	if err := os.WriteFile(f, []byte("CIRRUS_AGENT_TOKEN=plainTokenValue123\nCIRRUS_GATEWAY_URL=http://127.0.0.1:8080\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	list, err := vaultSettings(f)
	if err != nil || len(list) != 1 || list[0].Name != "CIRRUS_AGENT_TOKEN" || !list[0].Open || list[0].For != "agent.env" {
		t.Errorf("%+v %v", list, err)
	}
	if list, err := vaultSettings(f + ".none"); err != nil || len(list) != 0 {
		t.Errorf("no file: %+v %v", list, err)
	}
}
