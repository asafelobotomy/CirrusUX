package catalogue

import (
	"regexp"
	"slices"
	"sort"
)

// Generated secrets. A variable's value may use {{secret:name}}: a long
// random value the server makes when the app is installed, keeps for as
// long as the app is there, and never sends to the panel. Every use of one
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
	secretValueRe = regexp.MustCompile(`^[A-Za-z0-9]{16,128}$`)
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
