package passwords

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/fsutil"
)

// Setting up without a terminal: the owner signs in on Proton's own page,
// ticks the vaults, and the server makes its token itself. For those
// minutes it is signed in to the whole account, so cirrusux-passwords-setup
// .service has the same three parts and limits as a copy: Prepare as root,
// Connect as an account of its own with everything in memory, and Connected
// as root, which seals the token. However it ends, it signs out.

// SetupUnit is that sign-in.
const SetupUnit = "cirrusux-passwords-setup.service"

// SetupRunDir is its own folder, in memory.
const SetupRunDir = "/run/cirrusux-passwords-setup"

// ExtraFile is where the extra password waits, for root only and in memory,
// until Prepare hands it over.
const ExtraFile = "/run/cirrusux-passwords-extra"

const (
	progressFile = "progress.json"
	choiceFile   = "choice"
	extraFile    = "extra"
	oldFile      = "old"
	signinFile   = "signin.json" // in Dir: how the last one ended
	// How long someone has to sign in, and then to choose.
	signinWait = 10 * time.Minute
	chooseWait = 10 * time.Minute
)

// The steps of a sign-in, as the panel shows them.
const (
	StepStarting = "starting"
	StepOpen     = "open"   // waiting for someone to sign in at URL
	StepChoose   = "choose" // waiting for a choice of Vaults
	StepSaving   = "saving"
	StepDone     = "done"
	StepFailed   = "failed"
)

// Progress is where a sign-in stands. It never holds a secret, and is kept
// in memory only while it has a link or names in it.
type Progress struct {
	Step   string   `json:"step,omitempty"`
	URL    string   `json:"url,omitempty"`
	Vaults []string `json:"vaults,omitempty"`
	// Copied are the places in Vaults of those the last sign-in chose.
	Copied []int  `json:"copied,omitempty"`
	Error  string `json:"error,omitempty"`
	// Note is something the owner should do in Proton, when it is done.
	Note string `json:"note,omitempty"`
}

// signinURL is a page of Proton's to sign in at. Only plain characters: it
// is shown as a link.
var signinURL = regexp.MustCompile(`https://([a-z0-9-]+\.)*proton\.me/[A-Za-z0-9/_.~?&=%#:+,;@!*-]+`)

var madeToken = regexp.MustCompile(`pst_[A-Za-z0-9_.+/=-]+::[A-Za-z0-9_.+/=-]+`)

// ChoiceRe is a choice of vaults: their places in the list, from 0.
var ChoiceRe = regexp.MustCompile(`^[0-9]{1,3}(,[0-9]{1,3}){0,199}$`)

// Connect is the middle part, without rights. A cancelled ctx (the unit
// being stopped) ends it, signed out.
func (f *Fetcher) Connect(ctx context.Context) error {
	note, err := f.connect(ctx)
	p := Progress{Step: StepDone, Note: note}
	if err != nil {
		os.Remove(filepath.Join(f.Run, handedFile))
		p = Progress{Step: StepFailed, Error: err.Error(), Note: note}
	}
	return errors.Join(err, f.progress(p))
}

func (f *Fetcher) progress(p Progress) error {
	return fsutil.WriteJSON(filepath.Join(f.Run, progressFile), p, 0o600)
}

func (f *Fetcher) connect(ctx context.Context) (note string, err error) {
	extra := f.take(extraFile)
	var old made
	_ = json.Unmarshal([]byte(f.take(oldFile)), &old) // there may be none
	f.setEnv()
	defer func() {
		// Also when it was stopped halfway: the sign-in reaches everything.
		out, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if _, _, lerr := f.tool(out, nil, "logout"); lerr != nil && f.signedIn {
			note = strings.TrimSpace(note + " The server couldn't sign out of Proton. End its session in your Proton account's settings, under Security.")
		}
	}()
	if err := f.signin(ctx, extra); err != nil {
		return "", err
	}
	vaults, err := f.vaults(ctx)
	if err != nil {
		return "", err
	}
	ask := Progress{Step: StepChoose}
	for i, v := range vaults {
		ask.Vaults = append(ask.Vaults, oneLine(v.name))
		if v.share != "" && slices.Contains(old.Shares, v.share) {
			ask.Copied = append(ask.Copied, i)
		}
	}
	if err := f.progress(ask); err != nil {
		return "", err
	}
	chosen, err := f.choice(ctx, vaults)
	if err != nil {
		return "", err
	}
	if err := f.progress(Progress{Step: StepSaving}); err != nil {
		return "", err
	}
	return f.makeToken(ctx, chosen, old.Name)
}

// take reads a file root handed over, and deletes it. One that can't be
// read yet is still being written.
func (f *Fetcher) take(name string) string {
	p := filepath.Join(f.Run, name)
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	os.Remove(p)
	return string(b)
}

// signin starts Proton's tool, shows the page it names, and waits until the
// owner has signed in there. Their password never comes here.
func (f *Fetcher) signin(ctx context.Context, extra string) error {
	ctx, cancel := context.WithTimeout(ctx, signinWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.Tool, "login")
	cmd.Env, cmd.Dir, cmd.WaitDelay = f.env, f.Run, 5*time.Second
	if extra != "" {
		f.hide = append(f.hide, extra)
		cmd.Env = append([]string{"PROTON_PASS_EXTRA_PASSWORD=" + extra}, f.env...)
	}
	w := &urlWatcher{found: func(u string) { _ = f.progress(Progress{Step: StepOpen, URL: u}) }}
	cmd.Stdout, cmd.Stderr = w, w
	err := cmd.Run()
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return errors.New("nobody signed in within 10 minutes")
	case ctx.Err() != nil:
		return errCancelled
	case err != nil && strings.Contains(strings.ToLower(w.text()), "extra password"):
		return errors.New("Proton Pass asks for its extra password, or it was wrong. Start again and enter it")
	case err != nil:
		return fmt.Errorf("signing in to Proton Pass: %s", cmp.Or(f.clean(w.text()), err.Error()))
	}
	f.signedIn = true
	return nil
}

