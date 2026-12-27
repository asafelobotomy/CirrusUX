// Package deps reads the lists of packages a project depends on from its
// lock files, and asks a database of known vulnerabilities about them
// (OSV, https://osv.dev). Only names and versions are sent.
package deps

import (
	"bufio"
	"bytes"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

// Package is one thing depended on, at one version.
type Package struct {
	// Ecosystem as OSV names it: Go, npm, PyPI, crates.io.
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
	Version   string `json:"version"`
}

// Files are the file names Parse reads, at the top of a repository.
var Files = []string{"go.mod", "package-lock.json", "requirements.txt", "Cargo.lock"}

// Parse reads one of Files. A file that doesn't read gives nothing.
func Parse(file string, data []byte) []Package {
	var out []Package
	switch file {
	case "go.mod":
		out = goMod(data)
	case "package-lock.json":
		out = npmLock(data)
	case "requirements.txt":
		out = requirements(data)
	case "Cargo.lock":
		out = cargoLock(data)
	}
	return unique(out)
}

func unique(in []Package) []Package {
	seen := map[Package]bool{}
	out := in[:0]
	for _, p := range in {
		if p.Name != "" && p.Version != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Version < out[j].Version
	})
	return out
}

func lines(data []byte, each func(line string)) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		each(strings.TrimSpace(sc.Text()))
	}
}

// goMod reads require lines, in a block or alone. Versions lose their v,
// as OSV writes them.
func goMod(data []byte) []Package {
	var out []Package
	in := false
	lines(data, func(l string) {
		l, _, _ = strings.Cut(l, "//")
		f := strings.Fields(l)
		switch {
		case len(f) == 2 && f[0] == "require" && f[1] == "(":
			in = true
		case in && len(f) == 1 && f[0] == ")":
			in = false
		case len(f) == 3 && f[0] == "require":
			f = f[1:]
			fallthrough
		case in && len(f) == 2:
			if v, ok := strings.CutPrefix(f[1], "v"); ok {
				out = append(out, Package{"Go", strings.Trim(f[0], `"`), strings.TrimSuffix(v, "+incompatible")})
			}
		}
	})
	return out
}

// npmLock reads package-lock.json: "packages" (lockfile 2 and 3), or the
// nested "dependencies" of lockfile 1.
func npmLock(data []byte) []Package {
	type dep struct {
		Version string `json:"version"`
		Link    bool   `json:"link"`
		// Dependencies are nested packages in lockfile 1, and only ranges
		// as text in 2 and 3, where they aren't read.
		Dependencies json.RawMessage `json:"dependencies"`
	}
	var f struct {
		Packages     map[string]dep  `json:"packages"`
		Dependencies json.RawMessage `json:"dependencies"`
	}
	if json.Unmarshal(data, &f) != nil {
		return nil
	}
	var out []Package
	for path, d := range f.Packages {
		// "node_modules/a/node_modules/@b/c" is the package @b/c.
		i := strings.LastIndex(path, "node_modules/")
		if i < 0 || d.Link {
			continue
		}
		out = append(out, Package{"npm", path[i+len("node_modules/"):], d.Version})
	}
	if len(f.Packages) == 0 {
		var walk func(raw json.RawMessage, depth int)
		walk = func(raw json.RawMessage, depth int) {
			var m map[string]dep
			if len(raw) == 0 || json.Unmarshal(raw, &m) != nil {
				return
			}
			for name, d := range m {
				out = append(out, Package{"npm", name, d.Version})
				if depth < 20 {
					walk(d.Dependencies, depth+1)
				}
			}
		}
		walk(f.Dependencies, 0)
	}
	// A version can be an address (a tarball, a git repository): not one
	// the database knows.
	kept := out[:0]
	for _, p := range out {
		if !strings.ContainsAny(p.Version, ":/") {
			kept = append(kept, p)
		}
	}
	return kept
}

var sepRe = regexp.MustCompile(`[-_.]+`)

var pinnedRe = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*)(\[[^\]]*\])?\s*==\s*([A-Za-z0-9][A-Za-z0-9.!+_-]*)`)

// requirements reads the lines pinned with ==. Others name no one version.
func requirements(data []byte) []Package {
	var out []Package
	lines(data, func(l string) {
		if m := pinnedRe.FindStringSubmatch(l); m != nil {
			// PyPI names are one whatever their case and - _ . are.
			name := strings.ToLower(sepRe.ReplaceAllString(m[1], "-"))
			out = append(out, Package{"PyPI", name, m[3]})
		}
	})
	return out
}

// cargoLock reads [[package]] tables. Those from crates.io have a source
// that says so; a path or git one isn't in the database.
func cargoLock(data []byte) []Package {
	var out []Package
	var cur Package
	registry := false
	flush := func() {
		if registry {
			out = append(out, cur)
		}
		cur, registry = Package{Ecosystem: "crates.io"}, false
	}
	lines(data, func(l string) {
		if strings.HasPrefix(l, "[") {
			flush()
			return
		}
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			return
		}
		v = strings.Trim(strings.TrimSpace(v), `"`)
		switch strings.TrimSpace(k) {
		case "name":
			cur.Name = v
		case "version":
			cur.Version = v
		case "source":
			registry = strings.HasPrefix(v, "registry+")
		}
	})
	flush()
	return out
}
