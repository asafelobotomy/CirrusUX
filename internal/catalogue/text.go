package catalogue

import (
	"regexp"
	"strings"
	"unicode"
)

// Everything a definition says ends up in a compose file or a systemd unit,
// one value per line. A line break (or a ':' in a path, which starts a
// mount's options) would let a definition add settings of its own there,
// so text is one plain line and paths are plain paths.

var (
	// A path inside the container: no spaces, ':' or anything a unit file
	// or a mount reads specially.
	insidePathRe = regexp.MustCompile(`^/[A-Za-z0-9._/@+-]*$`)
	// A device node: /dev/ and plain names.
	devicePathRe = regexp.MustCompile(`^/dev/[A-Za-z0-9_/-]+$`)
	// A health check's path and query.
	checkPathRe = regexp.MustCompile(`^/[A-Za-z0-9._~/?=&%@+-]*$`)
)

// plainLine reports whether s is one line of ordinary text: no control
// characters and none of Unicode's own line breaks or invisible format
// characters.
func plainLine(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' || r == unicode.ReplacementChar
	})
}

// oneLine is s with anything plainLine refuses taken out. Validate refuses
// such text; the renderers use this as well, so a definition that reached
// them another way still can't start a line of its own.
func oneLine(s string) string {
	if plainLine(s) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if plainLine(string(r)) {
			return r
		}
		return -1
	}, s)
}

// textFields checks every free-text field of a definition.
func (a App) textFields() (string, bool) {
	fields := [][2]string{
		{"name", a.Name}, {"description", a.Description}, {"group", a.Group},
		{"icon", a.Icon}, {"notes", a.Notes}, {"network", a.Network},
	}
	for _, v := range a.Volumes {
		fields = append(fields, [2]string{"volume " + v.Name + ": label", v.Label})
	}
	for _, s := range a.Services {
		for _, v := range s.Volumes {
			fields = append(fields, [2]string{"service " + s.Name + ": a volume's label", v.Label})
		}
		for _, e := range s.Env {
			fields = append(fields, [2]string{"service " + s.Name + ": env " + e.Name, e.Value}, [2]string{"service " + s.Name + ": env " + e.Name + ": label", e.Label})
		}
	}
	for _, f := range a.Files {
		for _, l := range f.Lines {
			fields = append(fields, [2]string{"file " + f.Path, l})
		}
	}
	for _, d := range a.Devices {
		fields = append(fields, [2]string{"a device's why", d.Why})
	}
	for _, e := range a.Env {
		fields = append(fields, [2]string{"env " + e.Name + ": value", e.Value}, [2]string{"env " + e.Name + ": label", e.Label}, [2]string{"env " + e.Name + ": default", e.Default})
		for _, c := range e.Choices {
			fields = append(fields, [2]string{"env " + e.Name + ": a choice", c})
		}
	}
	for _, f := range fields {
		if !plainLine(f[1]) {
			return f[0], false
		}
	}
	return "", true
}
