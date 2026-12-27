package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/regauth"
)

func TestRegistryCommand(t *testing.T) {
	for line, ok := range map[string]bool{"registry list": true, "registry add ghcr.io/me/app me": true, "registry add ghcr.io/me/app me token": false, "registry": false, "registry remove": false, "image-look ../x": false} {
		if validArgs(strings.Fields(line)) != ok {
			t.Errorf("%q: want %v", line, ok)
		}
	}
	s := &regauth.Store{File: filepath.Join(t.TempDir(), "registries.json")}
	if err := os.WriteFile(s.File, []byte(`[{"image":"ghcr.io/me","user":"me","token":"sealed:1:x:secret","added":"2026-12-01T10:00:00Z","problem":"refused by the registry"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := registryOp(s, []string{"list"}, nil, &out); err != nil || out.String() != "ghcr.io/me  as me, added 1 Dec 2026 (refused by the registry)\n" {
		t.Errorf("%q %v", out.String(), err)
	}
	if err := registryOp(s, []string{"remove", "ghcr.io/you"}, nil, &out); err == nil {
		t.Error("removed one that isn't there")
	}
	if err := registryOp(s, []string{"remove", "ghcr.io/me"}, nil, &out); err != nil {
		t.Error(err)
	}
	// Piped in, the token is one line.
	r, w, _ := os.Pipe()
	w.WriteString("s3cret\n")
	w.Close()
	if got, err := askToken(r); got != "s3cret" || err != nil {
		t.Errorf("%q %v", got, err)
	}
}