var errCancelled = errors.New("it was cancelled")

// choice waits for the panel's choice, which root puts in the folder.
func (f *Fetcher) choice(ctx context.Context, vaults []vault) ([]vault, error) {
	ctx, cancel := context.WithTimeout(ctx, chooseWait)
	defer cancel()
	tick := time.NewTicker(300 * time.Millisecond)
	defer tick.Stop()
	for {
		if said := f.take(choiceFile); said != "" {
			var out []vault
			seen := map[int]bool{}
			for _, word := range strings.Split(said, ",") {
				var i int
				if _, err := fmt.Sscanf(word, "%d", &i); err != nil || i < 0 || i >= len(vaults) || seen[i] {
					return nil, errors.New("the choice doesn't fit the list of vaults. Start again")
				}
				seen[i] = true
				out = append(out, vaults[i])
			}
			return out, nil
		}
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, errors.New("no vaults were chosen within 10 minutes")
			}
			return nil, errCancelled
		case <-tick.C:
		}
	}
}

// makeToken makes a token that can only read the chosen vaults, and leaves
// it for root. One that didn't work out is deleted again, and so is the one
// it replaces.
func (f *Fetcher) makeToken(ctx context.Context, chosen []vault, old string) (note string, err error) {
	name := "cirrusux-" + f.Now().UTC().Format("20060102-150405")
	defer func() {
		if err != nil {
			clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
			defer cancel()
			if !f.deleteToken(clean, name) {
				note = "Delete the token " + name + " in Proton Pass, if it is there."
			}
		}
	}()
	out, said, err := f.tool(ctx, nil, "pat", "create", "--name", name, "--expiration", "1y")
	token := madeToken.FindString(string(out) + "\n" + said)
	if token != "" {
		f.hide = append(f.hide, token)
	}
	if err != nil {
		return "", fmt.Errorf("making the token: %v", err)
	}
	if token, err = Token(token); err != nil {
		return "", errors.New("Proton's tool gave the token in a way CirrusUX doesn't know")
	}
	for i, v := range chosen {
		if _, _, err := f.tool(ctx, nil, "pat", "access", "grant", "--personal-access-token-name", name, "--role", "viewer", v.args); err != nil {
			return "", fmt.Errorf("letting the token read vault %d of %d: %v", i+1, len(chosen), err)
		}
	}
	m := made{Token: token, Name: name}
	for _, v := range chosen {
		if v.share != "" {
			m.Shares = append(m.Shares, v.share)
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(f.Run, handedFile), b, 0o600); err != nil {
		return "", err
	}
	if ctx.Err() != nil {
		return "", errCancelled
	}
	if old != "" && !f.deleteToken(ctx, old) {
		note = "The token from before, " + old + ", still works. Delete it in Proton Pass."
	}
	return note, nil
}

// made is the new token on its way to root, or, without the token itself,
// the one it replaces.
type made struct {
	Token  string   `json:"token,omitempty"`
	Name   string   `json:"name"`
	Shares []string `json:"shares,omitempty"`
}

var tokenNameRe = regexp.MustCompile(`^cirrusux-[0-9]{8}-[0-9]{6}$`)

// deleteToken deletes the token with this name, and says whether it could.
func (f *Fetcher) deleteToken(ctx context.Context, name string) bool {
	out, _, err := f.tool(ctx, nil, "pat", "list", "--output=json")
	var list any
	if err != nil || json.Unmarshal(out, &list) != nil {
		return false
	}
	id := idOf(list, name)
	if !shareRe.MatchString(id) {
		return false
	}
	_, _, err = f.tool(ctx, nil, "pat", "delete", "--personal-access-token-id="+id)
	return err == nil
}

// idOf looks for the entry with this name: how Proton's tool wraps its list
// isn't documented.
func idOf(v any, name string) string {
	switch v := v.(type) {
	case []any:
		for _, x := range v {
			if id := idOf(x, name); id != "" {
				return id
			}
		}
	case map[string]any:
		if v["name"] == name {
			for _, k := range []string{"id", "personal_access_token_id", "pat_id", "token_id"} {
				if id, ok := v[k].(string); ok {
					return id
				}
			}
		}
		for _, x := range v {
			if id := idOf(x, name); id != "" {
				return id
			}
		}
	}
	return ""
}

// urlWatcher keeps what the tool says and tells of the first page of
// Proton's in it, once its line is whole.
type urlWatcher struct {
	mu    sync.Mutex
	b     bytes.Buffer
	told  bool
	found func(string)
}

func (w *urlWatcher) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.b.Len() < 1<<20 {
		w.b.Write(p)
	}
	if whole := bytes.LastIndexAny(w.b.Bytes(), "\n\r"); !w.told && whole >= 0 {
		if u := signinURL.Find(w.b.Bytes()[:whole]); u != nil {
			w.told = true
			w.found(string(u))
		}
	}
	return len(p), nil
}

func (w *urlWatcher) text() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

// readHanded reads a small file the unprivileged part left.
func readHanded(path string, v any) error {
	f, err := openPlain(path, 1<<20)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
