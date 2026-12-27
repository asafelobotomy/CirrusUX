package appjob

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/fsutil"
)

// The files an app is started from never hold its secrets, only a place for
// each: ${CIRRUS_SECRET_<name>}. The values come from the locked file in
// SecretsDir at the moment they are needed, through a file in RunDir, which
// is in memory, for root only, and gone once the app has started.
//
// Docker and Podman themselves write down what a container was started
// with, in their own folders for root only. That can't be helped from here.

// RunDir is where those files are for the moment they exist.
const RunDir = "/run/cirrusux-apps"

// HelperPath is the helper a Podman unit asks for its secrets. SELinux and
// the units' own checks need a full path.
const HelperPath = "/usr/local/sbin/cirrusux-helper"

const placePrefix = "CIRRUS_SECRET_"

// placeName is a secret's name as a variable. Its own name has no capitals,
// so a D for the dash can't make two names one.
func placeName(secret string) string { return placePrefix + strings.ReplaceAll(secret, "-", "D") }

var (
	composePlace = regexp.MustCompile(`\$\{(` + placePrefix + `[A-Za-z0-9_]+):\?[^}]*\}`)
	unitPlace    = regexp.MustCompile(`\$\{(` + placePrefix + `[A-Za-z0-9_]+)\}`)
)

// longestFirst are the secrets' names, those with a long value first, so a
// value that is part of another isn't taken for it.
func longestFirst(secrets map[string]string) []string {
	var names []string
	for n, v := range secrets {
		if catalogue.IsSecretValue(v) {
			names = append(names, n)
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(len(secrets[b])-len(secrets[a]), strings.Compare(a, b))
	})
	return names
}

// lockCompose takes the secrets out of a compose file. docker compose
// refuses to start the app by hand, rather than with an empty password.
func lockCompose(text string, secrets map[string]string) string {
	for _, n := range longestFirst(secrets) {
		text = strings.ReplaceAll(text, secrets[n], "${"+placeName(n)+":?start this app from CirrusUX}")
	}
	return text
}

// unlockCompose puts them back, for a release that writes them there.
func unlockCompose(text string, secrets map[string]string) (string, error) {
	return fillPlaces(composePlace, text, secrets)
}

func fillPlaces(re *regexp.Regexp, text string, secrets map[string]string) (string, error) {
	values := map[string]string{}
	for n, v := range secrets {
		values[placeName(n)] = v
	}
	var missing error
	out := re.ReplaceAllStringFunc(text, func(m string) string {
		name := re.FindStringSubmatch(m)[1]
		if values[name] == "" {
			missing = fmt.Errorf("the secret for %s is missing", name)
		}
		return values[name]
	})
	return out, missing
}

