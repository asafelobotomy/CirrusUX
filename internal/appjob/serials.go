package appjob

import (
	"encoding/json"
	"os"
	"path/filepath"

	"cirrusux/internal/fsutil"
	"cirrusux/internal/store"
)

// The newest definition this server has run of each app, by source, in
// SerialsDir/<source>.json (root's). An install's record holds the serial
// while the app is installed; this outlives a removal, so that an older
// signed definition, still within its dates, can't be handed over as a
// fresh install later.

func (e *Env) serialsFile(source string) string {
	return filepath.Join(e.SerialsDir, source+".json")
}

func (e *Env) serials(source string) map[string]int64 {
	m := map[string]int64{}
	if e.SerialsDir == "" || !store.ValidName(source) {
		return m
	}
	if b, err := os.ReadFile(e.serialsFile(source)); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// seenSerial is the newest serial of app run from source; 0 for none.
func (e *Env) seenSerial(source, app string) int64 { return e.serials(source)[app] }

// sawSerial remembers that app ran at serial from source. Signed sources
// only: the built-in catalogue and the owner's own apps have no serials
// anyone could replay.
func (e *Env) sawSerial(source, app string, serial int64) {
	if e.SerialsDir == "" || !store.ValidName(source) || source == store.Own || source == store.BuiltIn || serial < 1 {
		return
	}
	m := e.serials(source)
	if m[app] >= serial {
		return
	}
	m[app] = serial
	if err := os.MkdirAll(e.SerialsDir, 0o700); err == nil {
		_ = fsutil.WriteJSON(e.serialsFile(source), m, 0o600)
	}
}
