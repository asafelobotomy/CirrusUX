package appjob

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"cirrusux/internal/applink"
	"cirrusux/internal/catalogue"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/store"
)

// The download apps work together only once each knows the others' address
// and API key. After a job, the app it was for is linked with those
// installed already (internal/applink), whichever came first. A link that
// can't be made never fails the job: the app runs, and every later update or
// change of settings of either side tries again.

// Links is how the apps are linked; without a File they aren't.
type Links struct {
	File string // remembers the links made (root's)
	HTTP *http.Client
	// Pause is the wait between tries; 0 is two seconds.
	Pause time.Duration
}

const (
	linkTime  = 10 * time.Minute
	linkTries = 5
	lockWait  = 3 * time.Second
)

// side is an installed app with a part in a link.
type side struct {
	applink.App
	rec    Record
	plan   catalogue.Plan
	config string // its config folder on the server
}

var (
	errNotLinked = errors.New("isn't an installed app of CirrusStore's") // never shown
	errBusy      = errors.New("the app is being changed")
)

// side reads an installed app. Only the apps of CirrusUX's own catalogue
// take part: another source's may have any app under these names.
func (e *Env) side(id string) (side, error) {
	rec, plan, err := e.restorePlan(id, false)
	s := side{rec: rec, plan: plan, App: applink.App{ID: id, Name: rec.Name}}
	if err != nil || plan.Network == "" || rec.Source != "" && rec.Source != store.BuiltIn && rec.Source != store.Official {
		return s, errNotLinked
	}
	main := plan.App.MainPort()
	s.URL = "http://" + e.hostAddr(plan, main)
	for _, p := range plan.Ports {
		if p.Name == main.Name {
			s.Port = p.Container
		}
	}
	for _, v := range plan.App.Volumes {
		if v.Name == "config" {
			s.config = rec.Options.OwnFolder(e.Host, id, v)
		}
	}
	b, err := readInside(s.config, applink.KeyFiles[id])
	if err != nil {
		return s, fmt.Errorf("%s's settings can't be read", s.Name)
	}
	if s.Key = applink.Key(id, b); s.Key == "" {
		return s, fmt.Errorf("%s has no API key", s.Name)
	}
	return s, nil
}

// readInside reads a file an app keeps in its folder. The app can put
// anything there, so no link is followed out of it, and only a plain file
// of a sensible size is read.
func readInside(folder, name string) ([]byte, error) {
	dir, err := os.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	f, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0) // a pipe would wait for ever
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return nil, errors.Join(errors.New("not a file"), err)
	}
	return io.ReadAll(io.LimitReader(f, 4<<20))
}

// link links the app of a finished job with the others, or takes its links
// away when it was removed, and adds to the job's detail what it did.
func (e *Env) link(ctx context.Context, st *Status, action string) {
	id := st.App
	pairs := applink.Pairs(id)
	if e.Links.File == "" || len(pairs) == 0 || action != "remove" && !e.installed(id) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, linkTime)
	defer cancel()
	// Two apps installed at once each see the other, whichever is later here.
	unlock, err := e.lockApp(".links")
	if err != nil {
		return
	}
	defer unlock()
	l := linker{e: e, c: applink.Client{HTTP: e.Links.HTTP}, made: e.madeLinks(), sides: map[string]side{}, failed: map[string]error{}}
	before := strings.Join(l.made, " ")
	detail := st.Detail
	if action == "remove" {
		l.unlink(ctx, id, pairs)
	} else {
		fresh := action != "update" && action != "configure" && action != "password" // newly here, or with its files from a backup
		if fresh {
			l.forget(id)
		}
		l.link(ctx, st, id, pairs, fresh)
	}
	if strings.Join(l.made, " ") != before {
		if err := fsutil.WriteJSON(e.Links.File, l.made, 0o600); err != nil {
			l.notes = append(l.notes, "The list of links couldn't be saved: "+err.Error())
		}
	}
	st.Detail = detail
	say := func(s string) {
		if st.Detail != "" {
			st.Detail += ". "
		}
		st.Detail += s
	}
	if len(l.linked) > 0 {
		say("Linked with " + strings.Join(l.linked, ", "))
	}
	for _, n := range slices.Sorted(maps.Keys(l.failed)) {
		if action == "remove" {
			say("Its link in " + n + " is still there: " + l.failed[n].Error())
		} else {
			say("Not linked with " + n + ": " + l.failed[n].Error())
		}
	}
	for _, n := range l.notes {
		say(n)
	}
}

func (e *Env) madeLinks() []string {
	var made []string
	if b, err := os.ReadFile(e.Links.File); err == nil {
		_ = json.Unmarshal(b, &made)
	}
	return made
}

// linker is the work on the links of one job.
type linker struct {
	e      *Env
	c      applink.Client
	made   []string // applink.Pair, as text
	sides  map[string]side
	linked []string         // names of the apps newly linked
	failed map[string]error // by the other app's name
	notes  []string
}

func (l *linker) has(p applink.Pair) bool { return slices.Contains(l.made, p.String()) }

func (l *linker) set(p applink.Pair, there bool) {
	l.made = slices.DeleteFunc(l.made, func(s string) bool { return s == p.String() })
	if there {
		l.made = append(l.made, p.String())
	}
}

