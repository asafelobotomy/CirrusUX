package gateway

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"sync"
	"time"
)

const (
	pollWait    = 25 * time.Second
	pendingMax  = 2 * time.Minute  // agent never asked: server asleep or agent down
	sentMax     = 4 * time.Minute  // agent took it but didn't report (egress report: up to 3 min)
	stopMax     = 12 * time.Minute // an app may take 10 to stop (catalogue.MaxStopSeconds)
	lateMax     = time.Hour        // how long a late answer is still taken
	keepHistory = 50
)

// Command is an action on its way to the agent.
type Command struct {
	ID string `json:"id"`
	ActionReq
	Label    string     `json:"label"`
	Who      string     `json:"who"`
	Created  time.Time  `json:"created"`
	State    string     `json:"state"` // pending, sent, done, failed
	Output   []string   `json:"output,omitempty"`
	Error    string     `json:"error,omitempty"`
	Undo     *ActionReq `json:"undo,omitempty"`
	ReadOnly bool       `json:"-"`
	// private: its answer is a password, for whoever waits for it and
	// nobody else (vault.go).
	private bool
	sent    time.Time
	// local commands run on the gateway itself (Git hosting); the agent
	// never sees them.
	local bool
	// late: given up on after it was sent, but an answer still counts.
	late bool
	// end is how it was given up on (queue_keep.go), empty if it never was.
	end string
}

// finished says that nothing more can come of it.
func (c *Command) finished() bool {
	return !c.late && (c.State == "done" || c.State == "failed")
}

// Queue holds commands in memory, and the unfinished ones in a file as well
// (queue_keep.go). After a gateway restart, pending ones have failed and sent
// ones may still answer; nothing runs twice.
type Queue struct {
	mu     sync.Mutex
	cmds   []*Command
	notify chan struct{}
	path   string // empty: no file
	// gone are commands just given up on, for lapsed to hear of once the
	// queue is let go.
	gone   []Command
	lapsed func(Command)
}

func NewQueue() *Queue { return &Queue{notify: make(chan struct{}, 1)} }

func (q *Queue) Add(c *Command) { q.add(c, "pending", false) }

// AddLocal adds a command the gateway runs itself: it starts as sent, so
// the agent's poll never hands it out.
func (q *Queue) AddLocal(c *Command) { q.add(c, "sent", true) }

func (q *Queue) add(c *Command, state string, local bool) {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	now := time.Now()
	c.ID, c.State, c.Created = hex.EncodeToString(b), state, now
	if local {
		c.sent, c.local = now, true
	}
	q.mu.Lock()
	q.cmds = append(q.cmds, c)
	q.expire(now)
	q.trim()
	if !c.ReadOnly {
		q.save()
	}
	q.unlock()
	if !local {
		select {
		case q.notify <- struct{}{}:
		default:
		}
	}
}

// trim drops the oldest finished commands beyond keepHistory. Pending and
// running ones stay, however many there are: their result would have
// nowhere to go.
func (q *Queue) trim() {
	for i := 0; len(q.cmds) > keepHistory && i < len(q.cmds); {
		if q.cmds[i].finished() {
			q.cmds = append(q.cmds[:i], q.cmds[i+1:]...)
		} else {
			i++
		}
	}
}

// CompleteLocal records a local command's result, with its undo.
func (q *Queue) CompleteLocal(id string, ok bool, output []string, errMsg string, undo *ActionReq) (Command, bool) {
	return q.finish(id, true, ok, output, errMsg, undo)
}

// Drop forgets a command and its answer.
func (q *Queue) Drop(id string) {
	q.mu.Lock()
	defer q.unlock()
	q.cmds = slices.DeleteFunc(q.cmds, func(c *Command) bool { return c.ID == id })
}

func (q *Queue) Get(id string) (Command, bool) {
	q.mu.Lock()
	defer q.unlock()
	q.expire(time.Now())
	for _, c := range q.cmds {
		if c.ID == id {
			return *c, true
		}
	}
	return Command{}, false
}

// Next waits up to pollWait for a pending command and marks it sent.
func (q *Queue) Next(ctx context.Context) *Command {
	timer := time.NewTimer(pollWait)
	defer timer.Stop()
	for {
		q.mu.Lock()
		q.expire(time.Now())
		for _, c := range q.cmds {
			if c.State == "pending" {
				c.State, c.sent = "sent", time.Now()
				cc := *c
				c.secret = "" // the agent has it now
				if !c.ReadOnly {
					q.save()
				}
				q.unlock()
				return &cc
			}
		}
		q.unlock()
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
			return nil
		case <-q.notify:
		}
	}
}

// Complete records the agent's result. It returns the finished command, or
// false if it was unknown, had already ended, or was given up on too long ago.
func (q *Queue) Complete(id string, ok bool, output []string, errMsg string) (Command, bool) {
	return q.finish(id, false, ok, output, errMsg, nil)
}

func (q *Queue) finish(id string, local, ok bool, output []string, errMsg string, undo *ActionReq) (Command, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, c := range q.cmds {
		if c.ID == id && (c.State == "sent" || c.late) && c.local == local {
			c.Output, c.Error = output, errMsg
			if undo != nil {
				c.Undo = undo
			}
			c.State = "done"
			if !ok {
				c.State = "failed"
			}
			cc := *c
			if c.late {
				c.late = false
				if !ok {
					cc.end = "" // it has its own reason now
				}
			}
			if !c.ReadOnly {
				q.save()
			}
			return cc, true
		}
	}
	return Command{}, false
}
