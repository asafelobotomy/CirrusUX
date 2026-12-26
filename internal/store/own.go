package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"cirrusux/internal/catalogue"
)

// PackOwn puts the owner's own definition in an envelope, so that a request
// and an install's record carry it as they carry a signed one. It has no
// signature: only a server whose root allows own apps takes it.
func PackOwn(def catalogue.App, serial int64) (Signed, error) {
	raw, err := json.Marshal(def)
	if err != nil {
		return Signed{}, err
	}
	b, err := json.Marshal(Envelope{Source: Own, Serial: serial, App: raw})
	if err != nil {
		return Signed{}, err
	}
	if len(b) > MaxApp {
		return Signed{}, fmt.Errorf("the definition is larger than %d KB", MaxApp>>10)
	}
	return Signed{Data: b}, nil
}

// OpenOwn reads such an envelope, with every check a signed definition
// gets but the signature and the expiry.
func OpenOwn(id string, f Signed, minSerial int64) (App, error) {
	if len(f.Data) > MaxApp {
		return App{}, fmt.Errorf("%s: definition larger than %d bytes", id, MaxApp)
	}
	a, err := Recorded(id, f)
	switch {
	case err != nil:
		return App{}, err
	case a.Source != Own || f.Sig != "":
		return App{}, errors.New("not a definition of your own")
	case !a.Expires.Equal(time.Time{}):
		return App{}, errors.New("a definition of your own doesn't expire")
	case a.Serial < 1 || a.Serial < minSerial:
		return App{}, fmt.Errorf("%w: serial %d, have %d", ErrReplay, a.Serial, minSerial)
	}
	return a, nil
}