// placesIn are the variables a compose file wants, sorted.
func placesIn(text string) []string {
	var names []string
	for _, m := range composePlace.FindAllStringSubmatch(text, -1) {
		names = append(names, m[1])
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// In a unit, a variable that holds a secret is a comment, and the unit gets
// its value from a file the helper writes just before each start:
//
//	#secret Environment=DB_URL=postgres://app:${CIRRUS_SECRET_db}@db/app
const unitSecret = "#secret Environment="

// envFile is the file a container's secrets are in while it starts.
func envFile(runDir, box string) string { return filepath.Join(runDir, box+".env") }

func unitLines(box string) (container, service string) {
	file := envFile(RunDir, box)
	return "EnvironmentFile=" + file + "\n",
		"ExecStartPre=" + HelperPath + " app-env " + box + "\n" +
			"ExecStartPost=-/usr/bin/rm -f " + file + "\n" +
			"ExecStopPost=-/usr/bin/rm -f " + file + "\n"
}

// lockUnit takes the secrets out of a container's unit.
func lockUnit(box, text string, secrets map[string]string) string {
	names := longestFirst(secrets)
	container, service := unitLines(box)
	had := strings.Contains(text, container)
	found := false
	lines := strings.SplitAfter(text, "\n")
	for i, l := range lines {
		rest, ok := strings.CutPrefix(l, "Environment=")
		if !ok {
			continue
		}
		locked := rest
		for _, n := range names {
			locked = strings.ReplaceAll(locked, secrets[n], "${"+placeName(n)+"}")
		}
		if locked != rest {
			lines[i] = unitSecret + locked
			if !found && !had {
				lines[i] = container + lines[i]
			}
			found = true
		}
	}
	text = strings.Join(lines, "")
	if found && !had {
		text = strings.Replace(text, "\n[Service]\n", "\n[Service]\n"+service, 1)
	}
	return text
}

// unlockUnit puts them back.
func unlockUnit(box, text string, secrets map[string]string) (string, error) {
	container, service := unitLines(box)
	if !strings.Contains(text, container) {
		return text, nil
	}
	text = strings.Replace(text, container, "", 1)
	text = strings.Replace(text, service, "", 1)
	text = strings.ReplaceAll(text, unitSecret, "Environment=")
	return fillPlaces(unitPlace, text, secrets)
}

// envOfUnit is what a container's unit wants in its file: NAME=value lines, as
// they are, which is how podman reads them.
func envOfUnit(text string, secrets map[string]string) (string, error) {
	var out strings.Builder
	for l := range strings.Lines(text) {
		v, ok := strings.CutPrefix(l, unitSecret)
		if !ok {
			continue
		}
		v = strings.TrimSuffix(v, "\n")
		// The other way around from catalogue's unitQuote.
		if len(v) > 1 && strings.HasPrefix(v, `"`) {
			v = strings.NewReplacer(`\\`, `\`, `\"`, `"`).Replace(v[1 : len(v)-1])
		}
		v, err := fillPlaces(unitPlace, strings.ReplaceAll(v, "%%", "%"), secrets)
		if err != nil {
			return "", err
		}
		out.WriteString(v + "\n")
	}
	return out.String(), nil
}

// WriteUnitEnv writes the file a container's unit is about to read. box is
// the app's id, or <id>.<service> for a container beside it.
func (e *Env) WriteUnitEnv(unitDir, runDir, box string) error {
	id, _, _ := strings.Cut(box, ".")
	b, err := os.ReadFile(filepath.Join(unitDir, "cirrusux-"+box+".container"))
	if err != nil {
		return err
	}
	secrets, err := e.secrets(id)
	if err != nil {
		return err
	}
	text, err := envOfUnit(string(b), secrets)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		return err
	}
	return fsutil.WriteFile(envFile(runDir, box), []byte(text), 0o600)
}

// Relock rewrites everything of the apps' that holds a secret in the open:
// the secrets' own files, the files apps are started from, and the copies
// of those in the archive. With open it does the opposite, for a release
// from before secrets were locked. It returns what it changed.
func (e *Env) Relock(unitDir string, open bool) (changed []string, err error) {
	files, _ := filepath.Glob(filepath.Join(e.SecretsDir, "*.json"))
	all := map[string]map[string]string{}
	var errs []error
	for _, f := range files {
		id := strings.TrimSuffix(filepath.Base(f), ".json")
		s, err := e.secrets(id)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		all[id] = s
	}
	rewrite := func(file, id string) {
		text, err := os.ReadFile(file)
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		next := ""
		if err == nil {
			next, err = reworded(filepath.Base(file), string(text), all[id], open)
		}
		if err == nil && next != string(text) {
			if err = fsutil.WriteFile(file, []byte(next), 0o600); err == nil {
				changed = append(changed, file)
			}
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", file, err))
		}
	}
	folder := func(dir, id string) {
		units, _ := filepath.Glob(filepath.Join(dir, "cirrusux-*.container"))
		for _, f := range append(units, filepath.Join(dir, "compose.yml")) {
			rewrite(f, id)
		}
	}
	for id := range all {
		folder(filepath.Join(e.Host.AppsDir, id), id)
		if unitDir != "" {
			rewrite(filepath.Join(unitDir, "cirrusux-"+id+".container"), id)
			more, _ := filepath.Glob(filepath.Join(unitDir, "cirrusux-"+id+".*.container"))
			for _, f := range more {
				rewrite(f, id)
			}
		}
	}
	entries, _ := os.ReadDir(e.ArchiveDir)
	for _, d := range entries {
		// <id>-<when>; an id can hold a dash too, so the longest one wins.
		id := ""
		for have := range all {
			if strings.HasPrefix(d.Name(), have+"-") && len(have) > len(id) {
				id = have
			}
		}
		if id != "" && d.IsDir() {
			folder(filepath.Join(e.ArchiveDir, d.Name()), id)
		}
	}
	// The secrets themselves last: until then a stop halfway loses nothing.
	for id, s := range all {
		file := e.secretsFile(id)
		was, err := os.ReadFile(file)
		if err == nil && strings.Contains(string(was), `"sealed:1:`) != open {
			continue
		}
		if err == nil {
			if open {
				err = fsutil.WriteJSON(file, s, 0o600)
			} else {
				err = e.saveSecrets(id, s)
			}
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		changed = append(changed, file)
	}
	slices.Sort(changed)
	return changed, errors.Join(errs...)
}

// reworded is a file an app is started from with its secrets out, or in.
func reworded(name, text string, secrets map[string]string, open bool) (string, error) {
	box, unit := strings.CutSuffix(strings.TrimPrefix(name, "cirrusux-"), ".container")
	switch {
	case unit && open:
		return unlockUnit(box, text, secrets)
	case unit:
		return lockUnit(box, text, secrets), nil
	case open:
		return unlockCompose(text, secrets)
	}
	return lockCompose(text, secrets), nil
}
