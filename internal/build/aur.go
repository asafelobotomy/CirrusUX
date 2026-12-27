package build

import (
	"fmt"
	"path"
	"strings"
)

// aur: in the pipeline file names kept folders that each hold one AUR
// package: its PKGBUILD, its .SRCINFO and what else belongs to it. They go
// with the release the build makes, and a person can then submit them to
// the AUR from the panel (docs/BUILDS.md "AUR packages"). A step makes
// them; the gateway never runs a PKGBUILD.

// MaxAur is the most packages one pipeline names.
const MaxAur = 10

const aurHelp = "aur: write a list of kept folders, one per line, each named after its package, such as dist/aur/notes-bin"

func checkAur(list []string, r *Release) error {
	if len(list) == 0 {
		return nil
	}
	if r == nil {
		return fmt.Errorf("aur: needs release:, since the packages go with a release")
	}
	if len(list) > MaxAur {
		return fmt.Errorf("aur: up to %d", MaxAur)
	}
	if err := checkPaths("aur", list); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, f := range list {
		pkg := path.Base(f)
		if strings.ContainsAny(f, "*?") || pkg == "." {
			return fmt.Errorf("%s", aurHelp)
		}
		if seen[pkg] {
			return fmt.Errorf("aur: two folders are called %s", pkg)
		}
		seen[pkg] = true
	}
	return nil
}

// AurFile says which AUR package a kept file belongs to, and its name in
// that package's folder. ok is false for any other file.
func (p Pipeline) AurFile(name string) (pkg, file string, ok bool) {
	for _, f := range p.Aur {
		f = path.Clean(f)
		if rest, in := strings.CutPrefix(name, f+"/"); in {
			return path.Base(f), rest, true
		}
	}
	return "", "", false
}
