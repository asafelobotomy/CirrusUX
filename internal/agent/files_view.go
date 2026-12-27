package agent

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/thumb"
)

// What the file manager shows without a download: parts of a film or a
// picture, thumbnails and folder sizes. They come many at a time and change
// nothing, so they aren't in the agent's log and don't send a new snapshot.
// Neither does asking how a password manager's sign-in is getting on.
var quietActions = map[string]bool{"passwords_progress": true, "files_part": true, "files_thumb": true, "files_sizes": true}

// maxPart is how long one of them may take. A part of a film is a few MB
// (the gateway asks for the next one), so this is a very slow connection.
const maxPart = 30 * time.Minute

// thumbSlots is how many pictures are opened at once: a big one takes over
// 100 MB of memory for a moment.
var thumbSlots = make(chan struct{}, 2)

// readHead reads the line before a file: its length, and the whole file's
// if this is a part.
func readHead(r *bufio.Reader) (size, whole int64, err error) {
	head, err := r.ReadString('\n')
	if err != nil {
		return 0, 0, err
	}
	a, b, part := strings.Cut(strings.TrimSpace(head), " ")
	if size, err = strconv.ParseInt(a, 10, 64); err != nil || !part {
		return size, size, err
	}
	whole, err = strconv.ParseInt(b, 10, 64)
	return size, whole, err
}

// copyThere has the helper copy or move something, and passes on how far
// it is. The gateway stops listening when the person stopped it; the
// helper's output is closed then, and it tidies up by itself.
func (a *Agent) copyThere(ctx context.Context, c command, cmd *exec.Cmd) error {
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Cancel, cmd.WaitDelay = out.Close, time.Minute
	if err := cmd.Start(); err != nil {
		return err
	}
	perr := a.postFile(ctx, c.ID, out, -1, 0)
	out.Close()
	// Only the helper knows how it went.
	if err := cmd.Wait(); err != nil {
		return cmp.Or(perr, err)
	}
	return nil
}

func thumbnail(r io.Reader, size, whole int64) (out []byte, err error) {
	// One bad file mustn't stop the agent.
	defer func() {
		if x := recover(); x != nil {
			err = errors.New("that picture is damaged")
		}
	}()
	if size != whole || size > thumb.MaxFile {
		return nil, errors.New("that picture is too big for a thumbnail")
	}
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return thumb.Make(raw)
}

// watched is when a player last kept the server awake.
var watched struct {
	sync.Mutex
	at time.Time
}

// stillWatching keeps the server awake while something plays. Each part of
// a film asks, so most of them have nothing to do.
func (a *Agent) stillWatching(ctx context.Context) {
	watched.Lock()
	recent := time.Since(watched.at) < 3*time.Minute
	if !recent {
		watched.at = time.Now()
	}
	watched.Unlock()
	if !recent {
		a.nudgeAwake(ctx)
	}
}
