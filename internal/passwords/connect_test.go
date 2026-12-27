package passwords

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/fsutil"
)

// The stand-in for signing in: $MODE in its folder makes it misbehave. As
// with the real one, a vault's share ID is another than a token sees, and
// its vault ID the same.
const loginTool = `#!/bin/sh
here=$(dirname "$0")
d=$(cat "$here/mode" 2>/dev/null)
echo "$*" >> "$here/calls"
case "$1 $2" in
"login ")
	[ "$d" = extra ] && { echo "Wrong extra password $PROTON_PASS_EXTRA_PASSWORD" >&2; exit 1; }
	printf 'See https://example.com/ first. Open https://account.proton.me/desktop/login?app=pass'
	sleep 0.1
	echo '#payload=a_b-c and sign in'
	[ "$d" = waits ] && exec sleep 60
	exit 0 ;;
"logout ") [ "$d" = stuck ] && exit 1; exit 0 ;;
"vault list") echo '{"vaults":[{"name":"Personal","share_id":"SHARE-OWNER==","vault_id":"VAULT-ONE=="},{"name":"--Work"},{"name":"Bank"}]}' ;;
"pat create") echo "Created. PROTON_PASS_PERSONAL_ACCESS_TOKEN=pst_abcdefghijklmnop::hush-hush"; touch "$here/made" ;;
"pat access") [ "$d" = nogrant ] && { echo "no pst_abcdefghijklmnop::hush-hush" >&2; exit 1; }; exit 0 ;;
"pat list") n=$(sed -n 's/^pat create --name \(cirrusux-[0-9-]*\) .*/\1/p' "$here/calls" | tail -1)
	echo '{"data":{"pats":[{"id":"NEWTOKENID","name":"'$n'"},{"id":"OLDTOKENID","name":"cirrusux-20251227-033000"}]}}' ;;
"pat delete") exit 0 ;;
*) exit 2 ;;
esac
`

