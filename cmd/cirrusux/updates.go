package main

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"cirrusux/internal/version"
)

// Updates: of the apps, the operating system and CirrusUX itself.

type appUpdate struct {
	App        string `json:"app"`
	Current    string `json:"current"`
	Latest     string `json:"latest"`
	Digest     string `json:"digest"`
	Error      string `json:"error"`
	Definition bool   `json:"definition"`
	Source     string `json:"source"`
}

type allUpdates struct {
	Apps     []appUpdate `json:"apps"`
	System   *int        `json:"system"` // packages waiting; null before a check
	Cirrusux struct {
		Latest string `json:"latest"`
		Server string `json:"server"`
		// Gateway is set when that is a machine of its own.
		Gateway string `json:"gateway,omitempty"`
		Error   string `json:"error,omitempty"`
	} `json:"cirrusux"`
}

// The names that stand for something other than an app.
const (
	ofSystem   = "system"
	ofCirrusux = "cirrusux"
	ofGateway  = "gateway"
)

func updates(t *tool, args []string) error {
	what := ""
	if len(args) > 0 {
		what, args = args[0], args[1:]
	}
	switch {
	case (what == "" || what == "check") && len(args) == 0, what == "install" && len(args) > 0, what == "back" && len(args) == 1:
	default:
		return usagef("use it as: cirrusux updates [check|install APP…|install all|system|cirrusux|gateway|back APP|cirrusux|gateway]")
	}
	if t.flags.on("wait") && (what != "install" && what != "back" || slices.Contains(args, ofGateway)) {
		return usagef("--wait goes with cirrusux updates install and back, but not for the gateway")
	}
	if t.flags.on("old-data") && (what != "back" || slices.Contains([]string{ofSystem, ofCirrusux, ofGateway}, args[0])) {
		return usagef("--old-data goes with cirrusux updates back APP")
	}
	c, v, err := t.look(nil)
	if err != nil {
		return err
	}
	switch what {
	case "check":
		if err := t.checkUpdates(c, v); err != nil {
			return err
		}
		if v, err = c.state(); err != nil {
			return err
		}
	case "back":
		return t.goBack(c, v, args[0])
	}
	u, err := c.updates(v)
	if err != nil {
		return err
	}
	if what == "install" {
		return t.installUpdates(c, v, u, args)
	}
	return t.updateList(u)
}

func (t *tool) checkUpdates(c *client, v state) error {
	ctx := context.Background()
	fmt.Fprintln(t.err, "Asking for new versions. This can take a minute…")
	for _, p := range []string{"/api/release/check", "/api/updates/check"} {
		if err := c.call(ctx, "POST", p, nil, nil); err != nil {
			return err
		}
	}
	_, err := t.act(c, "os_check", nil)
	if err == nil {
		err = t.awaitJob(c, v, "os-check", "os")
	}
	if err != nil {
		// The others were checked all the same.
		fmt.Fprintf(t.err, "The system's updates weren't checked: %s\n", clean(err.Error()))
	}
	return nil
}

func (c *client) updates(v state) (allUpdates, error) {
	var u allUpdates
	ctx := context.Background()
	if err := c.call(ctx, "GET", "/api/updates", nil, &u); err != nil {
		return u, err
	}
	var r struct {
		Latest  string `json:"latest"`
		Error   string `json:"error"`
		Gateway struct {
			Current    string `json:"current"`
			CanUpgrade bool   `json:"canUpgrade"`
		} `json:"gateway"`
	}
	if err := c.call(ctx, "GET", "/api/release", nil, &r); err != nil {
		return u, err
	}
	u.Cirrusux.Latest, u.Cirrusux.Error = r.Latest, r.Error
	if r.Gateway.CanUpgrade {
		u.Cirrusux.Gateway = r.Gateway.Current
	}
	if s := v.Snapshot; s != nil {
		if s.Install != nil {
			u.Cirrusux.Server = s.Install.Current
		}
		if s.OSUpdates != nil {
			n := len(s.OSUpdates.Packages)
			u.System = &n
		}
	}
	return u, nil
}

// has is the CirrusUX version on the server or the gateway's own machine.
func (u allUpdates) has(machine string) string {
	if machine == ofGateway {
		return u.Cirrusux.Gateway
	}
	return u.Cirrusux.Server
}

// newFor is the release that is newer than what a machine has, or "": a
// server can be ahead of the last release the panel saw.
func (u allUpdates) newFor(machine string) string {
	if version.Newer(u.Cirrusux.Latest, u.has(machine)) {
		return u.Cirrusux.Latest
	}
	return ""
}

