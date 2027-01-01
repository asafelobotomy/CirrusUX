// Package passwords keeps encrypted copies of what a password manager
// holds. It only ever reads there: a copy is for the day the password
// manager, or the account with it, is gone.
//
// Proton Pass is the one it knows. A run has three parts, which systemd
// starts one after the other in cirrusux-passwords.service:
//
//   - Open, as root: fetches Proton's tool if it isn't here, and hands the
//     access token over in memory (/run).
//   - Fetch, as an account that exists only while it runs and can write
//     nowhere else: signs in, reads, and encrypts with age to the owner's
//     public key.
//   - Keep, as root: files the encrypted copy and notes how it went.
//
// So nothing readable is written to a disk, root never handles a readable
// password, and Proton's tool never runs as root.
package passwords

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"cirrusux/internal/fsutil"
)

// Dir holds the sealed token, the copies and the last result, for root only.
const Dir = "/var/lib/cirrusux/passwords"

// ToolDir holds Proton's tool, where the account that runs it can read it.
// It isn't in the system backup: a run fetches it again when it's gone.
const ToolDir = "/var/cache/cirrusux-passwords"

// RunDir is the unit's own folder, in memory.
const RunDir = "/run/cirrusux-passwords"

// Unit makes a copy. It runs before each system backup, which takes the
// copy along.
const Unit = "cirrusux-passwords.service"

const (
	TokenFile = "token"
	// tokenName is bound into the sealed token.
	tokenName  = "proton-pass-token"
	stateFile  = "state.json" // its presence is what switches the unit on
	copiesDir  = "copies"
	handedFile = "token"
	copyFile   = "copy.age"
	resultFile = "result.json"
)

// Box seals and opens secrets (internal/seal).
type Box interface {
	WriteFile(path, name string, plain []byte) error
	ReadFile(path, name string) ([]byte, error)
}

// Last is how a run went.
type Last struct {
	End    time.Time `json:"end"`
	OK     bool      `json:"ok"`
	Items  int       `json:"items,omitempty"`
	Vaults int       `json:"vaults,omitempty"`
	Bytes  int64     `json:"bytes,omitempty"`
	// Missing says what the copy lacks, when it is otherwise good.
	Missing string `json:"missing,omitempty"`
	// Before is how many items the copy before had, when this one has far
	// fewer.
	Before int `json:"before,omitempty"`
	// Shrunk is how many vaults have far fewer items than in the copy
	// before, or are gone though they were chosen.
	Shrunk int    `json:"shrunk,omitempty"`
	Error  string `json:"error,omitempty"`
}

type state struct {
	Since time.Time `json:"since"`
	Last  *Last     `json:"last,omitempty"`
	// Good is the last run that made a copy.
	Good *Last `json:"good,omitempty"`
	// TokenName is the token's name in Proton, when a sign-in made it.
	TokenName string `json:"tokenName,omitempty"`
	// Chosen are the IDs of the vaults chosen then, never their names.
	Chosen []string `json:"chosen,omitempty"`
	// Counts are the items in each vault of the last good copy, by its ID.
	Counts map[string]int `json:"perVault,omitempty"`
	// Held are the copies from just before a vault shrank or was dropped.
	Held []string `json:"held,omitempty"`
}

// Status is what the panel shows: counts and times, never a name.
type Status struct {
	On bool `json:"on"`
	state
	// Copies are the ones on the server, also when it is off.
	Copies  int  `json:"copies"`
	Running bool `json:"running,omitempty"`
	// Keys are the public keys copies are locked to, so the panel can check
	// that the owner still has the other half.
	Keys []string `json:"keys,omitempty"`
}

// Request is what the agent leaves for the helper.
type Request struct {
	Token string `json:"token"`
}

var tokenRe = regexp.MustCompile(`^[\x21-\x7e]+$`)

// Token checks a pasted access token. Its error never quotes it.
func Token(pasted string) (string, error) {
	t := strings.TrimSpace(pasted)
	// Proton shows it as an environment variable too.
	t = strings.Trim(strings.TrimPrefix(strings.TrimPrefix(t, "export "), "PROTON_PASS_PERSONAL_ACCESS_TOKEN="), `"'`)
	if len(t) < 20 || len(t) > 4000 || !tokenRe.MatchString(t) {
		return "", errors.New("paste the whole access token: one line, without spaces")
	}
	return t, nil
}

// ParseRequest reads and checks a request the agent left.
func ParseRequest(b []byte) (Request, error) {
	var q Request
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if dec.Decode(&q) != nil {
		return q, errors.New("the request can't be read") // never quote it
	}
	var err error
	q.Token, err = Token(q.Token)
	return q, err
}

// Store is the folder, for the parts that run as root.
type Store struct {
	Dir     string
	ToolDir string
	Now     func() time.Time
}

func (st Store) file(name ...string) string {
	return filepath.Join(append([]string{st.Dir}, name...)...)
}

func (st Store) state() *state {
	b, err := os.ReadFile(st.file(stateFile))
	if err != nil {
		return nil
	}
	s := &state{}
	_ = json.Unmarshal(b, s) // a damaged one still means it is on
	return s
}

// Status reads what the panel shows.
func (st Store) Status() Status {
	out := Status{Copies: len(st.copies())}
	if s := st.state(); s != nil {
		out.On, out.state = true, *s
		out.Chosen, out.Counts, out.Held = nil, nil, nil // for the server only
	}
	return out
}

// Set seals a token and switches copying on. The tool is fetched anew by
// the next run, so a new token also brings Proton's newest tool.
func (st Store) Set(box Box, q Request) error {
	if err := os.RemoveAll(st.ToolDir); err != nil {
		return err
	}
	return st.set(box, made{Token: q.Token})
}

func (st Store) set(box Box, m made) error {
	if err := os.MkdirAll(st.Dir, 0o700); err != nil {
		return err
	}
	if err := box.WriteFile(st.file(TokenFile), tokenName, []byte(m.Token)); err != nil {
		return fmt.Errorf("sealing the token: %v", err)
	}
	s := st.state()
	if s == nil {
		s = &state{Since: st.Now()}
	}
	s.Last, s.TokenName, s.Chosen = nil, m.Name, m.Chosen // the last run was with the old token
	return fsutil.WriteJSON(st.file(stateFile), s, 0o600)
}

// Off forgets the token and the tool. The copies stay.
func (st Store) Off() error {
	for _, f := range []string{st.file(TokenFile), st.file(stateFile), st.file(signinFile), st.ToolDir} {
		if err := os.RemoveAll(f); err != nil {
			return err
		}
	}
	return nil
}

// Open is the first part of a run, as root: it readies the tool and leaves
// the token in run, the unit's own folder in memory, for the account that
// owns that folder. What goes wrong is left there too, for Keep.
func (st Store) Open(ctx context.Context, unseal func() (Box, error), get Get, run string) error {
	err := st.open(ctx, unseal, get, run)
	if err != nil {
		_ = writeResult(run, result{Last: Last{Error: err.Error()}})
	}
	return err
}

func (st Store) open(ctx context.Context, unseal func() (Box, error), get Get, run string) error {
	box, err := unseal()
	if err != nil {
		return err
	}
	if err := st.installTool(ctx, get); err != nil {
		return err
	}
	token, err := box.ReadFile(st.file(TokenFile), tokenName)
	if err != nil {
		return errors.New("the saved token can't be opened. Enter it again")
	}
	defer clear(token)
	return handOver(filepath.Join(run, handedFile), run, token)
}
