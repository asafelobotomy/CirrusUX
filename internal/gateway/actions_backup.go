package gateway

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"cirrusux/internal/offsite"
	"cirrusux/internal/passwords"
	"cirrusux/internal/restore"
	"cirrusux/internal/snapshot"
)

// Copies of the backups in a second place, and opening a backup again
// (docs/BACKUPS.md). The gateway checks the shape of what is asked; the
// helper checks all of it again.

func init() {
	actionSpecs["backup_copy_set"] = actionSpec{
		label: func(a map[string]string) string {
			s, _ := copySettings(a)
			return "Set backups to be copied to " + s.Where()
		},
		check: func(a map[string]string, snap *snapshot.Snapshot) error {
			s, err := copySettings(a)
			if err != nil {
				return err
			}
			return s.Check()
		},
		secret: func(a map[string]string, key string) (string, error) {
			s, _ := copySettings(a)
			key = strings.TrimSpace(key)
			return key, offsite.Request{Settings: s, Secret: key}.Check()
		},
	}
	actionSpecs["backup_copy_off"] = actionSpec{
		label: func(map[string]string) string { return "Stopped copying backups to a second place" },
		check: checkCopying,
	}
	actionSpecs["backup_copy_now"] = actionSpec{
		label: func(map[string]string) string { return "Started copying the backups to their second place" },
		check: checkCopying,
	}
	actionSpecs["backup_check"] = actionSpec{
		label:  func(a map[string]string) string { return "Started checking the backup " + a["file"] },
		check:  checkBackupFile,
		secret: ageKey,
	}
	actionSpecs["app_restore"] = actionSpec{
		label: func(a map[string]string) string {
			return "Started restoring " + appName(a["app"]) + " from " + a["file"]
		},
		check: func(a map[string]string, snap *snapshot.Snapshot) error {
			if err := checkInstalled(a, snap); err != nil {
				return err
			}
			return checkBackupFile(a, snap)
		},
		secret: ageKey,
	}
}

func init() {
	actionSpecs["passwords_set"] = actionSpec{
		label:  func(map[string]string) string { return "Set Proton Pass to be copied to the server" },
		check:  canCopyPasswords,
		secret: func(_ map[string]string, token string) (string, error) { return passwords.Token(token) },
	}
	actionSpecs["passwords_signin"] = actionSpec{
		label:  func(map[string]string) string { return "Started signing {server} in to Proton Pass" },
		check:  canCopyPasswords,
		secret: func(_ map[string]string, extra string) (string, error) { return passwords.Extra(extra) },
	}
	// Its answer has the link to sign in at and the vaults' names. It stays
	// in memory: what is only read is never saved or logged.
	actionSpecs["passwords_progress"] = actionSpec{
		label:    func(map[string]string) string { return "Asked how the sign-in to Proton Pass is getting on" },
		check:    canCopyPasswords,
		readOnly: true,
	}
	actionSpecs["passwords_choose"] = actionSpec{
		label: func(a map[string]string) string {
			return "Chose " + count(strings.Count(a["options"], ",")+1, "Proton Pass vault", "Proton Pass vaults") + " to copy to the server"
		},
		check: func(a map[string]string, snap *snapshot.Snapshot) error {
			if !passwords.ChoiceRe.MatchString(a["options"]) {
				return errors.New("choose at least one vault")
			}
			return canCopyPasswords(a, snap)
		},
	}
	actionSpecs["passwords_cancel"] = actionSpec{
		label: func(map[string]string) string { return "Stopped signing in to Proton Pass" },
		check: canCopyPasswords,
	}
	actionSpecs["passwords_off"] = actionSpec{
		label: func(map[string]string) string { return "Stopped copying Proton Pass" },
		check: checkPasswords,
	}
	actionSpecs["passwords_now"] = actionSpec{
		label: func(map[string]string) string { return "Started copying Proton Pass" },
		check: checkPasswords,
	}
}

func canCopyPasswords(_ map[string]string, snap *snapshot.Snapshot) error {
	if snap == nil || snap.Backups.Passwords == nil {
		return errors.New("the server can't copy a password manager yet: run cirrusux-setup apply backup on it")
	}
	return nil
}

func checkPasswords(_ map[string]string, snap *snapshot.Snapshot) error {
	if snap == nil || snap.Backups.Passwords == nil || !snap.Backups.Passwords.On {
		return errors.New("no password manager is copied yet")
	}
	return nil
}

func copySettings(a map[string]string) (offsite.Settings, error) {
	keep, err := strconv.Atoi(a["keep"])
	if err != nil {
		return offsite.Settings{}, errors.New("say how many copies to keep: a number, or 0 for all")
	}
	port := 0
	if a["port"] != "" {
		if port, err = strconv.Atoi(a["port"]); err != nil {
			return offsite.Settings{}, errors.New("the port must be a number")
		}
	}
	return offsite.Settings{Kind: a["mode"], Host: a["name"], Port: port, User: a["user"], Endpoint: strings.TrimSuffix(a["url"], "/"),
		Region: a["region"], Bucket: a["bucket"], AccessKey: a["key"], Folder: a["file"], Keep: keep}, nil
}

func checkCopying(_ map[string]string, snap *snapshot.Snapshot) error {
	if snap == nil || snap.Backups.Copy == nil {
		return errors.New("backups aren't copied anywhere yet")
	}
	return nil
}

func checkBackupFile(a map[string]string, snap *snapshot.Snapshot) error {
	if !restore.FileRe.MatchString(a["file"]) {
		return errors.New("only an encrypted backup can be opened here")
	}
	if snap == nil || !slices.ContainsFunc(snap.Backups.Files, func(f snapshot.BackupFile) bool { return f.Name == a["file"] }) {
		return errors.New("that backup isn't on the server")
	}
	return nil
}

func ageKey(_ map[string]string, key string) (string, error) { return restore.Key(key) }
