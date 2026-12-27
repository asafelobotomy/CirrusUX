package gateway

import (
	"cmp"
	"context"
	"log/slog"
	"time"

	"cirrusux/internal/fsutil"
)

// Every action that changes something ends up in Activity, also when its
// answer is late or never comes, or the gateway restarts half-way. For that
// the unfinished ones are kept in a small file. Nothing is run again from it.

// How a command ended when it didn't say so itself, as Activity shows it.
const (
	endNoAnswer    = "no answer"
	endInterrupted = "interrupted"
)

const queueSweep = 30 * time.Second

// keptCommand is an unfinished command in the file. Its arguments aren't
// needed once it can't be run again, except where its answer is acted on
// (agentResults). A key typed for it is never kept.
type keptCommand struct {
	ID      string            `json:"id"`
	Action  string            `json:"action"`
	Args    map[string]string `json:"args,omitempty"`
	Label   string            `json:"label"`
	Who     string            `json:"who"`
	Created time.Time         `json:"created"`
	Sent    time.Time         `json:"sent"`
	State   string            `json:"state"`
	Error   string            `json:"error,omitempty"`
	Undo    *ActionReq        `json:"undo,omitempty"`
	Local   bool              `json:"local,omitempty"`
}

// save writes the unfinished commands down. The caller holds q.mu, so the
// file is right before the agent is handed anything.
func (q *Queue) save() {
	if q.path == "" {
		return
	}
	list := []keptCommand{}
	for _, c := range q.cmds {
		if c.ReadOnly || c.finished() {
			continue
		}
		k := keptCommand{ID: c.ID, Action: c.Action, Label: c.Label, Who: c.Who, Created: c.Created, Sent: c.sent,
			State: c.State, Error: c.Error, Undo: c.Undo, Local: c.local}
		if c.Action == "build_run" || c.Action == "container_stop" {
			k.Args = c.Args
		}
		list = append(list, k)
	}
	if err := fsutil.WriteJSON(q.path, list, 0o600); err != nil {
		slog.Error("unfinished actions weren't saved", "err", err)
	}
}

// open reads what the last gateway left unfinished. What the server was
// never handed won't run, and the gateway's own work ended with it: both go
// to lapsed. The server may still answer for the rest.
func (q *Queue) open(path string, lapsed func(Command)) {
	q.mu.Lock()
	q.path, q.lapsed = path, lapsed
	var list []keptCommand
	_ = readFileJSON(path, &list) // none yet
	now := time.Now()
	for _, k := range list {
		c := &Command{ID: k.ID, ActionReq: ActionReq{Action: k.Action, Args: k.Args}, Label: k.Label, Who: k.Who,
			Created: k.Created, State: k.State, Error: k.Error, Undo: k.Undo, sent: k.Sent}
		switch {
		case k.State == "pending":
			c.State, c.Error = "failed", "the gateway restarted before the server picked it up, so it didn't run"
			q.gone = append(q.gone, *c)
		case k.Local:
			c.State, c.end = "failed", endInterrupted
			c.Error = "the gateway restarted before it ended, so it may be half done"
			q.gone = append(q.gone, *c)
		case k.State == "sent":
			c.sent = now // it couldn't answer while the gateway was away
		default:
			c.late, c.end = true, endNoAnswer
		}
		q.cmds = append(q.cmds, c)
	}
	if len(list) > 0 {
		q.save()
	}
	q.unlock()
}

// unlock lets go of the queue, then passes on what was given up on.
func (q *Queue) unlock() {
	gone, tell := q.gone, q.lapsed
	q.gone = nil
	q.mu.Unlock()
	if tell != nil {
		for _, c := range gone {
			tell(c)
		}
	}
}

// expire gives up on commands that took too long. An answer that comes
// after all still counts, for a while. The caller holds q.mu.
// answerTime is how long the agent may take to say how a command went.
func (c *Command) answerTime() time.Duration {
	if c.Action == "container_stop" || c.Action == "container_restart" {
		return stopMax
	}
	return sentMax
}

func (q *Queue) expire(now time.Time) {
	changed := false
	for _, c := range q.cmds {
		switch {
		case c.State == "pending" && now.Sub(c.Created) > pendingMax:
			c.secret = ""
			c.State, c.Error = "failed", "the server didn't pick it up (asleep, or the agent isn't running)"
		case c.State == "sent" && !c.local && now.Sub(c.sent) > c.answerTime():
			c.State, c.Error = "failed", "the server took it but didn't report back"
			c.late, c.end = true, endNoAnswer
		case c.late && now.Sub(c.sent) > lateMax:
			c.late, changed = false, true
			continue
		default:
			continue
		}
		changed = true
		if !c.ReadOnly {
			q.gone = append(q.gone, *c)
		}
	}
	if changed {
		q.save()
	}
}

// RunQueue notices commands that nobody answered for, also when nobody is
// looking, and adds up refused sign-ins.
func (s *Server) RunQueue(ctx context.Context) {
	tick := time.NewTicker(queueSweep)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.queue.mu.Lock()
			s.queue.expire(time.Now())
			s.queue.unlock()
			s.countRefused(time.Now())
		}
	}
}

// recordCommand writes a command that ended, or was given up on, to the
// audit log.
func (s *Server) recordCommand(c Command) {
	if c.ReadOnly {
		return
	}
	e := AuditEntry{ID: c.ID, Who: c.Who, What: c.Label, Area: areaOf(c.Action), UndoAction: c.Undo}
	if c.Undo != nil {
		e.Undo = s.label(actionSpecs[c.Undo.Action], c.Undo.Args)
	}
	if c.end == endNoAnswer && c.State == "done" {
		e.Result = cameLate
	}
	if c.State == "done" && startsJob[c.Action] {
		e.Job = c.Action
	}
	if c.State == "failed" {
		e.What += " (" + cmp.Or(c.end, "failed") + ")"
		e.Result = c.Error
		e.Undo, e.UndoAction = "", nil
	}
	s.record(e)
}