func (r *rig) signin(mode, extra, choice string, stopAt string) (Progress, bool) {
	r.t.Helper()
	os.RemoveAll(r.run)
	os.MkdirAll(r.run, 0o700)
	os.MkdirAll(r.ToolDir, 0o755)
	at := filepath.Join(filepath.Dir(r.run), "extra")
	os.WriteFile(at, []byte(extra), 0o600)
	os.WriteFile(filepath.Join(r.ToolDir, "mode"), []byte(mode), 0o600)
	os.Remove(filepath.Join(r.ToolDir, "calls"))
	if err := r.Prepare(context.Background(), r.get, at, r.run); err != nil {
		r.t.Fatal(err)
	}
	if _, err := os.Stat(at); err == nil {
		r.t.Error("the extra password still waits")
	}
	if err := os.WriteFile(r.Tool(), []byte(loginTool), 0o755); err != nil {
		r.t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ended := make(chan struct{})
	f := &Fetcher{Tool: r.Tool(), Run: r.run, Now: r.Now}
	go func() { _ = f.Connect(ctx); close(ended) }()
	chosen := false
	for {
		select {
		case <-ended:
			ok, err := r.Connected(unseal, r.run)
			if err != nil {
				r.t.Fatal(err)
			}
			return r.Progress(false, r.run), ok
		case <-time.After(20 * time.Millisecond):
		}
		p := r.Progress(true, r.run)
		if p.Step == StepOpen && p.URL != "https://account.proton.me/desktop/login?app=pass#payload=a_b-c" {
			r.t.Errorf("link %q", p.URL)
		}
		if p.Step == stopAt {
			cancel()
		} else if p.Step == StepChoose && !chosen {
			if strings.Join(p.Vaults, "|") != "Personal|--Work|Bank" {
				r.t.Errorf("%q", p.Vaults)
			}
			if got := fmt.Sprint(p.Copied); r.copied != "" && got != r.copied {
				r.t.Errorf("copied so far: %s, want %s", got, r.copied)
			}
			if err := r.Choose(choice, r.run); err != nil {
				r.t.Fatal(err)
			}
			chosen = true
		}
	}
}

func (r *rig) calls() string {
	b, _ := os.ReadFile(filepath.Join(r.ToolDir, "calls"))
	return string(b)
}

func TestSigningInMakesATokenForTheChosenVaults(t *testing.T) {
	r := newRig(t)
	p, ok := r.signin("", "", "0,1", "")
	if !ok || p.Step != StepDone || p.Note != "" || !r.Status().On {
		t.Fatalf("%v %+v", ok, p)
	}
	got, err := box{}.ReadFile(r.file(tokenFile), tokenName)
	if err != nil || string(got) != "pst_abcdefghijklmnop::hush-hush" {
		t.Errorf("%q %v", got, err)
	}
	c := r.calls()
	for _, want := range []string{"--role viewer --share-id=SHARE-OWNER==\n", "--role viewer --vault-name=--Work\n", "--expiration 1y\n"} {
		if !strings.Contains(c, want) {
			t.Errorf("no %q in %s", want, c)
		}
	}
	if strings.Contains(c, "Bank") || strings.Contains(c, "pat delete") || !strings.HasSuffix(c, "logout\n") {
		t.Errorf("calls: %s", c)
	}
	if b, _ := os.ReadFile(r.file(signinFile)); strings.Contains(string(b), "Personal") || strings.Contains(string(b), "https") {
		t.Errorf("on the disk: %s", b)
	}
	// The next one replaces that token, and says so if it can't. It knows
	// which vaults were chosen, by their IDs only.
	s := r.state()
	if strings.Join(s.Chosen, "|") != "VAULT-ONE==" {
		t.Errorf("chosen %q", s.Chosen)
	}
	r.copied = "[0]"
	r.at = r.at.Add(time.Hour)
	if p, ok := r.signin("", "", "2", ""); !ok || !strings.Contains(p.Note, s.TokenName) {
		t.Errorf("%+v", p)
	}
	r.copied = "[]"
	s = r.state()
	s.TokenName = "cirrusux-20251227-033000"
	writeState(t, r, s)
	r.at = r.at.Add(time.Hour)
	if p, ok := r.signin("", "", "2", ""); !ok || p.Note != "" || !strings.Contains(r.calls(), "--personal-access-token-id=OLDTOKENID") {
		t.Errorf("%+v %s", p, r.calls())
	}
}

func TestASignInThatFailsSignsOutAndLeavesNoToken(t *testing.T) {
	r := newRig(t)
	for _, c := range []struct{ mode, extra, choice, stopAt, want string }{
		{"extra", "hush-extra", "0", "", "extra password"},
		{"waits", "", "0", StepOpen, "cancelled"},
		{"", "", "0", StepChoose, "cancelled"},
		{"", "", "0,7", "", "doesn't fit"},
		{"nogrant", "", "0", "", "read vault 1 of 1: no …"},
	} {
		p, ok := r.signin(c.mode, c.extra, c.choice, c.stopAt)
		if ok || p.Step != StepFailed || !strings.Contains(p.Error, c.want) || strings.Contains(p.Error, "hush") {
			t.Errorf("%+v: %+v", c, p)
		}
		calls := r.calls()
		if !strings.HasSuffix(calls, "logout\n") {
			t.Errorf("%+v: still signed in: %s", c, calls)
		}
		if made := strings.Contains(calls, "pat create"); made != strings.Contains(calls, "--personal-access-token-id=NEWTOKENID") {
			t.Errorf("%+v: a token was left: %s", c, calls)
		}
	}
	if r.Status().On {
		t.Error("it is on")
	}
	if p, ok := r.signin("stuck", "", "0", ""); !ok || !strings.Contains(p.Note, "couldn't sign out") {
		t.Errorf("%+v", p)
	}
}

func TestChoicesAndExtraPasswords(t *testing.T) {
	r := newRig(t)
	os.MkdirAll(r.run, 0o700)
	for _, bad := range []string{"", "a", "0,", "0 1", "-1", "0;1"} {
		if r.Choose(bad, r.run) == nil {
			t.Errorf("%q was taken", bad)
		}
	}
	if err := r.Choose("0", r.run); err == nil {
		t.Error("a choice was taken with nothing to choose")
	}
	if _, err := Extra("a\nb"); err == nil {
		t.Error("two lines")
	}
	if got, err := Extra(" spaces stay "); err != nil || got != " spaces stay " {
		t.Error(got, err)
	}
	os.WriteFile(filepath.Join(r.run, progressFile), []byte(`{"step":"open","url":"https://proton.me.example.com/x"}`), 0o600)
	if p := r.Progress(true, r.run); p.URL != "" {
		t.Errorf("a link to elsewhere: %s", p.URL)
	}
}

func writeState(t *testing.T, r *rig, s *state) {
	t.Helper()
	if err := fsutil.WriteJSON(r.file(stateFile), s, 0o600); err != nil {
		t.Fatal(err)
	}
}

// What the sign-in chose is what the token's copies are measured against,
// though the two see other share IDs.
func TestAChosenVaultThatIsGoneIsTold(t *testing.T) {
	r := newRig(t)
	if _, ok := r.signin("", "", "0", ""); !ok {
		t.Fatal("no token")
	}
	os.RemoveAll(r.ToolDir) // back to the stand-in for copying
	if s := r.once(""); !s.Last.OK || s.Last.Shrunk != 0 {
		t.Fatalf("%+v", s.Last)
	}
	s := r.state()
	if n, _ := s.shrunk(map[string]int{}); n != 1 {
		t.Errorf("chosen %q, counted %v: %d told", s.Chosen, s.Counts, n)
	}
}

func TestCancellingAChangeKeepsTheToken(t *testing.T) {
	r := newRig(t)
	if _, ok := r.signin("", "", "0", ""); !ok {
		t.Fatal("no token")
	}
	read := func() string {
		a, _ := os.ReadFile(r.file(tokenFile))
		b, _ := os.ReadFile(r.file(stateFile))
		return string(a) + string(b)
	}
	before := read()
	r.at = r.at.Add(time.Hour)
	if p, ok := r.signin("", "", "1", StepChoose); ok || !strings.Contains(p.Error, "cancelled") || strings.Contains(r.calls(), "pat ") {
		t.Errorf("%+v %s", p, r.calls())
	}
	if read() != before {
		t.Error("the token or its state changed")
	}
}
