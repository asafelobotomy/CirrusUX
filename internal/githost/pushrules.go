package githost

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Push rules: what a push may bring, checked by a pre-receive hook
// (prereceive.go) before anything is kept. Like protection they live in
// the repository's own config, so they move with a rename and come back
// with a restore. They guard pushes only: an import or a bring-in from
// elsewhere isn't checked.

// PushRules is one repository's rules.
type PushRules struct {
	// Secrets refuses a push that adds a file with a key or token in it.
	// On unless turned off.
	Secrets bool `json:"secrets"`
	// MaxFileMB refuses a new file larger than this many MiB; 0 is no limit.
	MaxFileMB int `json:"maxFileMB"`
	// Blocked are file names that may not be pushed, with * and ? as in
	// a shell: .env, *.pem.
	Blocked []string `json:"blocked"`
}

const (
	secretsKey = "cirrus.secrets"
	maxFileKey = "cirrus.maxfile"
	blockedKey = "cirrus.blocked"

	maxBlocked    = 20
	maxFileMBTop  = 4096
	allowSecrets  = "allow-secrets"
	hookSubcmd    = "git-hook"
	hookName      = "pre-receive"
	hooksDirName  = "hooks"
	secretBlobCap = 1 << 20
)

var blockedRe = regexp.MustCompile(`^[A-Za-z0-9._*?\[\]-]{1,100}$`)

// ValidPushRules checks rules before they are saved.
func ValidPushRules(r PushRules) error {
	if r.MaxFileMB < 0 || r.MaxFileMB > maxFileMBTop {
		return Errf(CodeSetting, "The largest file is a whole number of MiB from 0 to %d", maxFileMBTop)
	}
	if len(r.Blocked) > maxBlocked {
		return Errf(CodeSetting, "At most %d blocked file names", maxBlocked)
	}
	for _, b := range r.Blocked {
		if _, err := filepath.Match(b, "x"); err != nil || !blockedRe.MatchString(b) {
			return Errf(CodeSetting, "A blocked file name is letters, digits, dots, dashes, * and ?: %q isn't", b)
		}
	}
	return nil
}

// ParseBlocked splits a list of names written with spaces or commas.
func ParseBlocked(s string) []string {
	return append([]string{}, strings.FieldsFunc(s, func(c rune) bool { return c == ' ' || c == ',' || c == '\n' || c == '\t' })...)
}

// readPushRules reads rules through get, which answers a config key.
func readPushRules(get func(key string) string) PushRules {
	r := PushRules{Secrets: get(secretsKey) != "off", Blocked: []string{}}
	if n, err := strconv.Atoi(get(maxFileKey)); err == nil && n > 0 && n <= maxFileMBTop {
		r.MaxFileMB = n
	}
	for _, b := range ParseBlocked(get(blockedKey)) {
		if blockedRe.MatchString(b) && len(r.Blocked) < maxBlocked {
			r.Blocked = append(r.Blocked, b)
		}
	}
	return r
}

func (h *Host) pushRules(ctx context.Context, p string) PushRules {
	return readPushRules(func(key string) string {
		out, _ := h.run(ctx, p, 8192, "config", "--default", "", "--get", key)
		return strings.TrimSpace(string(out))
	})
}

// SetPushRules changes a repository's rules and returns the old ones.
func (h *Host) SetPushRules(ctx context.Context, name string, r PushRules) (PushRules, error) {
	if err := ValidPushRules(r); err != nil {
		return PushRules{}, err
	}
	if err := h.need(name); err != nil {
		return PushRules{}, err
	}
	unlock, err := h.lock(name)
	if err != nil {
		return PushRules{}, err
	}
	defer unlock()
	p := h.path(name)
	old := h.pushRules(ctx, p)
	secrets := "on"
	if !r.Secrets {
		secrets = "off"
	}
	for _, kv := range [][2]string{{secretsKey, secrets}, {maxFileKey, strconv.Itoa(r.MaxFileMB)}, {blockedKey, strings.Join(r.Blocked, " ")}} {
		if _, err := h.run(ctx, p, 4096, "config", kv[0], kv[1]); err != nil {
			return old, err
		}
	}
	return old, nil
}

// InstallHooks writes the folder git is pointed at for hooks when it
// serves a push: one pre-receive script that runs exe, the gateway's own
// program, as "git-hook pre-receive". It returns the folder.
func (h *Host) InstallHooks(exe string) (string, error) {
	dir := filepath.Join(h.home, hooksDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	script := "#!/bin/sh\n# Written by CirrusUX at each start. Checks a push against the repository's rules.\nexec '" +
		strings.ReplaceAll(exe, "'", `'\''`) + "' " + hookSubcmd + " " + hookName + "\n"
	h.programs = append(h.programs, exe)
	path := filepath.Join(dir, hookName)
	if old, err := os.ReadFile(path); err == nil && string(old) == script {
		return dir, nil
	}
	if err := os.WriteFile(path+".new", []byte(script), 0o700); err != nil {
		return "", err
	}
	return dir, os.Rename(path+".new", path)
}

// IsHookCall reports whether a program was started as a hook, and which.
func IsHookCall(args []string) (string, bool) {
	if len(args) == 3 && args[1] == hookSubcmd {
		return args[2], true
	}
	return "", false
}

// overSize says how large a file over the limit is, so that it never
// reads the same as the limit: tenths of a MiB, rounded down, and "just
// over" when even that is the limit's own number.
func overSize(size int64, limitMB int) string {
	tenths := size * 10 >> 20
	if tenths <= int64(limitMB)*10 {
		return fmt.Sprintf("just over %d MiB", limitMB)
	}
	return fmt.Sprintf("%d.%d MiB", tenths/10, tenths%10)
}
