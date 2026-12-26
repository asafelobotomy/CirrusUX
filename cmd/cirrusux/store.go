package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// CirrusStore: finding, installing and removing apps (docs/APPS.md).

type storeApp struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Website     string `json:"website"`
	Group       string `json:"group"`
	Notes       string `json:"notes"`
	Tag         string `json:"tag"`
	Source      string `json:"source"`
	Unavailable string `json:"unavailable"`
	Needs       string `json:"needsVersion"`
	Ports       []struct {
		Name string `json:"name"`
		Host int    `json:"host"`
	} `json:"ports"`
	Volumes []struct {
		Name  string `json:"name"`
		Kind  string `json:"kind"`
		Label string `json:"label"`
	} `json:"volumes"`
	Env []struct {
		Name    string   `json:"name"`
		Choices []string `json:"choices"`
		Default string   `json:"default"`
		Label   string   `json:"label"`
	} `json:"env"`
	Devices []struct {
		Path     string `json:"path"`
		Optional bool   `json:"optional"`
		Why      string `json:"why"`
	} `json:"devices"`
}

// appOptions are the choices an install takes.
type appOptions struct {
	Ports   map[string]int    `json:"ports,omitempty"`
	Media   map[string]string `json:"media,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Devices map[string]bool   `json:"devices,omitempty"`
}

func storeCmd(t *tool, args []string) error {
	what := ""
	if len(args) > 0 {
		what, args = args[0], args[1:]
	}
	one := what == "show" || what == "remove"
	if one && len(args) != 1 || what == "install" && len(args) == 0 || !one && what != "install" && len(args) != 0 ||
		!slices.Contains([]string{"", "show", "install", "remove", "check", "sources"}, what) {
		return usagef("use it as: cirrusux store [show APP|install APP [NAME=VALUE…]|remove APP|check|sources]")
	}
	if t.flags.on("wait") && what != "install" && what != "remove" {
		return usagef("--wait goes with cirrusux store install and remove")
	}
	c, v, err := t.look(nil)
	if err != nil {
		return err
	}
	switch what {
	case "":
		return t.storeList(c, v)
	case "check", "sources":
		return t.storeSources(c, what == "check")
	case "remove":
		return t.start(c, v, "app_remove", map[string]string{"app": args[0]}, "remove", args[0], t.flags.on("wait"))
	}
	a, err := c.storeApp(args[0])
	if err != nil {
		return err
	}
	if what == "show" {
		return t.storeShow(a, v)
	}
	return t.storeInstall(c, v, a, args[1:])
}

func (c *client) catalogue() ([]storeApp, error) {
	var list []storeApp
	err := c.call(context.Background(), "GET", "/api/catalogue", nil, &list)
	return list, err
}

func (c *client) storeApp(id string) (storeApp, error) {
	list, err := c.catalogue()
	if err != nil {
		return storeApp{}, err
	}
	for _, a := range list {
		if a.ID == id && a.Unavailable == "" {
			return a, nil
		}
	}
	return storeApp{}, fmt.Errorf("CirrusStore has no app %q. cirrusux store lists them", id)
}

// installed is the app if the server has it.
func (v state) installed(id string) (app, bool) {
	if v.Snapshot != nil {
		for _, a := range v.Snapshot.Apps {
			if a.ID == id {
				return a, true
			}
		}
	}
	return app{}, false
}

func (t *tool) storeList(c *client, v state) error {
	list, err := c.catalogue()
	if err != nil {
		return err
	}
	if t.flags.on("json") {
		return t.printJSON(list)
	}
	rows := [][]string{}
	for _, a := range list {
		note := a.Unavailable
		if a.Needs != "" {
			note = "needs CirrusUX " + a.Needs
		}
		if has, ok := v.installed(a.ID); ok && a.Unavailable == "" {
			note = "installed, " + has.Tag
		}
		rows = append(rows, []string{a.ID, a.Name, a.Group, a.Tag, note})
	}
	t.table([]string{"APP", "NAME", "GROUP", "VERSION", ""}, rows)
	return nil
}

// choices are what an install can be told, as NAME=VALUE.
func (a storeApp) choices() [][]string {
	rows := [][]string{}
	for _, p := range a.Ports {
		rows = append(rows, []string{p.Name + "=" + strconv.Itoa(p.Host), "Port on the server"})
	}
	for _, m := range a.Volumes {
		if m.Kind == "media" {
			rows = append(rows, []string{m.Name + "=/FOLDER", m.Label})
		}
	}
	for _, e := range a.Env {
		if len(e.Choices) > 0 {
			rows = append(rows, []string{e.Name + "=" + e.Default, e.Label + " (" + strings.Join(e.Choices, ", ") + ")"})
		}
	}
	for _, d := range a.Devices {
		if d.Optional {
			rows = append(rows, []string{d.Path + "=on", d.Why})
		}
	}
	return rows
}

func (t *tool) storeShow(a storeApp, v state) error {
	if t.flags.on("json") {
		return t.printJSON(a)
	}
	is := "not installed"
	if has, ok := v.installed(a.ID); ok {
		is = "installed, " + has.Tag
	}
	t.print(fmt.Sprintf("%s %s (%s)\n%s\n%s\n", a.Name, a.Tag, is, a.Description, a.Website))
	if a.Notes != "" {
		t.print("\n" + a.Notes + "\n")
	}
	if rows := a.choices(); len(rows) > 0 {
		t.print("\n")
		t.table([]string{"CHOICE", ""}, rows)
	}
	return nil
}

// options sorts NAME=VALUE into what each names.
func (a storeApp) options(args []string) (appOptions, error) {
	o := appOptions{Ports: map[string]int{}, Media: map[string]string{}, Env: map[string]string{}, Devices: map[string]bool{}}
next:
	for _, arg := range args {
		k, v, ok := strings.Cut(arg, "=")
		if !ok || k == "" {
			return o, usagef("%q should be NAME=VALUE", arg)
		}
		for _, p := range a.Ports {
			if p.Name == k {
				n, err := strconv.Atoi(v)
				if err != nil {
					return o, usagef("%s is a port, so it needs a number", k)
				}
				o.Ports[k] = n
				continue next
			}
		}
		for _, m := range a.Volumes {
			if m.Name == k && m.Kind == "media" {
				o.Media[k] = v
				continue next
			}
		}
		for _, e := range a.Env {
			if e.Name == k && len(e.Choices) > 0 {
				o.Env[k] = v
				continue next
			}
		}
		for _, d := range a.Devices {
			if d.Path == k && d.Optional {
				on, err := onOff(k, v)
				if err != nil {
					return o, err
				}
				o.Devices[k] = on
				continue next
			}
		}
		return o, usagef("%s has no choice %q. cirrusux store show %s lists them", a.Name, k, a.ID)
	}
	return o, nil
}

func onOff(name, v string) (bool, error) {
	switch v {
	case "on", "yes":
		return true, nil
	case "off", "no":
		return false, nil
	}
	return false, usagef("%s is on or off", name)
}

func (t *tool) storeInstall(c *client, v state, a storeApp, args []string) error {
	o, err := a.options(args)
	if err != nil {
		return err
	}
	// The panel says beforehand what the server would refuse.
	var p struct {
		Error    string   `json:"error"`
		Warnings []string `json:"warnings"`
	}
	if err := c.call(context.Background(), "POST", "/api/apps/preview", map[string]any{"app": a.ID, "store": a.Source, "options": o}, &p); err != nil {
		return err
	}
	if p.Error != "" {
		return fmt.Errorf("%s. cirrusux store show %s lists the choices", p.Error, a.ID)
	}
	if len(p.Warnings) > 0 {
		return errors.New(strings.Join(p.Warnings, ", ") + ". Pick another with NAME=PORT")
	}
	b, err := json.Marshal(o)
	if err != nil {
		return err
	}
	if a.Notes != "" {
		fmt.Fprintln(t.err, clean(a.Notes))
	}
	return t.start(c, v, "app_install", map[string]string{"app": a.ID, "store": a.Source, "options": string(b)}, "install", a.ID, t.flags.on("wait"))
}

func (t *tool) storeSources(c *client, check bool) error {
	method, path := "GET", "/api/store"
	if check {
		method, path = "POST", "/api/store/refresh"
	}
	var v struct {
		Fetched *time.Time `json:"fetched"`
		Sources []struct {
			Name   string `json:"name"`
			URL    string `json:"url"`
			Status string `json:"status"`
			Detail string `json:"detail"`
			Apps   int    `json:"apps"`
		} `json:"sources"`
	}
	if err := c.call(context.Background(), method, path, nil, &v); err != nil {
		return err
	}
	if t.flags.on("json") {
		return t.printJSON(v)
	}
	rows := [][]string{}
	for _, s := range v.Sources {
		rows = append(rows, []string{s.Name, s.Status, strconv.Itoa(s.Apps), s.URL, s.Detail})
	}
	t.table([]string{"SOURCE", "STATE", "APPS", "ADDRESS", ""}, rows)
	if v.Fetched != nil {
		fmt.Fprintf(t.err, "Checked %s.\n", ago(*v.Fetched, time.Now()))
	}
	return nil
}
