package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The everyday commands. Each reads only the fields it shows, so the tool
// and the gateway needn't be of the same release.

type state struct {
	Now   time.Time `json:"now"`
	Power struct {
		State   string     `json:"state"`
		Since   *time.Time `json:"since"`
		WakeErr string     `json:"wakeError"`
		Notice  string     `json:"notice"`
	} `json:"power"`
	Snapshot *struct {
		Host       string      `json:"host"`
		TakenAt    time.Time   `json:"takenAt"`
		Containers []container `json:"containers"`
		Backups    backups     `json:"backups"`
		Disk       *struct {
			Total uint64 `json:"totalBytes"`
			Free  uint64 `json:"freeBytes"`
		} `json:"disk"`
		OSUpdates *struct {
			Packages []struct{} `json:"packages"`
			Reboot   bool       `json:"rebootRequired"`
		} `json:"osUpdates"`
		Errors  []string `json:"errors"`
		Apps    []app    `json:"apps"`
		Jobs    []job    `json:"jobs"`
		Install *struct {
			Current  string `json:"current"`
			Previous string `json:"previous"`
		} `json:"install"`
		Network *netInfo `json:"network"`
		NetEdit *netEdit `json:"netEdit"`
	} `json:"snapshot"`
}

type container struct {
	Name   string `json:"name"`
	Image  string `json:"image"`
	Tag    string `json:"tag"`
	State  string `json:"state"`
	Health string `json:"health"`
	Status string `json:"status"`
}

type backups struct {
	Files []struct {
		Name  string    `json:"name"`
		At    time.Time `json:"at"`
		Bytes uint64    `json:"bytes"`
	} `json:"files"`
	LastRun *struct {
		End     time.Time `json:"end"`
		OK      bool      `json:"ok"`
		Summary string    `json:"summary"`
	} `json:"lastRun"`
	NextRun *time.Time `json:"nextRun"`
}

func (c *client) state() (state, error) {
	var s state
	err := c.call(context.Background(), "GET", "/api/state", nil, &s)
	return s, err
}

var errNoReport = errors.New("the server hasn't reported yet")

// look asks for the state, for a command that shows part of it.
func (t *tool) look(args []string) (*client, state, error) {
	if len(args) != 0 {
		return nil, state{}, usagef("there is no %q here", args[0])
	}
	_, s, err := t.pick()
	if err != nil {
		return nil, state{}, err
	}
	c := newClient(s)
	v, err := c.state()
	return c, v, err
}

func status(t *tool, args []string) error {
	c, v, err := t.look(args)
	if err != nil {
		return err
	}
	if t.flags.on("json") {
		var raw any
		if err := c.call(context.Background(), "GET", "/api/state", nil, &raw); err != nil {
			return err
		}
		return t.printJSON(raw)
	}
	rows := [][]string{}
	add := func(what, says string) { rows = append(rows, []string{what, says}) }
	power := v.Power.State
	if v.Power.Since != nil {
		power += ", since " + ago(*v.Power.Since, v.Now)
	}
	add("Power", power)
	for _, note := range []string{v.Power.WakeErr, v.Power.Notice} {
		if note != "" {
			add("", note)
		}
	}
	s := v.Snapshot
	if s == nil {
		t.table([]string{"Server", ""}, rows)
		return errNoReport
	}
	running := 0
	var bad []string
	for _, x := range s.Containers {
		if x.State == "running" {
			running++
		}
		if x.State != "running" || x.Health == "unhealthy" {
			bad = append(bad, x.Name+" ("+x.Health+")")
		}
	}
	add("Apps", fmt.Sprintf("%d of %d running", running, len(s.Containers)))
	if len(bad) > 0 {
		add("", "look at "+strings.Join(bad, ", "))
	}
	if s.Disk != nil {
		add("Disk", size(s.Disk.Free)+" free of "+size(s.Disk.Total))
	}
	add("Backup", s.Backups.words(v.Now))
	if s.OSUpdates != nil {
		up := strconv.Itoa(len(s.OSUpdates.Packages)) + " updates waiting"
		if s.OSUpdates.Reboot {
			up += ", restart needed"
		}
		add("System", up)
	}
	for _, e := range s.Errors {
		add("Problem", e)
	}
	add("Reported", ago(s.TakenAt, v.Now))
	t.table([]string{"Server", s.Host}, rows)
	return nil
}

func (b backups) words(now time.Time) string {
	says := "none yet"
	if r := b.LastRun; r != nil {
		says = "last one worked, " + ago(r.End, now)
		if !r.OK {
			says = "last one FAILED, " + ago(r.End, now)
		}
	}
	if b.NextRun != nil {
		says += "; next " + ago(*b.NextRun, now)
	}
	return says
}

func apps(t *tool, args []string) error {
	if len(args) == 2 && slices.Contains([]string{"start", "stop", "restart"}, args[0]) {
		return t.simple("container_"+args[0], map[string]string{"name": args[1]})
	}
	if len(args) != 0 {
		return usagef("use it as: cirrusux apps [start|stop|restart NAME]")
	}
	_, v, err := t.look(nil)
	if err != nil {
		return err
	}
	if v.Snapshot == nil {
		return errNoReport
	}
	if t.flags.on("json") {
		return t.printJSON(v.Snapshot.Containers)
	}
	rows := [][]string{}
	for _, x := range v.Snapshot.Containers {
		rows = append(rows, []string{x.Name, x.Health, x.Tag, x.Status})
	}
	t.table([]string{"NAME", "STATE", "VERSION", "DETAIL"}, rows)
	return nil
}

