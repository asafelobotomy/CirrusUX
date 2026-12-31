package store

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"cirrusux/internal/catalogue"
)

// Why a file was refused; wrapped with the details.
var (
	ErrSignature = errors.New("not signed by a key trusted for this source")
	ErrSource    = errors.New("signed for another source")
	ErrExpired   = errors.New("expired")
	ErrReplay    = errors.New("older than a version already seen")
)

// Size limits. An app's envelope travels inside the helper's 16 KB request,
// base64-encoded, so it is kept well under that.
const (
	MaxApp   = 8 << 10
	MaxIndex = 1 << 20
	MaxSig   = 256
)

var idRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`)

// Envelope is apps/<id>.json: one app definition, signed with the source's
// name, a serial that only goes up, and an expiry date.
type Envelope struct {
	Source  string          `json:"source"`
	Serial  int64           `json:"serial"`
	Expires time.Time       `json:"expires"`
	App     json.RawMessage `json:"app"`
}

// Index is index.json: what a source offers, signed the same way.
type Index struct {
	Source  string    `json:"source"`
	Serial  int64     `json:"serial"`
	Expires time.Time `json:"expires"`
	Apps    []Entry   `json:"apps"`
}

// Entry is one app in an index; Serial is its envelope's.
type Entry struct {
	ID     string `json:"id"`
	Serial int64  `json:"serial"`
	Name   string `json:"name"`
	Group  string `json:"group"`
	Icon   string `json:"icon,omitempty"`
	// MinVersion is the app definition's: the oldest CirrusUX that can
	// install it, so older panels can list it as unavailable without
	// reading its definition.
	MinVersion string `json:"minVersion,omitempty"`
}

// NeedsNewer is the version this entry asks for when this CirrusUX is older
// than that, else "".
func (e Entry) NeedsNewer() string {
	if catalogue.NeedsNewer(e.MinVersion) {
		return e.MinVersion
	}
	return ""
}

// Signed is a file with its .sig, as it travels from the gateway to the
// helper and as an install's record keeps it.
type Signed struct {
	Data []byte `json:"data"`
	Sig  string `json:"sig"`
}

// App is a verified envelope and its checked definition.
type App struct {
	Source  string
	Serial  int64
	Expires time.Time
	Def     catalogue.App
}

// verify checks the signature against every key the source trusts.
func (s Source) verify(data []byte, sigFile string) error {
	if len(sigFile) > MaxSig {
		return fmt.Errorf("%w: signature too long", ErrSignature)
	}
	sig, err := ParseSig([]byte(sigFile))
	if err != nil {
		return err
	}
	for _, k := range s.Keys {
		if ed25519.Verify(k.Pub, data, sig) {
			return nil
		}
	}
	if len(s.Keys) == 0 {
		return fmt.Errorf("%w: %s has no key", ErrSignature, s.Name)
	}
	return fmt.Errorf("%w (%s)", ErrSignature, s.Name)
}

// checkHeader is what an index and an envelope share.
func (s Source) checkHeader(source string, serial int64, expires, now time.Time, minSerial int64) error {
	switch {
	case source != s.Name:
		return fmt.Errorf("%w: says %q, came from %q", ErrSource, source, s.Name)
	case serial < 1:
		return errors.New("serial must be 1 or more")
	case expires.IsZero() || !now.Before(expires):
		return fmt.Errorf("%w on %s", ErrExpired, expires.UTC().Format(time.DateOnly))
	case serial < minSerial:
		return fmt.Errorf("%w: serial %d, have %d", ErrReplay, serial, minSerial)
	}
	return nil
}

// OpenApp verifies an app's envelope from source s: signature first, then
// the source, the expiry and the serial (at least minSerial; 0 for a first
// install), then the definition itself, which must be the app id. A
// definition for a newer CirrusUX gives a catalogue.ErrNeedsNewer, with the
// verified envelope's source, serial and expiry in the App (no Def): the
// signature and header checks above come first and are never skipped.
func (s Source) OpenApp(id string, f Signed, now time.Time, minSerial int64) (App, error) {
	if len(f.Data) > MaxApp {
		return App{}, fmt.Errorf("%s: envelope larger than %d bytes", id, MaxApp)
	}
	if err := s.verify(f.Data, f.Sig); err != nil {
		return App{}, fmt.Errorf("%s: %w", id, err)
	}
	var env Envelope
	if err := strict(f.Data, &env); err != nil {
		return App{}, fmt.Errorf("%s: envelope: %v", id, err)
	}
	if err := s.checkHeader(env.Source, env.Serial, env.Expires, now, minSerial); err != nil {
		return App{}, fmt.Errorf("%s: %w", id, err)
	}
	def, err := catalogue.Parse(env.App)
	if need, ok := catalogue.AsNeedsNewer(err); ok {
		return App{Source: env.Source, Serial: env.Serial, Expires: env.Expires}, need
	}
	if err != nil {
		return App{}, fmt.Errorf("%s: %v", id, err)
	}
	if def.ID != id {
		return App{}, fmt.Errorf("%s: the envelope holds %q", id, def.ID)
	}
	return App{Source: env.Source, Serial: env.Serial, Expires: env.Expires, Def: def}, nil
}

// OpenIndex verifies a source's index the same way.
func (s Source) OpenIndex(f Signed, now time.Time, minSerial int64) (Index, error) {
	if len(f.Data) > MaxIndex {
		return Index{}, fmt.Errorf("index larger than %d bytes", MaxIndex)
	}
	if err := s.verify(f.Data, f.Sig); err != nil {
		return Index{}, fmt.Errorf("index: %w", err)
	}
	// The signature has been checked. Unknown fields are allowed here, so a
	// field a newer CirrusUX adds to an entry doesn't hide the whole index
	// from older ones; everything this version reads is still checked below.
	var ix Index
	if err := decode(f.Data, &ix, false); err != nil {
		return Index{}, fmt.Errorf("index: %v", err)
	}
	// An app's envelope has the same header and a valid signature, so it
	// would read as an index with no apps. Only an index has "apps", and
	// only an envelope has "app".
	var kind struct {
		App  json.RawMessage `json:"app"`
		Apps json.RawMessage `json:"apps"`
	}
	if err := json.Unmarshal(f.Data, &kind); err != nil || kind.App != nil || kind.Apps == nil || ix.Apps == nil {
		return Index{}, errors.New("index: this is not an index (it is an app's file, or lists no apps)")
	}
	if err := s.checkHeader(ix.Source, ix.Serial, ix.Expires, now, minSerial); err != nil {
		return Index{}, fmt.Errorf("index: %w", err)
	}
	seen := map[string]bool{}
	for _, e := range ix.Apps {
		if !idRe.MatchString(e.ID) || seen[e.ID] || e.Serial < 1 {
			return Index{}, fmt.Errorf("index: app %q: a unique id and a serial", e.ID)
		}
		if e.MinVersion != "" && !catalogue.ValidVersion(e.MinVersion) {
			return Index{}, fmt.Errorf("index: app %q: minVersion %q: use X.Y.Z", e.ID, e.MinVersion)
		}
		seen[e.ID] = true
	}
	return ix, nil
}

// SealApp wraps a definition in an envelope for source, ready to sign. The
// definition is checked first, so a publisher can't sign a bad one.
func SealApp(source string, serial int64, expires time.Time, def []byte) ([]byte, catalogue.App, error) {
	app, err := catalogue.Parse(def)
	if err != nil {
		return nil, app, err
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, def); err != nil {
		return nil, app, err
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(Envelope{Source: source, Serial: serial, Expires: expires.UTC(), App: compact.Bytes()}); err != nil {
		return nil, app, err
	}
	if out.Len() > MaxApp {
		return nil, app, fmt.Errorf("%s: envelope larger than %d bytes", app.ID, MaxApp)
	}
	return out.Bytes(), app, nil
}

// strict decodes one JSON value, refusing unknown fields and trailing data.
func strict(b []byte, v any) error { return decode(b, v, true) }

func decode(b []byte, v any, refuseUnknown bool) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	if refuseUnknown {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing data")
	}
	return nil
}

// Recorded reads an envelope an install's record kept. The helper verified
// it when it installed the app and root wrote the record, so neither the
// signature nor the expiry is checked again: an installed app keeps
// working when its source drops it or goes away.
func Recorded(id string, f Signed) (App, error) {
	var env Envelope
	if err := strict(f.Data, &env); err != nil {
		return App{}, fmt.Errorf("%s: recorded definition: %v", id, err)
	}
	def, err := catalogue.Parse(env.App)
	if need, ok := catalogue.AsNeedsNewer(err); ok {
		return App{Source: env.Source, Serial: env.Serial, Expires: env.Expires}, need
	}
	if err != nil {
		return App{}, fmt.Errorf("%s: recorded definition: %v", id, err)
	}
	if def.ID != id {
		return App{}, fmt.Errorf("%s: the recorded definition holds %q", id, def.ID)
	}
	return App{Source: env.Source, Serial: env.Serial, Expires: env.Expires, Def: def}, nil
}
