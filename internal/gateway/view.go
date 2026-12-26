package gateway

import (
	"encoding/json"
	"path"
	"slices"

	"cirrusux/internal/files"
	"cirrusux/internal/people"
	"cirrusux/internal/snapshot"
)

// viewFor is the server's report as one person may see it. It is built up
// from nothing, so a section added to the report later stays hidden until
// it has a line here.
func viewFor(a people.Access, full *snapshot.Snapshot) *snapshot.Snapshot {
	if full == nil || a.Owner() {
		return full
	}
	v := &snapshot.Snapshot{
		Host: full.Host, Protocol: full.Protocol, Actions: full.Actions, AgentVersion: full.AgentVersion,
		TakenAt: full.TakenAt, Features: full.Features, BootAt: full.BootAt,
		Power: full.Power, Containers: []snapshot.Container{}, Temps: []float64{}, Timeline: []snapshot.Segment{},
		Backups: snapshot.Backups{Files: []snapshot.BackupFile{}},
	}
	if a.At(people.Server, people.Look) {
		v.Install, v.WakeIface, v.WakeMAC = full.Install, full.WakeIface, full.WakeMAC
		v.Temps, v.Security, v.Timeline = full.Temps, full.Security, full.Timeline
		v.OSUpdates, v.Access, v.NetEdit, v.Network, v.Errors = full.OSUpdates, full.Access, full.NetEdit, full.Network, full.Errors
		v.Disk, v.Disks, v.Usage = full.Disk, full.Disks, full.Usage
	} else {
		v.Power.Reasons = nil // names who is logged in
	}
	if a.At(people.Terminal, people.Allowed) {
		v.Access = full.Access // the accounts to log in as
	}
	if a.At(people.Apps, people.Open) {
		v.Containers, v.Apps, v.AppsHost = full.Containers, full.Apps, full.AppsHost
		// Not the setup's own: a Tailscale sign-in carries its link, and
		// whoever opens that decides whose tailnet the server joins.
		v.Jobs = slices.DeleteFunc(slices.Clone(full.Jobs), func(j snapshot.Job) bool { return j.Action == "setup" || j.Action == "tailscale" })
	}
	if a.SeesAllFiles() {
		v.Backups, v.Storage, v.Disk = full.Backups, full.Storage, full.Disk
	}
	if a.At(people.Code, people.Look) {
		v.BuildLimits = full.BuildLimits
	}
	return v
}

// placesFor cuts the file manager's first page down to a person's chosen
// folders: each takes the place of the drive it is on.
func placesFor(a people.Access, v files.Overview) files.Overview {
	if a.Level(people.Files) == people.Look {
		v.ReadOnly, v.Deleted = true, []files.Deleted{}
		return v
	}
	mine := []files.Drive{}
	for _, f := range a.Folders {
		var on files.Drive
		for _, d := range v.Drives {
			if in(f.Path, d.Path) && len(d.Path) > len(on.Path) {
				on = d
			}
		}
		if on.Path == "" {
			continue // on no drive the file manager may use
		}
		on.Path, on.Label, on.Owner, on.Group, on.Mode, on.Reach = f.Path, path.Base(f.Path), "", "", "", map[string]string{}
		mine = append(mine, on)
	}
	v.Drives = mine
	v.Deleted = slices.DeleteFunc(v.Deleted, func(d files.Deleted) bool { return !a.MayChange(d.Path) })
	return v
}

// answerFor is a finished command's answer as its asker may see it.
func answerFor(a people.Access, c Command) Command {
	if len(c.Output) == 0 || a.At(people.Files, people.All) || c.Action != "files_places" && c.Action != "files_list" {
		return c
	}
	var v any
	if c.Action == "files_places" {
		var o files.Overview
		if json.Unmarshal([]byte(c.Output[0]), &o) == nil {
			v = placesFor(a, o)
		}
	} else {
		var l files.Listing
		if json.Unmarshal([]byte(c.Output[0]), &l) == nil {
			l.ReadOnly = l.ReadOnly || !a.MayChange(path.Join(l.Path, "x"))
			v = l
		}
	}
	c.Output = nil
	if b, err := json.Marshal(v); v != nil && err == nil {
		c.Output = []string{string(b)}
	}
	return c
}

func in(p, dir string) bool {
	return p == dir || dir == "/" || len(p) > len(dir) && p[:len(dir)] == dir && p[len(dir)] == '/'
}
