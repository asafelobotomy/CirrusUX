package gateway

import (
	"bytes"
	"context"
	"sync"
)

const (
	// termKeep is how much of a session's newest output is kept, for a page
	// that reloads or comes back to it.
	termKeep = 512 << 10
	// termUnread is how far the program may run ahead of an open page
	// before it waits. Below termKeep, so an open page misses nothing.
	termUnread = 256 << 10
)

// termBuffer is a session's output: the newest part of it, and one reader
// at most. Places in it count bytes since the session began, so a reader
// that lost its connection can say where to carry on.
type termBuffer struct {
	mu      sync.Mutex
	b       []byte
	end     int64 // the place just after b
	closed  bool
	changed chan struct{} // closed and replaced at every change
	reader  *termReader
}

// termReader is one page reading along. view names the page.
type termReader struct {
	view string
	pos  int64
}

func newTermBuffer() *termBuffer { return &termBuffer{changed: make(chan struct{})} }

// wake tells everyone waiting to look again; mu is held.
func (t *termBuffer) wake() {
	close(t.changed)
	t.changed = make(chan struct{})
}

// write adds output. While a page reads along it waits for it to keep up;
// with no page open the oldest output makes room, so the program goes on.
func (t *termBuffer) write(p []byte, done <-chan struct{}) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	t.end += int64(len(p))
	if over := len(t.b) - termKeep; over > 0 {
		t.b = append(t.b[:0], t.b[over:]...)
	}
	t.wake()
	for t.reader != nil && t.end-t.reader.pos > termUnread {
		ch := t.changed
		t.mu.Unlock()
		select {
		case <-ch:
		case <-done:
			t.mu.Lock()
			return
		}
		t.mu.Lock()
	}
}

func (t *termBuffer) close() {
	t.mu.Lock()
	t.closed = true
	t.wake()
	t.mu.Unlock()
}

// attach starts reading at a place, or at the first whole line kept when
// that is gone. The same page always replaces its own older reader;
// another page's is replaced only with take, and otherwise attach says no.
// It returns where reading starts and the newest place.
func (t *termBuffer) attach(view string, from int64, take bool) (r *termReader, start, end int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.reader != nil && t.reader.view != view && !take {
		return nil, 0, 0
	}
	first := t.end - int64(len(t.b))
	if from < 0 || from > t.end {
		from = 0
	}
	if from < first {
		from = first
		// Not from the middle of a line or of a color code.
		if i := bytes.IndexByte(t.b, '\n'); first > 0 && i >= 0 {
			from += int64(i) + 1
		}
	}
	t.reader = &termReader{view: view, pos: from}
	t.wake()
	return t.reader, from, t.end
}

func (t *termBuffer) detach(r *termReader) {
	t.mu.Lock()
	if t.reader == r {
		t.reader = nil
		t.wake()
	}
	t.mu.Unlock()
}

// open says whether a page is reading along.
func (t *termBuffer) open() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.reader != nil
}

// next waits for output the reader hasn't had. It is nil when the session
// has ended, another reader took over or ctx is done.
func (t *termBuffer) next(ctx context.Context, r *termReader) []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	for {
		if t.reader != r || ctx.Err() != nil {
			return nil
		}
		if r.pos < t.end {
			// A copy: write moves b about.
			p := bytes.Clone(t.b[int64(len(t.b))-(t.end-r.pos):])
			r.pos = t.end
			t.wake()
			return p
		}
		if t.closed {
			return nil
		}
		ch := t.changed
		t.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
		}
		t.mu.Lock()
	}
}
