package appjob

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"cirrusux/internal/catalogue"
)

// running is the definition an installed app runs with now, at the version
// its record names.
func (e *Env) running(rec Record, fallback catalogue.App) catalogue.App {
	current, err := e.installedApp(rec)
	if err != nil {
		current = fallback // its definition is gone from the catalogue: the best guess
	}
	digest := rec.Digest
	if digest == "" && rec.Tag == current.Tag {
		digest = current.Digest // installed before records kept the digest
	}
	return current.WithPin(rec.Tag, digest)
}

// fitOptions keeps the choices that still mean something in a definition:
// a newer one may have dropped a port, a folder, a choice or a device, and
// an update mustn't fail on what the owner chose for the older one.
func fitOptions(a catalogue.App, o catalogue.Options) catalogue.Options {
	out := catalogue.Options{Ports: map[string]int{}, Media: map[string]string{}, Env: map[string]string{}, Devices: map[string]bool{}}
	for k, v := range o.Ports {
		if slices.ContainsFunc(a.Ports, func(p catalogue.Port) bool { return p.Name == k }) {
			out.Ports[k] = v
		}
	}
	for k, v := range o.Media {
		if slices.ContainsFunc(a.Volumes, func(x catalogue.Volume) bool { return x.Name == k && x.Kind == catalogue.KindMedia }) {
			out.Media[k] = v
		}
	}
	for k, v := range o.Env {
		if slices.ContainsFunc(a.Env, func(x catalogue.Env) bool { return x.Name == k && slices.Contains(x.Choices, v) }) {
			out.Env[k] = v
		}
	}
	for k, v := range o.Devices {
		if slices.ContainsFunc(a.Devices, func(d catalogue.Device) bool { return d.Path == k && d.Optional }) {
			out.Devices[k] = v
		}
	}
	return out
}

// withOptions is base with more's choices on top.
func withOptions(base, more catalogue.Options) catalogue.Options {
	for k, v := range more.Ports {
		base.Ports[k] = v
	}
	for k, v := range more.Media {
		base.Media[k] = v
	}
	for k, v := range more.Env {
		base.Env[k] = v
	}
	for k, v := range more.Devices {
		base.Devices[k] = v
	}
	return base
}

// updatePlans are what runs now and what an update would run: the recorded
// choices that still fit the definition, with any new ones on top. With
// probe, what the new plan newly needs from the server is checked too.
func (e *Env) updatePlans(app catalogue.App, rec Record, tag, digest string, more catalogue.Options, probe bool) (oldPlan, newPlan catalogue.Plan, err error) {
	old, next := e.running(rec, app), app.WithPin(tag, digest)
	// A check (probe) makes no secrets; the job itself does.
	if oldPlan, err = e.plan(old, rec.Options, !probe); err != nil {
		return oldPlan, newPlan, err
	}
	opts := withOptions(fitOptions(next, rec.Options), more)
	if newPlan, err = e.plan(next, opts, !probe); err != nil {
		return oldPlan, newPlan, err
	}
	if probe {
		err = e.newNeeds(oldPlan, newPlan)
	}
	return oldPlan, newPlan, err
}

// newNeeds checks what a changed plan asks for that the running one
// doesn't: a host port must be free, an owner's folder must exist.
func (e *Env) newNeeds(oldPlan, newPlan catalogue.Plan) error {
	for _, pm := range newPlan.Ports {
		had := slices.ContainsFunc(oldPlan.Ports, func(x catalogue.PortMap) bool { return x.Host == pm.Host && x.Protocol == pm.Protocol })
		if !had && !e.PortFree(pm.Host, pm.Protocol) {
			return fmt.Errorf("port %d/%s is already in use on the server", pm.Host, pm.Protocol)
		}
	}
	for _, m := range newPlan.Mounts {
		if m.ReadOnly || !strings.HasPrefix(m.Host, e.Host.AppsDir+"/") {
			if fi, err := os.Stat(m.Host); err != nil || !fi.IsDir() {
				return fmt.Errorf("the folder %s doesn't exist on the server", m.Host)
			}
		}
	}
	return nil
}

// ownFolders creates and hands over the plan's folders inside the app's own.
func (e *Env) ownFolders(p catalogue.Plan, appDir string) error {
	for _, m := range p.AllMounts() {
		if !strings.HasPrefix(m.Host, appDir+"/") {
			continue // the owner's media folders: never created or changed
		}
		if _, err := os.Stat(m.Host); err == nil {
			continue
		}
		if err := os.MkdirAll(m.Host, 0o750); err != nil {
			return err
		}
		if e.Chown != nil {
			if err := e.Chown(m.Host, e.Host.UID, e.Host.GID); err != nil {
				return err
			}
		}
	}
	return nil
}

// roomFor refuses a backup the disk has no room for, before anything is
// stopped. It needs the folders' size and a tenth more.
func (e *Env) roomFor(dirs []string, dest string) error {
	if e.Free == nil {
		return nil
	}
	var need uint64
	for _, d := range dirs {
		need += treeSize(d)
	}
	at := dest
	for {
		if _, err := os.Stat(at); err == nil || at == "/" || at == "." {
			break
		}
		at = filepath.Dir(at)
	}
	free, err := e.Free(at)
	if err != nil {
		return nil // can't tell: the copy itself will say
	}
	if need+need/10 > free {
		return fmt.Errorf("the backup needs %s and %s has %s free: make room on the Storage page first", size(need), dest, size(free))
	}
	return nil
}

func treeSize(dir string) uint64 {
	var n uint64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrPermission) {
				return fs.SkipDir
			}
			return nil
		}
		if fi, err := d.Info(); err == nil && fi.Mode().IsRegular() {
			n += uint64(fi.Size())
		}
		return nil
	})
	return n
}

func size(b uint64) string {
	if b >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	}
	return fmt.Sprintf("%d MB", (b+(1<<20)-1)>>20)
}

// DiskFree is the space unprivileged files may still use on dir's disk.
func DiskFree(dir string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}
