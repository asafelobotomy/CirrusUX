package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"
)

// Taking an action: the gateway says what it would do, the person says
// yes, and the tool waits for how it went.

type request struct {
	Action string            `json:"action"`
	Args   map[string]string `json:"args,omitempty"`
}

type actionInfo struct {
	Action   string `json:"action"`
	About    string `json:"about"`
	Args     string `json:"args"`
	ReadOnly bool   `json:"readOnly"`
	Undo     bool   `json:"undo"`
	Final    bool   `json:"final"`
}

type outcome struct {
	ID     string   `json:"id"`
	Label  string   `json:"label"`
	State  string   `json:"state"`
	Output []string `json:"output,omitempty"`
	Error  string   `json:"error,omitempty"`
	Undo   *request `json:"undo,omitempty"`
}

func (t *tool) canAsk() bool { return t.asks && !t.flags.on("no-input") }

func readLine(in *bufio.Reader) string {
	line, _ := in.ReadString('\n')
	return strings.TrimSpace(line)
}

func yes(in *bufio.Reader) bool {
	switch strings.ToLower(readLine(in)) {
	case "y", "yes":
		return true
	}
	return false
}

var errNotDone = errors.New("nothing was changed")

// confirm asks before a change. word is what to type for one that can't
// be undone, where --yes isn't enough.
func (t *tool) confirm(word string) error {
	if word != "" {
		if given := t.flags["confirm"]; given != "" {
			if given != word {
				return usagef("--confirm has to be %q", word)
			}
			return nil
		}
		if !t.canAsk() {
			return usagef("this can't be undone, so it needs --confirm %s", quote(word))
		}
		fmt.Fprintf(t.err, "Type %s to go on: ", clean(word))
		if readLine(bufio.NewReader(t.in)) != word {
			return errNotDone
		}
		return nil
	}
	if t.flags.on("yes") {
		return nil
	}
	if !t.canAsk() {
		return usagef("this changes something, so it needs --yes when nobody is there to ask")
	}
	fmt.Fprint(t.err, "Go on? [y/N] ")
	if !yes(bufio.NewReader(t.in)) {
		return errNotDone
	}
	return nil
}

// act takes an action and returns how it went. One that failed is an
// error.
func (t *tool) act(c *client, action string, args map[string]string) (outcome, error) {
	ctx := context.Background()
	if args == nil {
		args = map[string]string{}
	}
	var about struct {
		Action actionInfo
		Log    string
		Type   string
		Server string
	}
	if err := c.call(ctx, "POST", "/api/actions/check", request{action, args}, &about); err != nil {
		return outcome{}, err
	}
	if !about.Action.ReadOnly {
		undo := "It can't be undone from Activity."
		if about.Action.Undo {
			undo = "It can be undone."
		}
		fmt.Fprintf(t.err, "%s.\nOn %s, Activity will say: %s\n%s\n", clean(about.Action.About), clean(about.Server), clean(about.Log), undo)
		if err := t.confirm(about.Type); err != nil {
			return outcome{}, err
		}
		if about.Type != "" {
			args["confirm"] = about.Type
		}
	}
	var o outcome
	if err := c.call(ctx, "POST", "/api/actions", request{action, args}, &o); err != nil {
		return o, err
	}
	o, err := c.await(ctx, o.ID)
	if err != nil {
		return o, err
	}
	if o.State == "failed" {
		return o, fmt.Errorf("it failed: %s", o.Error)
	}
	return o, nil
}

const (
	pollFirst = 200 * time.Millisecond
	pollLast  = 2 * time.Second
	// pollTries is how often in a row the gateway may be out of reach.
	pollTries = 5
)

// await asks after an action until it has ended. The gateway gives up on
// one itself, so there is no limit here.
func (c *client) await(ctx context.Context, id string) (outcome, error) {
	missed := 0
	for wait := pollFirst; ; wait = min(wait*3/2, pollLast) {
		var o outcome
		switch err := c.call(ctx, "GET", "/api/actions/"+id, nil, &o); {
		case err == nil && (o.State == "done" || o.State == "failed"):
			return o, nil
		case err == nil:
			missed = 0
		default:
			var e exitError
			if missed++; missed >= pollTries || errors.As(err, &e) {
				return o, fmt.Errorf("lost touch, so the result isn't known. cirrusux activity may show it: %w", err)
			}
		}
		time.Sleep(wait)
	}
}

