package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Where the chat's language models are (docs/CHAT.md).

type modelRef struct {
	Conn  string `json:"conn"`
	Model string `json:"model"`
}

type modelConn struct {
	ID     string   `json:"id,omitempty"`
	Name   string   `json:"name"`
	Kind   string   `json:"kind"`
	Base   string   `json:"base"`
	Key    string   `json:"key,omitempty"`
	Models []string `json:"models"`
	Own    bool     `json:"ownNetwork"`
}

type modelKind struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Local bool   `json:"local"`
	Key   bool   `json:"key"`
}

type modelList struct {
	Kinds       []modelKind `json:"kinds"`
	Connections []modelConn `json:"connections"`
	Default     modelRef    `json:"default"`
}

func models(t *tool, args []string) error {
	what := ""
	if len(args) > 0 {
		what, args = args[0], args[1:]
	}
	want, ok := map[string]int{"": 0, "find": 0, "add": 1, "remove": 1, "test": 1, "use": 1, "download": 1}[what]
	if !ok || len(args) != want && !(what == "add" && len(args) == 2) {
		return usagef("use it as: cirrusux models [find|add KIND [ADDRESS] [--name NAME] [--model NAME,…]|remove NAME|test NAME [--model NAME]|use MODEL [--from NAME]|download MODEL [--from NAME]]")
	}
	_, s, err := t.pick()
	if err != nil {
		return err
	}
	c := newClient(s)
	var l modelList
	if err := c.call(context.Background(), "GET", "/api/models", nil, &l); err != nil {
		return err
	}
	switch what {
	case "find":
		return t.modelFind(c)
	case "add":
		return t.modelAdd(c, l, args)
	case "remove", "test":
		m, err := l.conn(args[0])
		if err != nil {
			return err
		}
		if what == "test" {
			return t.modelTest(c, m)
		}
		if err := t.change(c, "Remove the model connection "+m.Name); err != nil {
			return err
		}
		return t.done(c.call(context.Background(), "DELETE", "/api/models/"+url.PathEscape(m.ID), nil, nil))
	case "use":
		ref, err := l.find(args[0], t.flags["from"])
		if err != nil {
			return err
		}
		if err := t.change(c, "Use "+ref.Model+" first, wherever no other model is picked,"); err != nil {
			return err
		}
		return t.done(c.call(context.Background(), "PUT", "/api/models/default", ref, nil))
	case "download":
		return t.modelDownload(c, l, args[0])
	}
	if t.flags.on("json") {
		return t.printJSON(l)
	}
	rows := [][]string{}
	for _, m := range l.Connections {
		for _, name := range m.Models {
			mark := ""
			if l.Default == (modelRef{m.ID, name}) {
				mark = "usual"
			}
			rows = append(rows, []string{name, m.Name, m.Base, mark})
		}
		if len(m.Models) == 0 {
			rows = append(rows, []string{"(none)", m.Name, m.Base, ""})
		}
	}
	t.table([]string{"MODEL", "FROM", "ADDRESS", ""}, rows)
	return nil
}

func (t *tool) done(err error) error {
	if err == nil {
		fmt.Fprintln(t.err, "Done.")
	}
	return err
}