func (l *linker) forget(id string) {
	for _, p := range applink.Pairs(id) {
		l.set(p, false)
	}
}

func other(p applink.Pair, id string) string {
	if p.Owner == id {
		return p.Target
	}
	return p.Owner
}

// try does one thing with an app that may be a moment from ready.
func (l *linker) try(ctx context.Context, do func() error) error {
	pause := l.e.Links.Pause
	if pause == 0 {
		pause = 2 * time.Second
	}
	for n := 1; ; n++ {
		err := do()
		if err == nil || errors.Is(err, errNotLinked) || n == linkTries {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(pause):
		}
	}
}

// open reads an app and, if it isn't the job's own, holds its lock: its
// settings are about to change. One that stays busy has a job of its own,
// which links it at its end.
func (l *linker) open(ctx context.Context, id string, own bool) (side, func(), error) {
	free := func() {}
	if !l.e.installed(id) {
		return side{}, free, errNotLinked
	}
	if !own {
		unlock, err := l.e.lockSoon(ctx, id, lockWait)
		if err != nil {
			return side{App: applink.App{Name: id}}, free, err
		}
		free = unlock
	}
	s, ok := l.sides[id]
	if ok {
		return s, free, nil
	}
	err := l.try(ctx, func() (err error) { s, err = l.e.side(id); return err })
	if err == nil {
		l.sides[id] = s
	}
	return s, free, err
}

// lockSoon is lockApp that gives up after a while.
func (e *Env) lockSoon(ctx context.Context, id string, wait time.Duration) (unlock func(), err error) {
	f, err := os.OpenFile(filepath.Join(e.StatusDir, id+".lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	for end := time.Now().Add(wait); ; time.Sleep(100 * time.Millisecond) {
		if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
			return func() { f.Close() }, nil
		}
		if ctx.Err() != nil || time.Now().After(end) {
			f.Close()
			return nil, errBusy
		}
	}
}

func (l *linker) link(ctx context.Context, st *Status, id string, pairs []applink.Pair, fresh bool) {
	me, _, err := l.open(ctx, id, true)
	if errors.Is(err, errNotLinked) {
		return
	}
	if err != nil {
		l.failed["the other apps"] = err
		return
	}
	l.e.step(st, "Linking "+me.Name+" with the other apps", "")
	if fresh {
		if err := l.folder(ctx, me); err != nil {
			l.notes = append(l.notes, "Its library folder isn't set: "+err.Error())
		}
	}
	var seerr []seerrLink
	for _, p := range pairs {
		o, free, err := l.open(ctx, other(p, id), false)
		if errors.Is(err, errNotLinked) || errors.Is(err, errBusy) {
			free()
			continue
		}
		owner, target := me, o
		if p.Target == id {
			owner, target = o, me
		}
		again := l.has(p)
		if err == nil && p.Owner == "seerr" {
			var lib applink.Library
			err = l.try(ctx, func() (err error) { lib, err = l.c.Library(ctx, target.App); return err })
			if err == nil && lib.Folder == "" && !again {
				err = fmt.Errorf("%s has no library folder yet. Add one there", target.Name)
			}
			if err == nil {
				// Written together: Seerr restarts for it.
				seerr = append(seerr, seerrLink{p, owner, target, lib, again, o.Name})
				defer free()
				continue
			}
		} else if err == nil {
			err = l.try(ctx, func() error { return l.c.Make(ctx, owner.App, target.App, again) })
		}
		free()
		l.did(p, o.Name, again, err)
	}
	if len(seerr) > 0 {
		err := l.e.editSeerr(ctx, seerr[0].owner, func(b []byte) ([]byte, error) {
			for _, s := range seerr {
				var err error
				if b, err = applink.SeerrSettings(b, s.target.App, s.lib, s.again); err != nil {
					return nil, err
				}
			}
			return b, nil
		})
		for _, s := range seerr {
			l.did(s.pair, s.other, s.again, err)
		}
	}
}

type seerrLink struct {
	pair          applink.Pair
	owner, target side
	lib           applink.Library
	again         bool
	other         string
}

func (l *linker) did(p applink.Pair, name string, again bool, err error) {
	if err != nil {
		l.failed[name] = err
		return
	}
	if !again {
		l.linked = append(l.linked, name)
	}
	l.set(p, true)
}

// unlink takes away the links others have to a removed app.
func (l *linker) unlink(ctx context.Context, id string, pairs []applink.Pair) {
	gone := applink.App{ID: id}
	for _, p := range pairs {
		if !l.has(p) {
			continue
		}
		l.set(p, false)
		if p.Owner == id && id != "prowlarr" {
			continue // it went with the app
		}
		o, free, err := l.open(ctx, other(p, id), false)
		if err == nil {
			err = l.try(ctx, func() error {
				switch {
				case id == "prowlarr":
					return l.c.DropIndexers(ctx, o.App)
				case p.Owner == "seerr":
					return l.e.editSeerr(ctx, o, func(b []byte) ([]byte, error) { return applink.SeerrWithout(b, id) })
				}
				return l.c.Undo(ctx, o.App, gone)
			})
		}
		free()
		if err != nil && !errors.Is(err, errNotLinked) {
			l.failed[o.Name] = err
		}
	}
}
