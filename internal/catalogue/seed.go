package catalogue

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Starting files. Some apps take a setting only from their own settings
// file, and start without it in a way that doesn't work here: downloads that
// land inside the container, say. A definition may give such a file. It is
// written once, before the first start and only if it isn't there; from then
// on it is the app's and the owner's, and no update touches it.

// File is one starting file, in one of the app's own config or data volumes.
type File struct {
	Volume string `json:"volume"`
	Path   string `json:"path"` // inside the volume
	// Lines are its text. They may use the placeholders of Env, but no
	// {{secret:name}} (the file is plain text), and {{hosts}}: the names this
	// server goes by, with a comma between them.
	Lines []string `json:"lines"`
}

// SeedFile is a File for this server.
type SeedFile struct {
	Dir  string // the volume's folder on the server
	Path string
	Text string
}

var (
	seedPathRe = regexp.MustCompile(`^[A-Za-z0-9._@+-]+(?:/[A-Za-z0-9._@+-]+)*$`)
	hostNameRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?$`)
)

const hostsPlace = "{{hosts}}"

func (a App) checkFiles() error {
	seen := map[string]bool{}
	for _, f := range a.Files {
		at := f.Volume + "/" + f.Path
		switch {
		case !slices.ContainsFunc(a.Volumes, func(v Volume) bool {
			return v.Name == f.Volume && (v.Kind == KindConfig || v.Kind == KindData)
		}):
			return fmt.Errorf("file %s: volume %q must be one of the app's config or data volumes", f.Path, f.Volume)
		case !seedPathRe.MatchString(f.Path) || path.Clean(f.Path) != f.Path || strings.HasPrefix(f.Path, "../") || f.Path == "..":
			return fmt.Errorf("file %q: a plain path inside its volume", f.Path)
		case seen[at]:
			return fmt.Errorf("file %s: given twice", f.Path)
		case len(f.Lines) == 0:
			return fmt.Errorf("file %s: has no lines", f.Path)
		}
		seen[at] = true
		for _, l := range f.Lines {
			l = strings.ReplaceAll(l, hostsPlace, "")
			if strings.Contains(l, "{{secret:") {
				return fmt.Errorf("file %s: a secret can't go in a file", f.Path)
			}
			if p, ok := a.checkPlaceholders(l); !ok {
				return fmt.Errorf("file %s: unknown placeholder %s", f.Path, p)
			}
		}
	}
	return nil
}

// WantsHosts reports whether a starting file names the server.
func (a App) WantsHosts() bool {
	return slices.ContainsFunc(a.Files, func(f File) bool {
		return slices.ContainsFunc(f.Lines, func(l string) bool { return strings.Contains(l, hostsPlace) })
	})
}

// seeds are the starting files for this server.
func (a App) seeds(o Options, h Host, vars map[string]string) []SeedFile {
	var names []string
	for _, n := range h.Names {
		if n = strings.ToLower(n); hostNameRe.MatchString(n) && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	var out []SeedFile
	for _, f := range a.Files {
		i := slices.IndexFunc(a.Volumes, func(v Volume) bool { return v.Name == f.Volume })
		var b strings.Builder
		for _, l := range f.Lines {
			l = fill(strings.ReplaceAll(l, hostsPlace, strings.Join(names, ", ")), vars, nil)
			b.WriteString(oneLine(l) + "\n")
		}
		out = append(out, SeedFile{Dir: o.OwnFolder(h, a.ID, a.Volumes[i]), Path: f.Path, Text: b.String()})
	}
	return out
}

// Starting is the plan's starting files in one text, for showing.
func (p Plan) Starting() string {
	var b strings.Builder
	for _, f := range p.Files {
		fmt.Fprintf(&b, "\n# ---- %s, written once if it isn't there ----\n%s", path.Join(f.Dir, f.Path), f.Text)
	}
	return b.String()
}
