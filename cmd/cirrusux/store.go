package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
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
	Places  map[string]string `json:"places,omitempty"`
	Tailnet int               `json:"tailnet,omitempty"`
	Local   bool              `json:"local,omitempty"`
}

// Every app's choices about where it answers.
const (
	httpsChoice = "tailnet-https"
	localChoice = "server-only"
)

func onOffWord(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func storeCmd(t *tool, args []string) error {
	what := ""
	if len(args) > 0 {
		what, args = args[0], args[1:]
	}
	one := what == "show" || what == "remove"
	if one && len(args) != 1 || what == "install" && len(args) == 0 || what == "change" && len(args) < 2 || !one && what != "install" && what != "change" && len(args) != 0 ||
		!slices.Contains([]string{"", "show", "install", "change", "remove", "check", "sources"}, what) {
		return usagef("use it as: cirrusux store [show APP|install APP [NAME=VALUE…]|change APP NAME=VALUE…|remove APP|check|sources]")
	}
	if t.flags.on("wait") && !slices.Contains([]string{"install", "change", "remove"}, what) {
		return usagef("--wait goes with cirrusux store install, change and remove")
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
	switch what {
	case "show":
		return t.storeShow(a, v)
	case "change":
		return t.storeChange(c, v, a, args[1:])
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
// Those of an installed app show what it has, o.
func (a storeApp) choices(o appOptions) [][]string {
	rows := [][]string{}
	for _, p := range a.Ports {
		rows = append(rows, []string{p.Name + "=" + strconv.Itoa(cmp.Or(o.Ports[p.Name], p.Host)), "Port on the server"})
	}
	for _, m := range a.Volumes {
		if m.Kind == "media" {
			rows = append(rows, []string{m.Name + "=" + cmp.Or(o.Media[m.Name], "/FOLDER"), m.Label + " (left out: your default)"})
		}
		if p := o.Places[m.Name]; p != "" {
			rows = append(rows, []string{m.Name + "=" + p, "Where its " + m.Kind + " is"})
		}
	}
	for _, e := range a.Env {
		if len(e.Choices) > 0 {
			rows = append(rows, []string{e.Name + "=" + cmp.Or(o.Env[e.Name], e.Default), e.Label + " (" + strings.Join(e.Choices, ", ") + ")"})
		}
	}
	for _, d := range a.Devices {
		if d.Optional {
			rows = append(rows, []string{d.Path + "=" + onOffWord(o.Devices[d.Path]), d.Why})
		}
	}
	https := "off"
	if o.Tailnet != 0 {
		https = strconv.Itoa(o.Tailnet)
	}
	return append(rows,
		[]string{httpsChoice + "=" + https, "Port of its HTTPS address on your tailnet, such as 8444, or off"},
		[]string{localChoice + "=" + onOffWord(o.Local), "Close its port to the network"})
}

func (t *tool) storeShow(a storeApp, v state) error {
	if t.flags.on("json") {
		return t.printJSON(a)
	}
	is, o := "not installed", appOptions{}
	if has, ok := v.installed(a.ID); ok {
		if has.Options != nil {
			o = *has.Options
		}
		is = "installed, " + has.Tag
	}
	t.print(fmt.Sprintf("%s %s (%s)\n%s\n%s\n", a.Name, a.Tag, is, a.Description, a.Website))
	if a.Notes != "" {
		t.print("\n" + a.Notes + "\n")
	}
	if rows := a.choices(o); len(rows) > 0 {
		t.print("\n")
		t.table([]string{"CHOICE", ""}, rows)
	}
	return nil
}

// options sorts NAME=VALUE into what each names.
// They are added to o, the ones it has.
func (a storeApp) options(o appOptions, args []string) (appOptions, error) {
	o = appOptions{Ports: added(o.Ports), Media: added(o.Media), Env: added(o.Env), Devices: added(o.Devices), Places: added(o.Places), Tailnet: o.Tailnet, Local: o.Local}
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
			if m.Name == k && (m.Kind == "data" || m.Kind == "cache") {
				o.Places[k] = v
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
		switch k {
		case httpsChoice:
			n, err := strconv.Atoi(v)
			if v != "off" && (err != nil || n < 1) {
				return o, usagef("%s is the port for HTTPS, or off", k)
			}
			o.Tailnet = n
			continue
		case localChoice:
			on, err := onOff(k, v)
			if err != nil {
				return o, err
			}
			o.Local = on
			continue
		}
		return o, usagef("%s has no choice %q. cirrusux store show %s lists them", a.Name, k, a.ID)
	}
	return o, nil
}

// added is a copy of m that can be added to.
func added[V any](m map[string]V) map[string]V {
	c := map[string]V{}
	maps.Copy(c, m)
	return c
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
	if _, ok := v.installed(a.ID); ok {
		return fmt.Errorf("%s is installed already. cirrusux store change %s changes its choices", a.Name, a.ID)
	}
	o, err := a.options(appOptions{}, args)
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

// storeChange changes an installed app's choices, and leaves the rest.
func (t *tool) storeChange(c *client, v state, a storeApp, args []string) error {
	has, ok := v.installed(a.ID)
	if !ok {
		return fmt.Errorf("%s isn't installed", a.Name)
	}
	if has.Options == nil {
		return fmt.Errorf("the server doesn't report the choices of %s, so change them in the panel", a.Name)
	}
	o, err := a.options(*has.Options, args)
	if err != nil {
		return err
	}
	b, err := json.Marshal(o)
	if err != nil {
		return err
	}
	return t.start(c, v, "app_configure", map[string]string{"app": a.ID, "options": string(b)}, "configure", a.ID, t.flags.on("wait"))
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
