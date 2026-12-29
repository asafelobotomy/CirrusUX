package agent

import (
	"context"
	"errors"
	"testing"
)

// A refusal reaches the panel in the helper's own words, without how the
// helper was run.
func TestAccountRefusalInPlainWords(t *testing.T) {
	a := &Agent{}
	said := "exit status 1 cirrusux-helper: account-lock: alice is the only admin who can log in; locking it would shut everyone out"
	helper := func(string, ...string) ([]string, error) { return nil, errors.New(said) }
	_, err := a.accountAction(context.Background(), command{Action: "account_lock", Args: map[string]string{"user": "alice"}}, helper)
	if err == nil || err.Error() != "alice is the only admin who can log in; locking it would shut everyone out" {
		t.Errorf("got %v", err)
	}
	for in, want := range map[string]string{
		"exit status 1 cirrusux-helper: no account named bob": "no account named bob",
		"signal: killed": "signal: killed",
	} {
		if got := helperWords("account-lock", errors.New(in)); got.Error() != want {
			t.Errorf("%q: got %q", in, got)
		}
	}
	if helperWords("account-lock", nil) != nil {
		t.Error("no error stays none")
	}
}
