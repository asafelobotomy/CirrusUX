package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cirrusux/internal/helperapi"
)

// A container whose app has secrets may print one: some apps print the
// password they are started with. Its log isn't passed through here. The
// agent gets it from root's helper, with the secrets taken out
// (helperapi.CmdAppLogs), so its account never holds such a log as it is.

// secretsDir is where the helper keeps apps' secrets, a file for each app.
var secretsDir = helperapi.AppSecretsDir

// keptAnswer is the body of a refused log, which the agent knows.
const keptAnswer = "this app has secrets: its log comes from cirrusux-helper app-logs"

// kept reports whether the log of the container a path names must come from
// the helper. The path may name it by its id, so the engine is asked for
// its name first. Anything unclear counts as kept.
func (e *engine) kept(ctx context.Context, path string) (bool, error) {
	ref := strings.TrimSuffix(path[strings.Index(path, "/containers/"):], "/logs")
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker"+ref+"/json", nil)
	if err != nil {
		return true, err
	}
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", e.socket)
	}}}
	resp, err := client.Do(req)
	if err != nil {
		return true, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return false, nil // no such container: the engine says so itself
	}
	var c struct{ Name string }
	if resp.StatusCode != http.StatusOK {
		return true, fmt.Errorf("the engine answered %s", resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&c); err != nil || c.Name == "" {
		return true, fmt.Errorf("the engine didn't name the container: %v", err)
	}
	// An app's containers are called by its id, or its id, a dot and more.
	app, _, _ := strings.Cut(strings.TrimPrefix(c.Name, "/"), ".")
	_, err = os.Stat(filepath.Join(secretsDir, app+".json"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return true, err
}
