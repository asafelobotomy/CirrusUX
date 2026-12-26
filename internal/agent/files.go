package agent

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/files"
	"cirrusux/internal/helperapi"
)

// The file manager (docs/FILES.md). Paths are free text, so a request goes
// to the root helper in a file and only its job ID on the command line; the
// helper decides what may happen. Downloads and uploads stream straight
// through, from the helper to the gateway or back, over the agent's own
// outbound connection: nothing is kept on the way.

// maxTransfer is how long one upload or download may take.
const maxTransfer = 6 * time.Hour

var fileClient = &http.Client{
	Transport:     &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, ResponseHeaderTimeout: maxTransfer},
	CheckRedirect: noRedirects,
}

var fileOps = map[string]string{
	"files_places": files.OpPlaces, "files_list": files.OpList, "files_folder": files.OpFolder, "files_move": files.OpMove,
	"files_permit": files.OpPermit, "files_delete": files.OpDelete, "files_restore": files.OpRestore, "files_purge": files.OpPurge,
	"files_copy": files.OpCopy, "files_get": files.OpGet, "files_put": files.OpPut, "files_part": files.OpPart, "files_thumb": files.OpPart, "files_sizes": files.OpSizes,
}

func fileRequest(c command) files.Request {
	num := func(k string) int64 { n, _ := strconv.ParseInt(c.Args[k], 10, 64); return n }
	return files.Request{Job: c.ID, Op: fileOps[c.Action], Path: c.Args["file"], To: c.Args["to"], Match: c.Args["match"],
		Was: c.Args["was"], Mode: c.Args["mode"], Trash: c.Args["trash"], Confirm: c.Args["confirm"],
		By: c.Args["by"], Move: c.Args["move"] == "1", Size: num("size"), From: num("from"), Length: num("length")}
}

// leaveFileRequest writes the request where the helper reads it, and
// returns what removes it if the helper never did.
func leaveFileRequest(c command) (func(), error) {
	if !helperapi.JobRe.MatchString(c.ID) {
		return nil, fmt.Errorf("bad job %q", c.ID)
	}
	raw, err := json.Marshal(fileRequest(c))
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(requestsDir, 0o700); err != nil {
		return nil, err
	}
	p := filepath.Join(requestsDir, c.ID+".json")
	return func() { os.Remove(p) }, writeFileAtomic(p, func(w io.Writer) error { _, err := w.Write(raw); return err })
}

func (a *Agent) fileAction(ctx context.Context, c command, helper func(string, ...string) ([]string, error)) ([]string, error) {
	if c.Action == "files_get" || c.Action == "files_put" || c.Action == "files_copy" || quietActions[c.Action] {
		if !helperapi.JobRe.MatchString(c.ID) {
			return nil, fmt.Errorf("bad job %q", c.ID)
		}
		go a.transferFile(context.WithoutCancel(ctx), c)
		return []string{"started"}, nil
	}
	done, err := leaveFileRequest(c)
	if err != nil {
		return nil, err
	}
	defer done()
	return helper(helperapi.CmdFilesDo, c.ID)
}

// transferFile moves one file between the helper and the gateway, and tells
// the gateway how it went.
func (a *Agent) transferFile(ctx context.Context, c command) {
	limit := maxTransfer
	if quietActions[c.Action] {
		limit = maxPart
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if c.Action == "files_part" {
		a.stillWatching(ctx)
	}
	// A long transfer mustn't have the server fall asleep under it.
	go func() {
		if quietActions[c.Action] {
			return
		}
		t := time.NewTicker(5 * time.Minute)
		defer t.Stop()
		for {
			a.nudgeAwake(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	err := a.moveFile(ctx, c)
	said := ""
	if err != nil {
		said = err.Error()
		level := slog.LevelWarn
		if quietActions[c.Action] {
			level = slog.LevelDebug // a player that skips ahead ends each part this way
		}
		slog.Log(ctx, level, "file transfer", "action", c.Action, "err", err)
	}
	form := strings.NewReader(url.Values{"error": {said}}.Encode())
	req, rerr := http.NewRequestWithContext(ctx, http.MethodPost, a.endpoint("files/"+c.ID+"/done"), form)
	if rerr != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.Token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if resp, err := a.client.Do(req); err == nil {
		resp.Body.Close()
	} else {
		slog.Warn("file transfer: telling the gateway", "err", err)
	}
}

func (a *Agent) moveFile(ctx context.Context, c command) error {
	done, err := leaveFileRequest(c)
	if err != nil {
		return err
	}
	defer done()
	sub := helperapi.CmdFilesGet
	if c.Action == "files_put" {
		sub = helperapi.CmdFilesPut
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	h := a.collector.Helper
	if len(h) == 0 {
		return errors.New("no helper configured")
	}
	cmd := exec.CommandContext(ctx, h[0], append(append([]string{}, h[1:]...), sub, c.ID)...)
	cmd.WaitDelay = 10 * time.Second
	var stderr strings.Builder
	cmd.Stderr = &stderr
	switch {
	case c.Action == "files_copy":
		err = a.copyThere(ctx, c, cmd)
	case sub == helperapi.CmdFilesGet:
		err = a.sendFromHelper(ctx, c, cmd)
	default:
		err = a.fetchToHelper(ctx, c.ID, cmd)
	}
	if said := strings.TrimSpace(stderr.String()); said != "" && err != nil {
		// The helper's own words say more than "exit status 1".
		return errors.New(strings.TrimPrefix(strings.TrimPrefix(said, "cirrusux-helper: "), sub+": "))
	}
	return err
}

func (a *Agent) sendFromHelper(ctx context.Context, c command, cmd *exec.Cmd) error {
	if c.Action == "files_thumb" {
		select {
		case thumbSlots <- struct{}{}:
			defer func() { <-thumbSlots }()
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	r := bufio.NewReaderSize(out, 256<<10)
	size, whole, err := readHead(r)
	if err != nil {
		_, _ = io.Copy(io.Discard, r)
		if err := cmd.Wait(); err != nil {
			return err
		}
		return errors.New("the helper sent no file")
	}
	body := io.LimitReader(r, size)
	if c.Action == "files_thumb" {
		var b []byte
		if b, err = thumbnail(body, size, whole); err == nil {
			body, size, whole = bytes.NewReader(b), int64(len(b)), int64(len(b))
		}
	}
	if err == nil {
		err = a.postFile(ctx, c.ID, body, size, whole)
	}
	// The gateway answers early when the browser went away. The helper is
	// still writing then, and the agent may not stop root's process, so its
	// output is closed, which ends it. A file that came up short has failed
	// already, so how the helper ended says nothing more.
	out.Close()
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	return err
}

// postFile gives the gateway a file, or whole's part of size bytes.
func (a *Agent) postFile(ctx context.Context, id string, body io.Reader, size, whole int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.endpoint("files/"+id), io.NopCloser(body))
	if err != nil {
		return err
	}
	req.ContentLength = size
	if size == 0 {
		req.Body = http.NoBody
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.Token)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set(files.WholeHeader, strconv.FormatInt(whole, 10))
	resp, err := fileClient.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("gateway: %s", resp.Status)
	}
	return nil
}

func (a *Agent) fetchToHelper(ctx context.Context, id string, cmd *exec.Cmd) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.endpoint("files/"+id), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.Token)
	resp, err := fileClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("gateway: %s", resp.Status)
	}
	cmd.Stdin = resp.Body
	return cmd.Run()
}
