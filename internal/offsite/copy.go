package offsite

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"cirrusux/internal/fsutil"
)

// remote is the name rclone knows the other place by; its settings are in
// the environment, never on the command line, where any user could read them.
const remote = "copy"

func (st Store) environment(s Settings) ([]string, error) {
	set := map[string]string{}
	switch s.Kind {
	case SFTP:
		key, err := st.readSecret(keyFile)
		if err != nil {
			return nil, fmt.Errorf("the copy's SSH key can't be used: %w", err)
		}
		// rclone wants it on one line, each line's end written as \n.
		pem := strings.ReplaceAll(strings.TrimSpace(string(key)), "\n", `\n`)
		set = map[string]string{"TYPE": "sftp", "HOST": s.Host, "PORT": strconv.Itoa(s.Port), "USER": s.User,
			"KEY_PEM": pem, "KNOWN_HOSTS_FILE": st.file(hostsFile),
			// No commands are run there: the account may be SFTP only.
			"DISABLE_HASHCHECK": "true", "SHELL_TYPE": "none"}
	case S3:
		secret, err := st.readSecret(secretFile)
		if err != nil {
			return nil, fmt.Errorf("the secret access key can't be used (fill in the copy's settings again): %w", err)
		}
		set = map[string]string{"TYPE": "s3", "PROVIDER": "Other", "ENV_AUTH": "false", "ENDPOINT": s.Endpoint, "REGION": s.Region,
			"ACCESS_KEY_ID": s.AccessKey, "SECRET_ACCESS_KEY": string(secret), "NO_CHECK_BUCKET": "true"}
	}
	env := []string{"RCLONE_CONFIG=/dev/null"}
	for k, v := range set {
		env = append(env, "RCLONE_CONFIG_"+strings.ToUpper(remote)+"_"+k+"="+v)
	}
	return env, nil
}

func (s Settings) path(name string) string {
	if s.Kind == S3 {
		return remote + ":" + path.Join(s.Bucket, s.Folder, name)
	}
	return remote + ":" + path.Join(s.Folder, name)
}

const suffix = ".tar.zst.age"

// archive says whether a name is a finished, encrypted backup of this
// server. Nothing else is ever sent there, or deleted there.
func archive(name, prefix string) bool {
	return prefix != "" && strings.HasPrefix(name, prefix) && strings.HasSuffix(name, suffix) && !strings.Contains(name, "/")
}

type entry struct {
	Name string
	Size int64
}

func newestFirst(list []entry) {
	// The names carry the date and time, so they sort by age.
	slices.SortFunc(list, func(a, b entry) int { return strings.Compare(b.Name, a.Name) })
}

func local(dir, prefix string) ([]entry, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []entry
	for _, f := range files {
		if fi, err := f.Info(); err == nil && fi.Mode().IsRegular() && archive(f.Name(), prefix) {
			out = append(out, entry{f.Name(), fi.Size()})
		}
	}
	newestFirst(out)
	return out, nil
}

// Copy sends the backups the other place doesn't have yet, checks that each
// arrived whole, and then deletes the oldest there beyond Keep. It records
// how it went, a failure in plain words (Recorded). With no settings it
// does nothing.
func (st Store) Copy(ctx context.Context, dir, prefix string, say func(string)) error {
	s := st.Settings()
	if s == nil {
		return nil
	}
	last := Last{Start: st.Now()}
	err := st.copy(ctx, *s, dir, prefix, &last, say)
	last.End, last.OK = st.Now(), err == nil
	if err != nil {
		last.Error = plain(err.Error(), *s)
	}
	werr := fsutil.WriteJSON(st.file(lastFile), last, 0o600)
	if err != nil && werr == nil {
		return recorded{err}
	}
	return cmp.Or(err, werr)
}

func (st Store) copy(ctx context.Context, s Settings, dir, prefix string, last *Last, say func(string)) error {
	env, err := st.environment(s)
	if err != nil {
		return err
	}
	rclone := func(args ...string) ([]byte, error) {
		return st.Run(ctx, env, "rclone", append([]string{"--retries", "2", "--low-level-retries", "5", "--contimeout", "20s", "--timeout", "2m"}, args...)...)
	}
	have, err := local(dir, prefix)
	if err != nil {
		return err
	}
	if len(have) == 0 {
		return errors.New("there is no encrypted backup to copy yet")
	}
	// A bucket needs no folders made; mkdir there would try to make the
	// bucket itself.
	if s.Kind == SFTP {
		if _, err := rclone("mkdir", s.path("")); err != nil {
			return fmt.Errorf("reaching %s: %v", s.Where(), err)
		}
	}
	list := func() ([]entry, error) {
		out, err := rclone("lsjson", "--files-only", "--no-modtime", "--no-mimetype", s.path(""))
		if err != nil {
			// A bucket's folder that holds nothing yet doesn't exist.
			if s.Kind == S3 && strings.Contains(err.Error(), "directory not found") {
				return nil, nil
			}
			return nil, fmt.Errorf("reading %s: %v", s.Where(), err)
		}
		var all, ours []entry
		if err := json.Unmarshal(out, &all); err != nil {
			return nil, fmt.Errorf("reading %s: %v", s.Where(), err)
		}
		for _, e := range all {
			if archive(e.Name, prefix) {
				ours = append(ours, e)
			}
		}
		newestFirst(ours)
		return ours, nil
	}
	there, err := list()
	if err != nil {
		return err
	}
	if s.Keep > 0 {
		// Older ones would be deleted there again straight away.
		have = have[:min(len(have), s.Keep)]
		if len(there) >= s.Keep {
			oldest := there[s.Keep-1].Name
			have = slices.DeleteFunc(have, func(e entry) bool { return e.Name < oldest })
		}
	}
	for _, e := range have {
		if slices.Contains(there, e) {
			continue
		}
		say("copying " + e.Name)
		if _, err := rclone("copyto", "--ignore-times", filepath.Join(dir, e.Name), s.path(e.Name)); err != nil {
			return fmt.Errorf("copying %s: %v", e.Name, err)
		}
		last.Copied++
		last.Bytes += e.Size
	}
	if there, err = list(); err != nil {
		return err
	}
	last.Kept = len(there)
	for _, e := range have {
		if !slices.Contains(there, e) {
			return fmt.Errorf("%s didn't arrive whole", e.Name)
		}
	}
	// Only once the newer ones are safely there.
	for i := len(there) - 1; s.Keep > 0 && i >= s.Keep; i-- {
		if _, err := rclone("deletefile", s.path(there[i].Name)); err != nil {
			return fmt.Errorf("deleting the old copy %s: %v", there[i].Name, err)
		}
		say("deleted the old copy " + there[i].Name)
		last.Kept--
	}
	return nil
}

// RunTool is the real Run.
func RunTool(ctx context.Context, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), env...)
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("it took too long")
		}
		return nil, fmt.Errorf("%s", cmp.Or(lastLine(said.String()), err.Error()))
	}
	return out.Bytes(), nil
}

// rclone starts each line with the date, time and level.
var stampRe = regexp.MustCompile(`^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d (CRITICAL|ERROR|NOTICE|Failed)?\s*:?\s*`)

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	// S3 errors end with a line of request numbers; the reason is before it.
	if n := len(lines); n > 1 && strings.Contains(lines[n-1], "request id:") {
		lines = lines[:n-1]
	}
	l := stampRe.ReplaceAllString(strings.TrimSpace(lines[len(lines)-1]), "")
	if len(l) > 300 {
		l = l[:300] + "…"
	}
	return l
}
