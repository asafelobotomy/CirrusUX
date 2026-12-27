package passwords

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"cirrusux/internal/fsutil"
)

// The parts of a sign-in (connect.go) that run as root.

// Prepare readies the newest tool, and hands over the extra password and
// the name and vaults of the token to replace.
func (st Store) Prepare(ctx context.Context, get Get, extraAt, run string) error {
	err := st.prepare(ctx, get, extraAt, run)
	if err != nil {
		_ = fsutil.WriteJSON(filepath.Join(run, progressFile), Progress{Step: StepFailed, Error: err.Error()}, 0o600)
	}
	return err
}

func (st Store) prepare(ctx context.Context, get Get, extraAt, run string) error {
	extra, _ := os.ReadFile(extraAt)
	defer clear(extra)
	if err := os.Remove(extraAt); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := st.fetchTool(ctx, get); err != nil {
		return err
	}
	if len(extra) > 0 {
		if err := handOver(filepath.Join(run, extraFile), run, extra); err != nil {
			return err
		}
	}
	s := st.state()
	if s == nil || !tokenNameRe.MatchString(s.TokenName) {
		return nil
	}
	old, err := json.Marshal(made{Name: s.TokenName, Shares: s.Shares})
	if err != nil {
		return err
	}
	return handOver(filepath.Join(run, oldFile), run, old)
}

// Connected seals the token a sign-in made, and notes how it ended. It says
// whether there is a new token to make a copy with.
func (st Store) Connected(unseal func() (Box, error), run string) (bool, error) {
	p := st.read(run)
	var m made
	err := readHanded(filepath.Join(run, handedFile), &m)
	switch {
	case p.Step == StepFailed:
		// It says why.
	case p.Step != StepDone || err != nil:
		p = Progress{Step: StepFailed, Error: "it was stopped before the end"}
	default:
		if err := st.sealMade(unseal, m); err != nil {
			p = Progress{Step: StepFailed, Error: err.Error(), Note: "Delete the token " + oneLine(m.Name) + " in Proton Pass."}
		}
	}
	if err := os.MkdirAll(st.Dir, 0o700); err != nil {
		return false, err
	}
	p.URL, p.Vaults, p.Copied = "", nil, nil // never to a disk
	return p.Step == StepDone, fsutil.WriteJSON(st.file(signinFile), p, 0o600)
}

func (st Store) sealMade(unseal func() (Box, error), m made) error {
	token, err := Token(m.Token)
	if err != nil || !tokenNameRe.MatchString(m.Name) {
		return errors.New("the token didn't arrive whole")
	}
	box, err := unseal()
	if err != nil {
		return err
	}
	m.Token = token
	m.Shares = slices.DeleteFunc(m.Shares, func(id string) bool { return !shareRe.MatchString(id) })
	return st.set(box, m)
}

// read is what the unprivileged part says, checked and cut to plain lines.
func (st Store) read(run string) Progress {
	var p Progress
	if readHanded(filepath.Join(run, progressFile), &p) != nil {
		return Progress{Step: StepStarting}
	}
	if u := signinURL.FindString(p.URL); u != p.URL || len(u) > 4000 {
		p.URL = ""
	}
	if len(p.Vaults) > 1000 {
		p.Vaults = p.Vaults[:1000]
	}
	for i, v := range p.Vaults {
		p.Vaults[i] = oneLine(v)
	}
	p.Copied = slices.DeleteFunc(p.Copied, func(i int) bool { return i < 0 || i >= len(p.Vaults) })
	p.Step, p.Error, p.Note = oneLine(p.Step), oneLine(p.Error), oneLine(p.Note)
	return p
}

// Progress is where a sign-in stands, or how the last one ended.
func (st Store) Progress(running bool, run string) Progress {
	if running {
		p := st.read(run)
		if p.Step == StepDone {
			p.Step = StepSaving // it isn't sealed yet
		}
		return p
	}
	var p Progress
	_ = readHanded(st.file(signinFile), &p)
	return p
}

// Forget drops how the last sign-in ended, before a new one.
func (st Store) Forget() error {
	if err := os.Remove(st.file(signinFile)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Choose hands the choice of vaults over.
func (st Store) Choose(choice, run string) error {
	if !ChoiceRe.MatchString(choice) {
		return errors.New("choose at least one vault")
	}
	if st.read(run).Step != StepChoose {
		return errors.New("there is nothing to choose now. Start again")
	}
	if err := handOver(filepath.Join(run, choiceFile), run, []byte(choice)); err != nil {
		return fmt.Errorf("the choice was made already: %v", err)
	}
	return nil
}

// Signin is what the agent leaves to start a sign-in.
type Signin struct {
	Extra string `json:"extra,omitempty"`
}

// Extra checks an extra password. Its error never quotes it.
func Extra(typed string) (string, error) {
	if len(typed) > 1000 {
		return "", errors.New("the extra password is too long")
	}
	for _, r := range typed {
		if r < ' ' || r == 0x7f {
			return "", errors.New("the extra password can't have a line break in it")
		}
	}
	return typed, nil
}
