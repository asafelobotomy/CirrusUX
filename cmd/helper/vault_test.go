package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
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
	logs := argChecks[helperapi.CmdAppLogs]
	if !logs([]string{"picard.web", "200"}) || logs([]string{"a/b", "200"}) || logs([]string{"picard", "--follow"}) || logs([]string{"picard", "9999999"}) || logs([]string{"picard"}) {
		t.Error("app-logs takes a container's name and a number of lines")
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

// The helper reads the log of an app with secrets itself, by a fixed
// command, and says nothing of what the tool printed when it fails.
func TestAppLogsCommand(t *testing.T) {
	old := logsTool
	t.Cleanup(func() { logsTool = old })
	var ran []string
	logsTool = func(_ context.Context, tool string, args ...string) ([]byte, error) {
		ran = append([]string{tool}, args...)
		return []byte("password is hunter22hunter22"), errors.New("exit status 1")
	}
	_, err := appLogs(conf{ContainerRuntime: "podman"}, "picard", "200")
	if err == nil || strings.Contains(err.Error(), "hunter22") {
		t.Errorf("error: %v", err)
	}
	if got := strings.Join(ran, " "); got != "podman logs --timestamps --tail 200 picard" {
		t.Errorf("ran %q", got)
	}
}
