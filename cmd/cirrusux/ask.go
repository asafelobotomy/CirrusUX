package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Asking a language model. The conversations are those of the Chat page.

type chatMsg struct {
	Role     string   `json:"role"`
	Text     string   `json:"text"`
	Error    bool     `json:"error,omitempty"`
	Tools    []string `json:"tools,omitempty"`
	Proposal *struct {
		Action string            `json:"action"`
		Label  string            `json:"label"`
		Args   map[string]string `json:"args,omitempty"`
	} `json:"proposal,omitempty"`
}

type chat struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Model    modelRef  `json:"model"`
	Messages []chatMsg `json:"messages"`
}

type chatList struct {
	Chats []struct {
		ID      string    `json:"id"`
		Title   string    `json:"title"`
		Updated time.Time `json:"updated"`
		Count   int       `json:"count"`
	} `json:"chats"`
}

func ask(t *tool, args []string) error {
	text := strings.Join(args, " ")
	if text == "-" {
		b, err := t.readAll("-")
		if err != nil {
			return err
		}
		text = string(b)
	}
	if strings.TrimSpace(text) == "" {
		return usagef("use it as: cirrusux ask TEXT [--model NAME] [--chat ID|last]")
	}
	if t.flags.on("from") && !t.flags.on("model") {
		return usagef("--from goes with --model")
	}
	_, s, err := t.pick()
	if err != nil {
		return err
	}
	c := newClient(s)
	id, err := t.chatFor(c)
	if err != nil {
		return err
	}
	var all []chatMsg
	wrote := false
	err = c.events("/api/chat/"+url.PathEscape(id)+"/messages", map[string]string{"text": text}, func(kind string, data []byte) error {
		var e struct {
			Text     string    `json:"text"`
			Tool     string    `json:"tool"`
			Messages []chatMsg `json:"messages"`
		}
		if err := json.Unmarshal(data, &e); err != nil {
			return err
		}
		switch kind {
		case "text":
			if !t.flags.on("json") {
				t.print(e.Text)
				wrote = true
			}
		case "tool":
			fmt.Fprintf(t.err, "(looked at: %s)\n", clean(e.Tool))
		case "done":
			all = e.Messages
			return errLast
		}
		return nil
	})
	if wrote {
		t.print("\n")
	}
	if err != nil {
		return err
	}
	if len(all) == 0 || all[len(all)-1].Role != "assistant" {
		return errors.New("the model said nothing")
	}
	m := all[len(all)-1]
	if m.Error {
		return errors.New(m.Text)
	}
	if t.flags.on("json") {
		return t.printJSON(map[string]any{"chat": id, "answer": m})
	}
	if !wrote {
		t.print(m.Text + "\n")
	}
	if p := m.Proposal; p != nil {
		words := []string{"cirrusux do", p.Action}
		for _, k := range slices.Sorted(maps.Keys(p.Args)) {
			words = append(words, quote(k+"="+p.Args[k]))
		}
		fmt.Fprintf(t.err, "It suggests: %s\nTo do that: %s\n", clean(p.Label), clean(strings.Join(words, " ")))
	}
	return nil
}

// chatFor is the conversation a question goes into: a new one, or --chat's.
func (t *tool) chatFor(c *client) (string, error) {
	ctx := context.Background()
	in := map[string]modelRef{}
	if t.flags.on("model") {
		var l modelList
		if err := c.call(ctx, "GET", "/api/models", nil, &l); err != nil {
			return "", err
		}
		ref, err := l.find(t.flags["model"], t.flags["from"])
		if err != nil {
			return "", err
		}
		in["model"] = ref
	}
	id := t.flags["chat"]
	if id == "last" {
		var l chatList
		if err := c.call(ctx, "GET", "/api/chat", nil, &l); err != nil {
			return "", err
		}
		if len(l.Chats) == 0 {
			return "", errors.New("there is no conversation yet")
		}
		id = l.Chats[0].ID
	}
	if id != "" {
		if len(in) == 0 {
			return id, nil
		}
		return id, c.call(ctx, "PATCH", "/api/chat/"+url.PathEscape(id), in, nil)
	}
	var made chat
	err := c.call(ctx, "POST", "/api/chat", in, &made)
	return made.ID, err
}

func chats(t *tool, args []string) error {
	if len(args) != 0 && (len(args) != 2 || args[0] != "show" && args[0] != "delete") {
		return usagef("use it as: cirrusux chats [show ID|delete ID]")
	}
	_, s, err := t.pick()
	if err != nil {
		return err
	}
	c, ctx := newClient(s), context.Background()
	if len(args) == 0 {
		var l chatList
		if err := c.call(ctx, "GET", "/api/chat", nil, &l); err != nil {
			return err
		}
		if t.flags.on("json") {
			return t.printJSON(l.Chats)
		}
		rows := [][]string{}
		for _, x := range l.Chats {
			rows = append(rows, []string{x.ID, x.Title, ago(x.Updated, time.Now())})
		}
		t.table([]string{"ID", "ABOUT", "LAST"}, rows)
		return nil
	}
	path := "/api/chat/" + url.PathEscape(args[1])
	var x chat
	if err := c.call(ctx, "GET", path, nil, &x); err != nil {
		return err
	}
	if args[0] == "show" {
		if t.flags.on("json") {
			return t.printJSON(x)
		}
		for _, m := range x.Messages {
			who := "You"
			if m.Role != "user" {
				who = x.Model.Model
			}
			t.print(who + ":\n" + m.Text + "\n\n")
		}
		return nil
	}
	fmt.Fprintf(t.err, "Delete the conversation %q for good.\n", clean(x.Title))
	if err := t.confirm(x.ID); err != nil {
		return err
	}
	return t.done(c.call(ctx, "DELETE", path, nil, nil))
}
