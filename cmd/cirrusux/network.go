package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// The server's network. A change goes back by itself in two minutes
// unless it is kept, so a wrong one can't cut the server off.

type netInfo struct {
	Hostname   string `json:"hostname"`
	Interfaces []struct {
		Name  string   `json:"name"`
		Kind  string   `json:"kind"`
		State string   `json:"state"`
		Mbps  int      `json:"mbps"`
		Addrs []string `json:"addrs"`
	} `json:"interfaces"`
	Gateway string   `json:"gateway"`
	DNS     []string `json:"dns"`
	Search  []string `json:"search"`
}

type netEdit struct {
	DNS       []string `json:"dns"`
	Search    []string `json:"search"`
	Tailscale *struct {
		DNS    bool `json:"acceptDns"`
		Routes bool `json:"acceptRoutes"`
	} `json:"tailscale"`
	Pending *struct {
		What     string    `json:"what"`
		Deadline time.Time `json:"deadline"`
	} `json:"pending"`
}

func network(t *tool, args []string) error {
	what := ""
	if len(args) > 0 {
		what, args = args[0], args[1:]
	}
	if t.flags.on("search") && what != "dns" {
		return usagef("--search goes with cirrusux network dns")
	}
	switch {
	case what == "keep" && len(args) == 0:
		return t.simple("net_confirm", nil)
	case what == "undo" && len(args) == 0:
		return t.simple("net_revert", nil)
	case (what == "dns" || what == "tailscale") && len(args) > 0, what == "" && len(args) == 0:
	default:
		return usagef("use it as: cirrusux network [dns SERVER… [--search DOMAINS]|dns off|tailscale [dns=on|off] [routes=on|off]|keep|undo]")
	}
	c, v, err := t.look(nil)
	if err != nil {
		return err
	}
	if v.Snapshot == nil {
		return errNoReport
	}
	switch what {
	case "":
		return t.networkShow(v)
	case "dns":
		m := map[string]string{"servers": strings.Join(args, ","), "search": "-"}
		if t.flags.on("search") {
			m["search"] = t.flags["search"]
		}
		if len(args) == 1 && args[0] == "off" {
			m["servers"] = "-"
		}
		return t.trial(c, "net_dns_set", m)
	}
	e := v.Snapshot.NetEdit
	if e == nil || e.Tailscale == nil {
		return errors.New("the server doesn't report Tailscale settings that can be changed (docs/CONFIG.md, NETWORK_EDIT)")
	}
	now := map[string]bool{"dns": e.Tailscale.DNS, "routes": e.Tailscale.Routes}
	for _, a := range args {
		k, val, _ := strings.Cut(a, "=")
		if _, ok := now[k]; !ok {
			return usagef("%q should be dns=on, dns=off, routes=on or routes=off", a)
		}
		if now[k], err = onOff(k, val); err != nil {
			return err
		}
	}
	m := map[string]string{}
	for k, on := range now {
		if m[k] = "no"; on {
			m[k] = "yes"
		}
	}
	return t.trial(c, "net_tailscale_set", m)
}

// trial makes a change that has to be kept.
func (t *tool) trial(c *client, action string, args map[string]string) error {
	if err := t.finish(t.act(c, action, args)); err != nil {
		return err
	}
	fmt.Fprintln(t.err, "It goes back in two minutes unless you run: cirrusux network keep")
	return nil
}

func (t *tool) networkShow(v state) error {
	n, e := v.Snapshot.Network, v.Snapshot.NetEdit
	if t.flags.on("json") {
		return t.printJSON(map[string]any{"network": n, "edit": e})
	}
	if n == nil {
		return errNoReport
	}
	rows := [][]string{}
	for _, i := range n.Interfaces {
		speed := ""
		if i.Mbps > 0 {
			speed = fmt.Sprintf("%d Mbit/s", i.Mbps)
		}
		rows = append(rows, []string{i.Name, i.Kind, i.State, strings.Join(i.Addrs, " "), speed})
	}
	t.table([]string{"NAME", "KIND", "STATE", "ADDRESSES", "SPEED"}, rows)
	t.print(fmt.Sprintf("\nGateway: %s\nDNS: %s\n", n.Gateway, strings.Join(append(n.DNS, n.Search...), " ")))
	if e != nil && e.Tailscale != nil {
		says := map[bool]string{true: "on", false: "off"}
		t.print(fmt.Sprintf("Tailscale: dns=%s routes=%s\n", says[e.Tailscale.DNS], says[e.Tailscale.Routes]))
	}
	if e != nil && e.Pending != nil {
		fmt.Fprintf(t.err, "On trial: %s. It goes back %s unless you run: cirrusux network keep\n", clean(e.Pending.What), ago(e.Pending.Deadline, v.Now))
	}
	return nil
}
