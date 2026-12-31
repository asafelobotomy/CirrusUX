package catalogue

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"sort"
)

// Generated secrets. A variable's value may use {{secret:name}}: a long
// random value the server makes when the app is installed, keeps for as
// long as the app is there, and never sends to the panel, except a login's
// password, once. Every use of one
// name in an app gets the same value, so two of its variables (a database
// and the app that signs in to it) can share a password nobody chose.

// MaskedSecret stands for a secret wherever its value isn't known: the
// preview the gateway renders, and a check made before the first install.
const MaskedSecret = "********"

var (
	// {{tz}}, {{uid}}, {{gid}}, {{port:name}}, {{url:name}} or {{secret:name}}.
	placeRe = regexp.MustCompile(`\{\{([a-z]+)(?::([^{}]*))?\}\}`)
	// A secret's name.
	secretNameRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,30}$`)
	// A secret's value: what the server generates, and nothing a compose
	// file or a unit reads specially.
	secretValueRe = regexp.MustCompile(`^[A-Za-z0-9]{8,128}$`)
)

// IsSecretValue reports whether v looks like what the server generates.
func IsSecretValue(v string) bool { return secretValueRe.MatchString(v) }

// checkPlaceholders checks every {{…}} in a value.
func (a App) checkPlaceholders(value string) (bad string, ok bool) {
	for _, m := range placeRe.FindAllStringSubmatch(value, -1) {
		switch {
		case m[1] == "secret" && secretNameRe.MatchString(m[2]):
		case m[1] == "port" && a.hasPort(m[2]):
		case m[1] == "url" && len(a.Ports) > 0 && m[2] == a.MainPort().Name:
		case m[1] != "secret" && m[1] != "port" && m[2] == "" && m[0] == "{{"+m[1]+"}}" && slices.Contains([]string{"tz", "uid", "gid"}, m[1]):
		default:
			return m[0], false
		}
	}
	return "", true
}

// SecretNames are the secrets the definition's variables use, sorted.
func (a App) SecretNames() []string {
	seen := map[string]bool{}
	env := slices.Clone(a.Env)
	for _, s := range a.Services {
		env = append(env, s.Env...)
	}
	for _, e := range env {
		for _, m := range placeRe.FindAllStringSubmatch(e.Value, -1) {
			if m[1] == "secret" {
				seen[m[2]] = true
			}
		}
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// fill replaces the placeholders of a checked value. A secret the host
// didn't give (or gave in a shape nobody generates) shows masked.
func fill(value string, vars, secrets map[string]string) string {
	return placeRe.ReplaceAllStringFunc(value, func(m string) string {
		p := placeRe.FindStringSubmatch(m)
		if p[1] == "port" || p[1] == "url" {
			return vars[p[1]+":"+p[2]]
		}
		if p[1] != "secret" {
			return vars[p[1]]
		}
		if v := secrets[p[2]]; secretValueRe.MatchString(v) {
			return v
		}
		return MaskedSecret
	})
}

// Login is how the owner signs in to an app whose password the server
// makes. The app must read the password each time it starts, so that a new
// one can take its place.
type Login struct {
	User string `json:"user,omitempty"` // "" when it asks for a password only
	// Secret is the name of the generated secret that is the password.
	Secret string `json:"secret"`
	// Length is how long to make it, for an app that takes no more; 0 is
	// the usual length.
	Length int `json:"length,omitempty"`
}

const (
	secretLength   = 40
	loginLength    = 24 // it may have to be typed
	minLoginLength = 8
)

var loginUserRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)

func (a App) checkLogin() error {
	l := a.Login
	switch {
	case l == nil:
		return nil
	case !slices.Contains(a.SecretNames(), l.Secret):
		return fmt.Errorf("login: no variable uses {{secret:%s}}", l.Secret)
	case l.User != "" && !loginUserRe.MatchString(l.User):
		return fmt.Errorf("login: user %q: letters, digits and . _ @ -", l.User)
	case l.Length != 0 && (l.Length < minLoginLength || l.Length > secretLength):
		return fmt.Errorf("login: length %d to %d", minLoginLength, secretLength)
	}
	return nil
}

// SecretLength is how long to make one of the app's secrets.
func (a App) SecretLength(name string) int {
	if a.Login == nil || a.Login.Secret != name {
		return secretLength
	}
	return cmp.Or(a.Login.Length, loginLength)
}
