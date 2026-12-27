package passwords

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"cirrusux/internal/fsutil"
)

const (
	toolFile = "pass-cli"
	// versionsURL lists Proton's current release and its checksums, as its
	// own installer reads it.
	versionsURL = "https://proton.me/download/pass-cli/versions.json"
	toolURLs    = "https://proton.me/download/pass-cli/"
	maxTool     = 300 << 20
)

// Get fetches an address, up to max bytes.
type Get func(ctx context.Context, url string, max int64) ([]byte, error)

// Tool is where Proton's tool is once it is installed.
func (st Store) Tool() string { return filepath.Join(st.ToolDir, toolFile) }

var toolArch = map[string]string{"amd64": "x86_64", "arm64": "aarch64"}

var sumRe = regexp.MustCompile(`^[0-9a-f]{64}$`)

// installTool fetches Proton's tool, unless it is here. Only a file with
// the checksum Proton lists is kept. Only root can write it.
func (st Store) installTool(ctx context.Context, get Get) error {
	if fi, err := os.Stat(st.Tool()); err == nil && fi.Mode().IsRegular() && fi.Size() > 0 {
		return nil
	}
	return st.fetchTool(ctx, get)
}

// fetchTool fetches it also if it is here: Proton's current one.
func (st Store) fetchTool(ctx context.Context, get Get) error {
	arch := toolArch[runtime.GOARCH]
	if arch == "" {
		return errors.New("Proton has no tool for this kind of processor")
	}
	raw, err := get(ctx, versionsURL, 1<<20)
	if err != nil {
		return fmt.Errorf("asking Proton for its tool: %v", err)
	}
	var list struct {
		Versions struct {
			URLs map[string]map[string]struct{ URL, Hash string }
		} `json:"passCliVersions"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return errors.New("Proton's list of versions can't be read")
	}
	at := list.Versions.URLs["linux"][arch]
	if !strings.HasPrefix(at.URL, toolURLs) || !sumRe.MatchString(at.Hash) {
		return errors.New("Proton's list of versions has no tool for this server")
	}
	tool, err := get(ctx, at.URL, maxTool)
	if err != nil {
		return fmt.Errorf("fetching Proton's tool: %v", err)
	}
	if sum := sha256.Sum256(tool); hex.EncodeToString(sum[:]) != at.Hash {
		return errors.New("Proton's tool didn't arrive as Proton lists it, so it wasn't kept")
	}
	if err := os.MkdirAll(st.ToolDir, 0o755); err != nil {
		return err
	}
	// The unit's umask closes a new folder to the account that runs the tool.
	if err := os.Chmod(st.ToolDir, 0o755); err != nil {
		return err
	}
	return fsutil.WriteFile(st.Tool(), tool, 0o755)
}

// HTTPGet is the real Get: https only, also after a redirect.
func HTTPGet(ctx context.Context, url string, max int64) ([]byte, error) {
	c := http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 5 {
			return errors.New("redirected to somewhere else")
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the answer was %s", res.Status)
	}
	var b bytes.Buffer
	if n, err := io.Copy(&b, io.LimitReader(res.Body, max+1)); err != nil {
		return nil, err
	} else if n > max {
		return nil, errors.New("the answer is too big")
	}
	return b.Bytes(), nil
}
