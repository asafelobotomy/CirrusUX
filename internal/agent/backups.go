package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/offsite"
	"cirrusux/internal/passwords"
	"cirrusux/internal/restore"
	"cirrusux/internal/snapshot"
)

// collectBackups reads the archives, the last run, the next one, and the
// copies kept in a second place.
func (c *Collector) collectBackups(ctx context.Context, s *snapshot.Snapshot, now time.Time, errf func(string, ...any)) {
	var bl helperapi.BackupList
	if err := c.helper(ctx, helperapi.CmdBackupList, &bl); err != nil {
		errf("backup list: %v", err)
	}
	for _, f := range bl.Files {
		s.Backups.Files = append(s.Backups.Files, snapshot.BackupFile{
			Name: f.Name, At: time.Unix(f.MTime, 0), Bytes: f.Bytes, Encrypted: strings.HasSuffix(f.Name, ".age"),
		})
	}
	sort.Slice(s.Backups.Files, func(i, j int) bool { return s.Backups.Files[i].At.After(s.Backups.Files[j].At) })
	var bj helperapi.BackupLast
	if err := c.helper(ctx, helperapi.CmdBackupLast, &bj); err != nil {
		errf("backup journal: %v", err)
	}
	last, since := parseBackupJournal(bj.Lines, bj.Unit, now)
	s.Backups.LastRun = last
	if since.After(s.BootAt) {
		s.Backups.RunningSince = &since
	}
	if bj.Unit != "" {
		if w := nextWakes(ctx, []string{strings.TrimSuffix(bj.Unit, ".service") + ".timer"}, errf); len(w) > 0 {
			s.Backups.NextRun = &w[0].At
		}
	}
	if slices.Contains(s.Features, helperapi.ModCopy) {
		var st offsite.Status
		if err := c.helper(ctx, helperapi.CmdCopyStatus, &st); err != nil {
			errf("backup copy: %v", err)
		} else if st.Settings != nil {
			s.Backups.Copy = &st
		}
	}
	if slices.Contains(s.Features, helperapi.ModPasswords) {
		var st passwords.Status
		if err := c.helper(ctx, helperapi.CmdPasswordsStatus, &st); err != nil {
			errf("password copies: %v", err)
		} else {
			s.Backups.Passwords = &st
		}
	}
}

// backupAction runs the actions whose request may hold a secret: where the
// copies go, a password manager's token, checking a backup, and restoring
// an app. The secret goes to
// the helper in a file in memory (/run), never on a command line, and it is
// never logged.
func (a *Agent) backupAction(ctx context.Context, c command, helper func(string, ...string) ([]string, error)) ([]string, error) {
	switch c.Action {
	case "passwords_off":
		return helper(helperapi.CmdPasswordsOff)
	case "passwords_now":
		a.nudgeAwake(ctx)
		return helper(helperapi.CmdPasswordsNow)
	case "passwords_signin":
		extra, err := passwords.Extra(c.Secret)
		if err != nil {
			return nil, err
		}
		a.nudgeAwake(ctx)
		return a.withRequest(ctx, c.ID, passwords.Signin{Extra: extra}, helperapi.CmdPasswordsSignin, helper)
	case "passwords_progress":
		return helper(helperapi.CmdPasswordsProgress)
	case "passwords_choose":
		if !passwords.ChoiceRe.MatchString(c.Args["options"]) {
			return nil, errors.New("choose at least one vault")
		}
		return helper(helperapi.CmdPasswordsChoose, c.Args["options"])
	case "passwords_cancel":
		return helper(helperapi.CmdPasswordsCancel)
	case "passwords_set":
		token, err := passwords.Token(c.Secret)
		if err != nil {
			return nil, err
		}
		a.nudgeAwake(ctx)
		return a.withRequest(ctx, c.ID, passwords.Request{Token: token}, helperapi.CmdPasswordsSet, helper)
	case "backup_copy_off":
		return helper(helperapi.CmdCopyOff)
	case "backup_copy_now":
		a.nudgeAwake(ctx)
		return helper(helperapi.CmdCopyNow)
	case "backup_copy_set":
		keep, err := strconv.Atoi(c.Args["keep"])
		if err != nil {
			return nil, errors.New("keep must be a number")
		}
		port, _ := strconv.Atoi(c.Args["port"]) // 0 is refused for SFTP
		q := offsite.Request{Settings: offsite.Settings{Kind: c.Args["mode"], Host: c.Args["name"], Port: port, User: c.Args["user"],
			Endpoint: c.Args["url"], Region: c.Args["region"], Bucket: c.Args["bucket"], AccessKey: c.Args["key"], Folder: c.Args["file"], Keep: keep}, Secret: c.Secret}
		if err := q.Check(); err != nil {
			return nil, err
		}
		return a.withRequest(ctx, c.ID, q, helperapi.CmdCopySet, helper)
	}
	q := restore.Request{Job: c.ID, Action: restore.Check, File: c.Args["file"], Key: c.Secret}
	if c.Action == "app_restore" {
		q.Action, q.App = restore.App, c.Args["app"]
	}
	a.nudgeAwake(ctx)
	return a.withRequest(ctx, c.ID, q, helperapi.CmdBackupOpen, helper)
}

// withRequest leaves v for the helper under the job's name, and removes it
// if the helper never got to it.
func (a *Agent) withRequest(_ context.Context, job string, v any, sub string, helper func(string, ...string) ([]string, error)) ([]string, error) {
	if !helperapi.JobRe.MatchString(job) {
		return nil, fmt.Errorf("bad job %q", job)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(requestsDir, 0o700); err != nil {
		return nil, err
	}
	p := filepath.Join(requestsDir, job+".json")
	defer os.Remove(p)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		return nil, err
	}
	return helper(sub, job)
}
