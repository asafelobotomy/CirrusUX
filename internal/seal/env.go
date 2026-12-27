package seal

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"cirrusux/internal/envfile"
	"cirrusux/internal/fsutil"
)

// EnvNames are the settings that hold a secret, in gateway.env and
// agent.env. (router.env is read by a shell script, and setup locks it.) A
// proxy's address holds one when it has a password in it.
var EnvNames = []string{"CIRRUS_AGENT_TOKEN", "ASSISTANT_API_KEY", "HTTPS_PROXY", "HTTP_PROXY"}

var (
	envLine     = regexp.MustCompile(`^(\s*)([A-Z_]+)=(.*)$`)
	placeholder = regexp.MustCompile(`^<[^>]*>$`)
)

func secretSetting(name, value string) bool {
	if value == "" || Sealed(value) || placeholder.MatchString(value) {
		return false
	}
	for _, n := range EnvNames {
		if n == name {
			return !strings.HasSuffix(name, "_PROXY") || strings.Contains(value, "@")
		}
	}
	return false
}

func envValue(line string) (name, value string, ok bool) {
	m := envLine.FindStringSubmatch(line)
	if m == nil {
		return "", "", false
	}
	return m[2], envfile.Map(line)[m[2]], true
}

// EnvPlain are the settings of an env file whose secret isn't locked.
func EnvPlain(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range strings.Split(string(raw), "\n") {
		if n, v, ok := envValue(l); ok && secretSetting(n, v) {
			out = append(out, n)
		}
	}
	return out, nil
}

// EnvCopies are the dated copies setup kept of an env file.
func EnvCopies(path string) []string {
	list, _ := filepath.Glob(path + ".bak-*")
	return list
}

// LockEnv locks the secrets in an env file. Everything else in it stays as
// it is, comments, owner and mode included.
func (b *Box) LockEnv(path string) (locked []string, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(raw), "\n")
	for i, l := range lines {
		n, v, ok := envValue(l)
		if !ok || !secretSetting(n, v) {
			continue
		}
		text, err := b.Seal(n, v)
		if err != nil {
			return nil, err
		}
		lines[i], locked = n+"="+text, append(locked, n)
	}
	if len(locked) == 0 {
		return nil, nil
	}
	return locked, rewrite(path, strings.Join(lines, "\n"))
}

// OpenEnv is an env file's setting, opened if it is locked.
func (b *Box) OpenEnv(path, name string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return b.Open(name, envfile.Map(string(raw))[name])
}

// OpenEnviron opens the locked settings of this process's environment.
func (b *Box) OpenEnviron() error {
	for _, n := range EnvNames {
		v := os.Getenv(n)
		if !Sealed(v) {
			continue
		}
		s, err := b.Open(n, v)
		if err != nil {
			return err
		}
		if err := os.Setenv(n, s); err != nil {
			return err
		}
	}
	return nil
}

// UnlockFile writes a file's secrets back plain, for a release from before
// they were locked. write makes of a secret what belongs in such a file.
func (b *Box) UnlockFile(path string, write func(string) string) (changed bool, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	text, err := b.OpenAll(string(raw), write)
	if err != nil || text == string(raw) {
		return false, err
	}
	return true, rewrite(path, text)
}

// rewrite replaces a file and keeps its owner and mode.
func rewrite(path, text string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return &os.PathError{Op: "rewrite", Path: path, Err: syscall.EINVAL}
	}
	st, own := fi.Sys().(*syscall.Stat_t)
	return fsutil.WriteFileAs(path, []byte(text), fi.Mode().Perm(), func(f *os.File) error {
		if !own || os.Geteuid() != 0 {
			return nil
		}
		return f.Chown(int(st.Uid), int(st.Gid))
	})
}