func (l modelList) conn(name string) (modelConn, error) {
	var hits []modelConn
	for _, c := range l.Connections {
		if c.ID == name {
			return c, nil
		}
		if strings.EqualFold(c.Name, name) {
			hits = append(hits, c)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return modelConn{}, usagef("there is no model connection %q. cirrusux models lists them", name)
	}
	var ids []string
	for _, c := range hits {
		ids = append(ids, c.ID)
	}
	return modelConn{}, usagef("%d connections are called %q. Use one's id: %s", len(hits), name, strings.Join(ids, ", "))
}

// find is a model by name, on the connection from if that is given.
func (l modelList) find(model, from string) (modelRef, error) {
	conns := l.Connections
	if from != "" {
		c, err := l.conn(from)
		if err != nil {
			return modelRef{}, err
		}
		conns = []modelConn{c}
	}
	var hits []modelRef
	for _, c := range conns {
		if slices.Contains(c.Models, model) {
			hits = append(hits, modelRef{c.ID, model})
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return modelRef{}, usagef("there is no model %q. cirrusux models lists them", model)
	}
	return modelRef{}, usagef("more than one connection has %s. Say which with --from NAME", model)
}

func (t *tool) modelFind(c *client) error {
	var list []struct {
		Kind   string `json:"kind"`
		Base   string `json:"base"`
		Where  string `json:"where"`
		Models int    `json:"models"`
	}
	if err := c.call(context.Background(), "POST", "/api/models/probe", nil, &list); err != nil {
		return err
	}
	if t.flags.on("json") {
		return t.printJSON(list)
	}
	rows := [][]string{}
	for _, f := range list {
		rows = append(rows, []string{f.Kind, f.Base, f.Where, strconv.Itoa(f.Models)})
	}
	t.table([]string{"KIND", "ADDRESS", "ON", "MODELS"}, rows)
	if len(list) > 0 {
		fmt.Fprintln(t.err, "To add one: cirrusux models add KIND ADDRESS")
	}
	return nil
}

type modelTried struct {
	Models   []string `json:"models"`
	Listed   bool     `json:"listed"`
	Tried    bool     `json:"tried"`
	Answered bool     `json:"answered"`
	Tools    bool     `json:"tools"`
	Error    string   `json:"error"`
}

// modelAdd adds a connection once it has answered.
func (t *tool) modelAdd(c *client, l modelList, args []string) error {
	m := modelConn{Kind: args[0], Name: t.flags["name"], Own: t.flags.on("mine")}
	i := slices.IndexFunc(l.Kinds, func(k modelKind) bool { return k.ID == m.Kind })
	if i < 0 {
		var ids []string
		for _, k := range l.Kinds {
			ids = append(ids, k.ID)
		}
		return usagef("the kind is one of %s", strings.Join(ids, ", "))
	}
	kind := l.Kinds[i]
	m.Own = m.Own || kind.Local
	if len(args) == 2 {
		m.Base = args[1]
	}
	if t.flags.on("model") {
		m.Models = strings.Split(t.flags["model"], ",")
	}
	if kind.Key || t.flags.on("key") {
		key, err := t.hidden("the key from " + kind.Label)
		if err != nil {
			return err
		}
		m.Key = key
	}
	var r modelTried
	if err := c.call(context.Background(), "POST", "/api/models/test", m, &r); err != nil {
		return err
	}
	if !r.Listed && len(m.Models) == 0 {
		return fmt.Errorf("it doesn't list its models: %s. Name them with --model", r.Error)
	}
	if len(m.Models) == 0 {
		if !kind.Local && len(r.Models) > 3 {
			return usagef("say which models to offer with --model. It has %s", strings.Join(r.Models, ", "))
		}
		m.Models = r.Models
	}
	for _, name := range m.Models {
		if r.Listed && !slices.Contains(r.Models, name) {
			return fmt.Errorf("it has no model %q", name)
		}
	}
	// Typing the key was the yes already.
	if m.Key == "" {
		where := m.Base
		if where == "" {
			where = "its usual address"
		}
		if err := t.change(c, "Add "+kind.Label+" at "+where+", with "+strings.Join(m.Models, ", ")+","); err != nil {
			return err
		}
	}
	return t.done(c.call(context.Background(), "POST", "/api/models", m, nil))
}

func (t *tool) modelTest(c *client, m modelConn) error {
	model := t.flags["model"]
	if model == "" && len(m.Models) > 0 {
		model = m.Models[0]
	}
	in := struct {
		modelConn
		Model string `json:"model"`
	}{m, model}
	var r modelTried
	if err := c.call(context.Background(), "POST", "/api/models/test", in, &r); err != nil {
		return err
	}
	if t.flags.on("json") {
		return t.printJSON(r)
	}
	switch {
	case r.Tried && !r.Answered || !r.Tried && !r.Listed:
		return errors.New("it doesn't work: " + r.Error)
	case !r.Tried:
		t.print(m.Name + " answers.\n")
	case r.Tools:
		t.print(model + " answers, and can look at the server.\n")
	default:
		t.print(model + " answers, but can't look at the server.\n")
	}
	return nil
}

func (t *tool) modelDownload(c *client, l modelList, model string) error {
	var on []modelConn
	for _, m := range l.Connections {
		if m.Kind == "ollama" {
			on = append(on, m)
		}
	}
	if from := t.flags["from"]; from != "" {
		m, err := l.conn(from)
		if err != nil {
			return err
		}
		on = []modelConn{m}
	}
	if len(on) != 1 {
		return usagef("only Ollama can download a model, and there are %d of them. Say which with --from NAME", len(on))
	}
	if err := t.change(c, "Download "+model+" to "+on[0].Name); err != nil {
		return err
	}
	last := ""
	return c.events("/api/models/"+url.PathEscape(on[0].ID)+"/pull", map[string]string{"model": model}, func(kind string, data []byte) error {
		var p struct {
			Status    string `json:"status"`
			Completed uint64 `json:"completed"`
			Total     uint64 `json:"total"`
			Error     string `json:"error"`
		}
		if err := json.Unmarshal(data, &p); err != nil {
			return err
		}
		switch kind {
		case "error":
			return errors.New("it stopped: " + p.Error)
		case "done":
			fmt.Fprintln(t.err, "Done.")
			return errLast
		}
		says := p.Status
		if p.Total > 0 {
			says = fmt.Sprintf("%s: %d%% of %s", p.Status, p.Completed*10/p.Total*10, size(p.Total))
		}
		if says != last {
			fmt.Fprintln(t.err, clean(says))
			last = says
		}
		return nil
	})
}

// errLast is what the function given to events returns after the last one.
var errLast = errors.New("the last event")

// events posts in and hands on the events of the answer as they come.
func (c *client) events(path string, in any, each func(kind string, data []byte) error) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	res, err := c.send(context.Background(), "POST", path, strings.NewReader(string(b)), "application/json")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	r, kind := bufio.NewReader(res.Body), ""
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = errors.New("the answer broke off")
			}
			return err
		}
		line = strings.TrimRight(line, "\r\n")
		if k, ok := strings.CutPrefix(line, "event: "); ok {
			kind = k
		} else if data, ok := strings.CutPrefix(line, "data: "); ok {
			if err := each(kind, []byte(data)); errors.Is(err, errLast) {
				return nil
			} else if err != nil {
				return err
			}
		}
	}
}
