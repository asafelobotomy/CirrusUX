package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/snapshot"
)

// Logs for the panel's Logs page: a container's recent
// output through the Docker filter, or a CirrusUX unit's journal through the
// helper. Never followed: each request is one recent window.

func (a *Agent) logs(ctx context.Context, source, lines string) ([]string, error) {
	n, err := strconv.Atoi(lines)
	if err != nil || n < 1 || n > 1000 {
		n = 200
	}
	kind, name, _ := strings.Cut(source, ":")
	switch kind {
	case "container":
		cs, err := a.collector.containers(ctx, false)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(cs, func(x snapshot.Container) bool { return x.Name == name }) {
			return nil, fmt.Errorf("no container named %q", name)
		}
		lines, err := a.collector.containerLogs(ctx, name, n)
		// Every container's, not only an installed app's: one that is being
		// installed prints its password before there is a record of it.
		if err != nil || len(a.collector.Helper) == 0 {
			return lines, err
		}
		return a.collector.maskSecrets(ctx, name, lines)
	case "unit":
		if !helperapi.UnitRe.MatchString(name) {
			return nil, fmt.Errorf("not a CirrusUX unit: %q", name)
		}
		var l helperapi.Lines
		if err := a.collector.helper(ctx, helperapi.CmdJournal, &l, name); err != nil {
			return nil, err
		}
		if len(l.Lines) > n {
			l.Lines = l.Lines[len(l.Lines)-n:]
		}
		return plainLines(cutLines(l.Lines, logBytes)), nil
	}
	return nil, fmt.Errorf("unknown log source %q", source)
}

// maskSecrets has the helper take an app's secrets out of its log: some
// apps print the password they are started with. Without it, no log.
func (c *Collector) maskSecrets(ctx context.Context, name string, lines []string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, helperTimeout(helperapi.CmdVaultMask))
	defer cancel()
	cmd := exec.CommandContext(ctx, c.Helper[0], append(slices.Clone(c.Helper[1:]), helperapi.CmdVaultMask, name)...)
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n"))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("the app's passwords couldn't be taken out of its log, so it isn't shown: %w", helperSaid(err, stderr.String(), helperapi.CmdVaultMask))
	}
	return strings.Split(string(out), "\n"), nil
}

func (c *Collector) containerLogs(ctx context.Context, name string, n int) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	q := url.Values{"stdout": {"1"}, "stderr": {"1"}, "timestamps": {"1"}, "tail": {strconv.Itoa(n)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker/containers/"+url.PathEscape(name)+"/logs?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.docker().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("logs: %s", resp.Status)
	}
	// Not all of it fits in an answer: the oldest lines go.
	out := tail{max: logBytes}
	if err := demux(&out, resp.Body); err != nil {
		return nil, err
	}
	return plainLines(out.lines()), nil
}

// ansiRe matches the escape sequences programs colour their output with,
// and the other ones a terminal would act on.
var ansiRe = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[@-Z\\^_]`)

// plainLines takes the colour codes out of log lines: the panel shows text.
func plainLines(lines []string) []string {
	for i, l := range lines {
		if strings.ContainsRune(l, 0x1b) {
			l = ansiRe.ReplaceAllString(l, "")
		}
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}

// logBytes is how much of a log an answer holds.
const logBytes = 200 << 10

// tail keeps the end of what is written to it.
type tail struct {
	b   []byte
	max int
	cut bool // something was dropped from the start
}

func (t *tail) Write(p []byte) (int, error) {
	n := len(p)
	if len(p) > t.max {
		p, t.cut = p[len(p)-t.max:], true
	}
	t.b = append(t.b, p...)
	if over := len(t.b) - t.max; over > 0 {
		t.b, t.cut = append(t.b[:0], t.b[over:]...), true
	}
	return n, nil
}

// lines are the whole lines it kept.
func (t *tail) lines() []string {
	b := t.b
	if t.cut {
		if i := bytes.IndexByte(b, '\n'); i >= 0 && i < len(b)-1 {
			b = b[i+1:]
		}
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return []string{}
	}
	return lines
}

// cutLines drops the oldest lines beyond max bytes.
func cutLines(lines []string, max int) []string {
	size := 0
	for i := len(lines) - 1; i >= 0; i-- {
		if size += len(lines[i]) + 1; size > max {
			return lines[i+1:]
		}
	}
	return lines
}

// demux undoes Docker's log framing (an 8-byte header per chunk: stream,
// three zeros, big-endian length). A container with a TTY sends plain text.
func demux(w io.Writer, r io.Reader) error {
	in := bufio.NewReader(r)
	if h, err := in.Peek(8); err != nil || h[0] > 2 || h[1] != 0 || h[2] != 0 || h[3] != 0 {
		_, err := io.Copy(w, in)
		return err
	}
	h := make([]byte, 8)
	for {
		if _, err := io.ReadFull(in, h); err == io.EOF || err == io.ErrUnexpectedEOF {
			return nil
		} else if err != nil {
			return err
		}
		if _, err := io.CopyN(w, in, int64(binary.BigEndian.Uint32(h[4:]))); err == io.EOF {
			return nil // it stopped part-way: what came is shown
		} else if err != nil {
			return err
		}
	}
}