// finish shows how an action went.
func (t *tool) finish(o outcome, err error) error {
	if o.State != "" && t.flags.on("json") {
		if perr := t.printJSON(o); perr != nil {
			return perr
		}
		return err
	}
	for _, line := range o.Output {
		t.print(line + "\n")
	}
	switch {
	case err != nil || len(o.Output) != 0:
	case strings.HasPrefix(o.Label, "Started "):
		// The server has only begun: a backup, an install, an update.
		fmt.Fprintln(t.err, "Started. It goes on by itself.")
	default:
		fmt.Fprintln(t.err, "Done.")
	}
	if err == nil && o.Undo != nil {
		words := []string{"cirrusux do", o.Undo.Action}
		for _, k := range slices.Sorted(maps.Keys(o.Undo.Args)) {
			words = append(words, quote(k+"="+o.Undo.Args[k]))
		}
		fmt.Fprintln(t.err, "To undo it:", clean(strings.Join(words, " ")))
	}
	return err
}

// simple is a command that is one action.
func (t *tool) simple(action string, args map[string]string) error {
	_, s, err := t.pick()
	if err != nil {
		return err
	}
	return t.finish(t.act(newClient(s), action, args))
}

func do(t *tool, args []string) error {
	if len(args) == 0 {
		return usagef("use it as: cirrusux do ACTION [NAME=VALUE…]. cirrusux actions lists them")
	}
	m := map[string]string{}
	for _, a := range args[1:] {
		k, v, ok := strings.Cut(a, "=")
		if !ok || k == "" {
			return usagef("%q should be NAME=VALUE", a)
		}
		m[k] = v
	}
	return t.simple(args[0], m)
}

func actions(t *tool, args []string) error {
	if len(args) > 1 {
		return usagef("use it as: cirrusux actions [ACTION]")
	}
	_, s, err := t.pick()
	if err != nil {
		return err
	}
	var list []actionInfo
	if err := newClient(s).call(context.Background(), "GET", "/api/actions", nil, &list); err != nil {
		return err
	}
	if len(args) == 1 {
		list = slices.DeleteFunc(list, func(a actionInfo) bool { return a.Action != args[0] })
		if len(list) == 0 {
			return usagef("there is no action %q that this key may take", args[0])
		}
	}
	if t.flags.on("json") {
		return t.printJSON(list)
	}
	if len(args) == 1 {
		a := list[0]
		undo := "It can't be undone from Activity."
		switch {
		case a.ReadOnly:
			undo = "It changes nothing."
		case a.Final:
			undo = "It can't be undone, so it asks for the name, or --confirm."
		case a.Undo:
			undo = "It can be undone from Activity."
		}
		t.print(fmt.Sprintf("cirrusux do %s\n\n%s.\n%s\n", strings.TrimSpace(a.Action+" "+a.Args), a.About, undo))
		return nil
	}
	rows := [][]string{}
	for _, a := range list {
		rows = append(rows, []string{a.Action, a.Args, a.About})
	}
	t.table([]string{"ACTION", "TAKES", "WHAT IT DOES"}, rows)
	return nil
}

// apiCall reaches what has no command of its own.
func apiCall(t *tool, args []string) error {
	method := "GET"
	if len(args) == 2 {
		method, args = strings.ToUpper(args[0]), args[1:]
	}
	if len(args) != 1 || !strings.HasPrefix(args[0], "/api/") {
		return usagef("use it as: cirrusux api [METHOD] /api/PATH [--data FILE]")
	}
	path := args[0]
	if method == "POST" && path == "/api/actions" {
		return usagef("cirrusux do takes actions, and waits for how they went")
	}
	_, s, err := t.pick()
	if err != nil {
		return err
	}
	body, err := t.data()
	if err != nil {
		return err
	}
	if body != nil {
		defer body.Close()
	}
	if method != "GET" && method != "HEAD" {
		fmt.Fprintf(t.err, "%s %s on %s. It may not be possible to undo this.\n", method, clean(path), s.URL)
		if t.flags["data"] == "-" && !t.flags.on("yes") {
			return usagef("with --data - there is no way to ask, so it needs --yes")
		}
		if err := t.confirm(""); err != nil {
			return err
		}
	}
	kind := ""
	var send io.Reader
	if body != nil {
		send, kind = body, "application/json"
	}
	res, err := newClient(s).send(context.Background(), method, path, send, kind)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if t.screen {
		_, err = io.Copy(cleaner{t.out}, res.Body)
	} else {
		_, err = io.Copy(t.out, res.Body)
	}
	return err
}
