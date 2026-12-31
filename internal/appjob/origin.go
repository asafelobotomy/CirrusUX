package appjob

import (
	"errors"
	"fmt"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/store"
)

// origin is where a job's definition comes from: the built-in catalogue
// (Source "") or a signed envelope from a CirrusStore source.
type origin struct {
	Source string
	Serial int64
	Signed *store.Signed
}

// resolve finds the definition a request runs with:
//   - a signed definition it carries, verified here against the sources
//     root trusts, and never older than the one installed from that source;
//   - for a rollback, the definition the previous version ran with;
//   - otherwise the definition the app was installed with, or the built-in
//     catalogue's.
func (e *Env) resolve(r Request) (catalogue.App, origin, error) {
	rec, err := e.record(r.App)
	hasRec := err == nil
	if r.Definition != nil {
		if r.Source == store.Own {
			return e.ownApp(r, rec, hasRec)
		}
		if hasRec && rec.Source == store.Own {
			return catalogue.App{}, origin{}, fmt.Errorf("%s is an app of your own: remove it before installing another in its place", rec.Name)
		}
		src, ok := e.source(r.Source)
		if !ok {
			return catalogue.App{}, origin{}, fmt.Errorf("%s isn't a CirrusStore source this server trusts", r.Source)
		}
		var min int64
		switch {
		case !hasRec:
		case rec.Source == r.Source:
			min = rec.Serial
		case (rec.Source == "" || rec.Source == store.BuiltIn) && src.Official:
			// A built-in app takes its newer definitions from the official source.
		default:
			return catalogue.App{}, origin{}, fmt.Errorf("%s didn't come from %s: an installed app keeps its source. Remove it first to install that one", rec.Name, r.Source)
		}
		// Nor older than any this server has run from that source, installed
		// now or not: a removed app can't come back as an old definition.
		min = max(min, e.seenSerial(r.Source, r.App))
		a, err := src.OpenApp(r.App, *r.Definition, e.Now(), min)
		if err != nil {
			return catalogue.App{}, origin{}, err
		}
		if b, taken := e.find(r.App); taken && !src.Official {
			// Only the official source may bring a newer definition of a
			// built-in app; the gateway lists any other as unavailable.
			return catalogue.App{}, origin{}, fmt.Errorf("CirrusUX has an app with the id %s already (%s): the source %s can't replace it", b.ID, b.Name, r.Source)
		}
		return scoped(a.Def, r.Source), origin{Source: r.Source, Serial: a.Serial, Signed: r.Definition}, nil
	}
	if r.Action == "install" && r.Source != "" && r.Source != store.BuiltIn {
		return catalogue.App{}, origin{}, fmt.Errorf("an app from %s needs its signed definition", r.Source)
	}
	if !hasRec {
		return e.builtIn(r.App)
	}
	if r.Action == "update" && rec.PreviousTag != "" && r.Tag == rec.PreviousTag && r.Digest == rec.PreviousDigest {
		return e.recorded(r.App, rec.PreviousSource, rec.PreviousSerial, rec.PreviousDefinition)
	}
	return e.recorded(r.App, rec.Source, rec.Serial, rec.Definition)
}

// ownApp is a definition the owner wrote: taken only when root allows it,
// and never in the place of an app from a catalogue.
func (e *Env) ownApp(r Request, rec Record, hasRec bool) (catalogue.App, origin, error) {
	none := func(err error) (catalogue.App, origin, error) { return catalogue.App{}, origin{}, err }
	if !e.OwnApps {
		return none(errors.New("this server doesn't take apps of your own: root turns them on with APPS_OWN=yes (docs/APPS.md)"))
	}
	if b, ok := e.find(r.App); ok {
		return none(fmt.Errorf("CirrusUX has an app with the id %s already (%s): pick another name", b.ID, b.Name))
	}
	var min int64
	if hasRec {
		if rec.Source != store.Own {
			return none(fmt.Errorf("%s came from a catalogue: its definition can't be replaced with one of your own", rec.Name))
		}
		min = rec.Serial
	}
	a, err := store.OpenOwn(r.App, *r.Definition, min)
	if err != nil {
		return none(err)
	}
	return scoped(a.Def, store.Own), origin{Source: store.Own, Serial: a.Serial, Signed: r.Definition}, nil
}

// recorded is a definition a record kept, or the built-in one if it kept
// none (the app came from the built-in catalogue).
func (e *Env) recorded(id, source string, serial int64, f *store.Signed) (catalogue.App, origin, error) {
	if f == nil {
		return e.builtIn(id)
	}
	a, err := store.Recorded(id, *f)
	return scoped(a.Def, source), origin{Source: source, Serial: serial, Signed: f}, err
}

func (e *Env) builtIn(id string) (catalogue.App, origin, error) {
	app, ok := e.find(id)
	if !ok {
		return app, origin{}, fmt.Errorf("no app %q in the catalogue", id)
	}
	return app, origin{}, nil
}

func (e *Env) source(name string) (store.Source, bool) {
	for _, s := range e.Sources {
		if s.Name == name {
			return s, true
		}
	}
	return store.Source{}, false
}

// installedApp is the definition an installed app runs with now.
func (e *Env) installedApp(rec Record) (catalogue.App, error) {
	app, _, err := e.recorded(rec.App, rec.Source, rec.Serial, rec.Definition)
	return app, err
}

// scoped keeps a shared network within its source. The official catalogue's
// apps (and the built-in ones) share "media" among themselves; an app from
// another source, or one of the owner's own, that names "media" gets a
// network of that source's, so it can't join theirs just by asking.
func scoped(a catalogue.App, source string) catalogue.App {
	if a.Network != "" && source != "" && source != store.BuiltIn && source != store.Official {
		a.Network = source + "." + a.Network
	}
	return a
}
