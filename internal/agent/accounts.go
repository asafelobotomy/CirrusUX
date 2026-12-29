package agent

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"cirrusux/internal/access"
	"cirrusux/internal/helperapi"
)

// accountAction checks an account change again and passes it to the
// helper, which checks it a third time against the server's own files.
// A key travels as base64url, so the helper gets one plain word.
func (a *Agent) accountAction(ctx context.Context, c command, run func(string, ...string) ([]string, error)) ([]string, error) {
	helper := func(sub string, args ...string) ([]string, error) {
		out, err := run(sub, args...)
		return out, helperWords(sub, err)
	}
	user := c.Args["user"]
	if !access.UserRe.MatchString(user) {
		return nil, fmt.Errorf("bad account name %q", user)
	}
	switch c.Action {
	case "ssh_key_add":
		line, _, err := access.NewKeyLine(c.Args["key"])
		if err != nil {
			return nil, err
		}
		return helper(helperapi.CmdSSHKeyAdd, user, base64.RawURLEncoding.EncodeToString([]byte(line)))
	case "ssh_key_remove":
		if !access.FingerprintRe.MatchString(c.Args["fingerprint"]) {
			return nil, fmt.Errorf("bad fingerprint")
		}
		return helper(helperapi.CmdSSHKeyRemove, user, c.Args["fingerprint"])
	case "account_lock":
		return helper(helperapi.CmdAccountLock, user)
	case "account_unlock":
		return helper(helperapi.CmdAccountUnlock, user)
	case "account_create":
		if c.Args["role"] != "user" && c.Args["role"] != "admin" {
			return nil, fmt.Errorf("role must be user or admin")
		}
		return helper(helperapi.CmdAccountCreate, user, c.Args["role"])
	case "account_remove":
		return helper(helperapi.CmdAccountRemove, user)
	}
	return nil, fmt.Errorf("unknown action %q", c.Action)
}

var helperExitRe = regexp.MustCompile(`^exit status \d+ cirrusux-helper: `)

// helperWords keeps what the helper said of a refusal and drops how it was
// run: "alice is the only admin who can log in…", not "exit status 1
// cirrusux-helper: account-lock: alice is…". A person reads it in the panel.
func helperWords(sub string, err error) error {
	if err == nil {
		return nil
	}
	said := err.Error()
	if loc := helperExitRe.FindStringIndex(said); loc != nil {
		return errors.New(strings.TrimPrefix(said[loc[1]:], sub+": "))
	}
	return err
}