func (t *tool) updateList(u allUpdates) error {
	if t.flags.on("json") {
		return t.printJSON(u)
	}
	rows := [][]string{}
	add := func(name, now, latest, note string) {
		if latest == now && note == "" {
			latest = ""
		}
		rows = append(rows, []string{name, now, latest, note})
	}
	for _, a := range u.Apps {
		note := a.Error
		if a.Definition && a.Latest == a.Current {
			note = "new settings"
		}
		add(a.App, a.Current, a.Latest, note)
	}
	switch {
	case u.System == nil:
		add(ofSystem, "", "", "not checked yet")
	case *u.System > 0:
		add(ofSystem, "", fmt.Sprintf("packages: %d", *u.System), "")
	default:
		add(ofSystem, "", "", "")
	}
	add(ofCirrusux, u.Cirrusux.Server, u.newFor(ofCirrusux), u.Cirrusux.Error)
	if u.Cirrusux.Gateway != "" {
		add(ofGateway, u.Cirrusux.Gateway, u.newFor(ofGateway), "")
	}
	t.table([]string{"WHAT", "NOW", "NEW", ""}, rows)
	return nil
}

func (t *tool) installUpdates(c *client, v state, u allUpdates, names []string) error {
	if len(names) == 1 && names[0] == "all" {
		names = nil
		for _, a := range u.Apps {
			if a.Latest != "" {
				names = append(names, a.App)
			}
		}
		if len(names) == 0 {
			return errors.New("no app has an update. cirrusux updates check looks again")
		}
	}
	for i, name := range names {
		// The server runs one job at a time.
		wait := t.flags.on("wait") || i < len(names)-1 && name != ofGateway
		if i > 0 {
			var err error
			if v, err = c.state(); err != nil {
				return err
			}
		}
		if err := t.installUpdate(c, v, u, name, wait); err != nil {
			if len(names) > 1 {
				return fmt.Errorf("%s: %w", name, err)
			}
			return err
		}
	}
	return nil
}

func (t *tool) installUpdate(c *client, v state, u allUpdates, name string, wait bool) error {
	switch name {
	case ofSystem:
		return t.start(c, v, "os_upgrade", nil, "os-upgrade", "os", wait)
	case ofCirrusux, ofGateway:
		if u.Cirrusux.Latest == "" {
			return errors.New("no release is known yet. Run cirrusux updates check first")
		}
		if have := u.has(name); have != "" && !version.Newer(u.Cirrusux.Latest, have) {
			return fmt.Errorf("it has %s, and the newest release known is %s", have, u.Cirrusux.Latest)
		}
		args := map[string]string{"version": u.Cirrusux.Latest}
		if name == ofGateway {
			return t.finish(t.act(c, "gateway_upgrade", args))
		}
		return t.start(c, v, "self_upgrade", args, "self-upgrade", "cirrusux", wait)
	}
	i := slices.IndexFunc(u.Apps, func(a appUpdate) bool { return a.App == name })
	if i < 0 || u.Apps[i].Latest == "" {
		if i >= 0 && u.Apps[i].Error != "" {
			return errors.New(u.Apps[i].Error)
		}
		return fmt.Errorf("no update is known for %q. cirrusux updates check looks again", name)
	}
	a := u.Apps[i]
	args := map[string]string{"app": a.App, "tag": a.Latest, "digest": a.Digest}
	if a.Definition {
		args["store"] = a.Source
	}
	return t.start(c, v, "app_update", args, "update", a.App, wait)
}

// goBack returns to the version before.
func (t *tool) goBack(c *client, v state, name string) error {
	wait := t.flags.on("wait")
	switch name {
	case ofCirrusux:
		return t.start(c, v, "self_rollback", nil, "self-rollback", "cirrusux", wait)
	case ofGateway:
		return t.finish(t.act(c, "gateway_rollback", nil))
	case ofSystem:
		return usagef("the system's updates can't be taken back")
	}
	a, ok := v.installed(name)
	if !ok {
		return usagef("there is no installed app %q", name)
	}
	if a.PreviousTag == "" || a.PreviousDigest == "" {
		return fmt.Errorf("%s has no version to go back to", name)
	}
	back := map[string]string{"app": name, "tag": a.PreviousTag, "digest": a.PreviousDigest}
	if t.flags.on("old-data") {
		if a.PreviousData == nil {
			return fmt.Errorf("the server has no copy of %s's data from before the update", name)
		}
		back["data"] = "before"
	}
	return t.start(c, v, "app_update", back, "update", name, wait)
}