func backup(t *tool, args []string) error {
	run := len(args) == 1 && args[0] == "run"
	if run {
		args = nil
	} else if t.flags.on("wait") {
		return usagef("--wait goes with cirrusux backup run")
	}
	c, v, err := t.look(args)
	if err != nil {
		return err
	}
	if run {
		if err := t.finish(t.act(c, "backup_run", nil)); err != nil {
			return err
		}
		if !t.flags.on("wait") {
			if !t.flags.on("json") {
				fmt.Fprintln(t.err, "cirrusux backup shows how it went. With --wait, this waits for it.")
			}
			return nil
		}
		return t.awaitBackup(c, v)
	}
	if v.Snapshot == nil {
		return errNoReport
	}
	b := v.Snapshot.Backups
	if t.flags.on("json") {
		return t.printJSON(b)
	}
	t.print("Backup: " + b.words(v.Now) + "\n")
	rows := [][]string{}
	for _, f := range b.Files {
		rows = append(rows, []string{f.Name, size(f.Bytes), ago(f.At, v.Now)})
	}
	t.table([]string{"FILE", "SIZE", "MADE"}, rows)
	return nil
}

// lookEvery is how long until waits between two looks. Tests shorten it.
var lookEvery = 5 * time.Second

const (
	// lookTries is how often in a row the panel may be out of reach: an
	// upgrade restarts it.
	lookTries  = 24
	wakeWait   = 5 * time.Minute
	backupWait = 6 * time.Hour
)

// until looks at the state until done says so or it takes too long.
func (c *client) until(limit time.Duration, done func(state) (bool, error)) error {
	missed := 0
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(lookEvery) {
		v, err := c.state()
		if err != nil {
			var e exitError
			if missed++; missed >= lookTries || errors.As(err, &e) {
				return err
			}
			continue
		}
		missed = 0
		if ok, err := done(v); ok || err != nil {
			return err
		}
	}
	return fmt.Errorf("it isn't finished after %s. It may still be going", limit)
}

// awaitBackup waits for the server to report a run it hadn't before.
func (t *tool) awaitBackup(c *client, before state) error {
	var last time.Time
	if s := before.Snapshot; s != nil && s.Backups.LastRun != nil {
		last = s.Backups.LastRun.End
	}
	fmt.Fprintln(t.err, "Waiting for it to finish…")
	return c.until(backupWait, func(v state) (bool, error) {
		if v.Snapshot == nil || v.Snapshot.Backups.LastRun == nil || !v.Snapshot.Backups.LastRun.End.After(last) {
			return false, nil
		}
		r := v.Snapshot.Backups.LastRun
		if !r.OK {
			return true, errors.New("the backup failed: " + r.Summary)
		}
		fmt.Fprintln(t.err, "The backup worked.")
		return true, nil
	})
}

func wake(t *tool, args []string) error {
	c, v, err := t.look(args)
	if err != nil {
		return err
	}
	if v.Power.State == "awake" {
		fmt.Fprintln(t.err, "It is awake already.")
		return nil
	}
	fmt.Fprintf(t.err, "Wake %s.\n", c.URL)
	if err := t.confirm(""); err != nil {
		return err
	}
	if err := c.call(context.Background(), "POST", "/api/wake", nil, nil); err != nil {
		return err
	}
	if !t.flags.on("wait") {
		fmt.Fprintln(t.err, "The wake is on its way. It takes about half a minute.")
		return nil
	}
	return c.until(wakeWait, func(v state) (bool, error) {
		if v.Power.WakeErr != "" {
			return true, errors.New(v.Power.WakeErr)
		}
		return v.Power.State == "awake", nil
	})
}

func sleepNow(t *tool, args []string) error {
	if len(args) != 0 {
		return usagef("use it as: cirrusux sleep")
	}
	return t.simple("sleep_now", nil)
}

func awake(t *tool, args []string) error {
	if len(args) != 1 {
		return usagef("use it as: cirrusux awake 30|120|forever|off")
	}
	if args[0] == "off" {
		return t.simple("allow_sleep", nil)
	}
	return t.simple("stay_awake", map[string]string{"minutes": args[0]})
}

func logs(t *tool, args []string) error {
	if len(args) != 1 {
		return usagef("use it as: cirrusux logs NAME [--lines N]")
	}
	source := args[0]
	if !strings.Contains(source, ":") {
		source = "container:" + source
	}
	m := map[string]string{"source": source}
	if t.flags.on("lines") {
		m["lines"] = t.flags["lines"]
	}
	return t.simple("logs", m)
}

func activity(t *tool, args []string) error {
	if len(args) != 0 {
		return usagef("use it as: cirrusux activity [--limit N]")
	}
	limit := 20
	if t.flags.on("limit") {
		n, err := strconv.Atoi(t.flags["limit"])
		if err != nil || n < 1 || n > 1000 {
			return usagef("--limit is 1 to 1000")
		}
		limit = n
	}
	_, s, err := t.pick()
	if err != nil {
		return err
	}
	var list []struct {
		At     time.Time `json:"at"`
		Who    string    `json:"who"`
		What   string    `json:"what"`
		Result string    `json:"result,omitempty"`
		Undo   string    `json:"undo,omitempty"`
	}
	if err := newClient(s).call(context.Background(), "GET", "/api/changelog?limit="+strconv.Itoa(limit), nil, &list); err != nil {
		return err
	}
	if t.flags.on("json") {
		return t.printJSON(list)
	}
	rows := [][]string{}
	for _, e := range list {
		what := e.What
		if e.Result != "" {
			what += ": " + e.Result
		}
		rows = append(rows, []string{e.At.Local().Format("2 Jan 15:04"), what})
	}
	t.table([]string{"WHEN", "WHAT"}, rows)
	return nil
}
