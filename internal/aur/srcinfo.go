// Package aur reads and checks the files of an Arch User Repository
// package: its .SRCINFO, and what a person would look over before
// submitting it (docs/BUILDS.md "AUR packages"). It only reads text. A
// PKGBUILD is a shell script, and nothing here runs one.
package aur

import (
	"regexp"
	"strings"
)

// nameRe is the shape of a package's name.
var nameRe = regexp.MustCompile(`^[a-z0-9@_+][a-z0-9@._+-]{0,127}$`)

// ValidName reports whether name can be a package's.
func ValidName(name string) bool { return nameRe.MatchString(name) }

// Info is what a .SRCINFO says.
type Info struct {
	Base, Ver, Rel, Epoch string
	Names                 []string
	// Lists are source, sha256sums and the like, by their key with its
	// architecture: source_x86_64.
	Lists map[string][]string
	// Needs are files it names that have to be beside it: install scripts
	// and change logs.
	Needs []string
}

// ReadInfo reads a .SRCINFO. What it doesn't know it passes over.
func ReadInfo(text string) Info {
	i := Info{Lists: map[string][]string{}}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		key, val, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		key, val = strings.TrimSpace(key), strings.TrimSpace(val)
		switch key {
		case "pkgbase":
			i.Base = val
		case "pkgname":
			i.Names = append(i.Names, val)
		case "pkgver":
			i.Ver = val
		case "pkgrel":
			i.Rel = val
		case "epoch":
			i.Epoch = val
		case "install", "changelog":
			if val != "" {
				i.Needs = append(i.Needs, val)
			}
		default:
			if strings.HasPrefix(key, "source") || strings.Contains(key, "sums") {
				i.Lists[key] = append(i.Lists[key], val)
			}
		}
	}
	return i
}

// Version is the whole version, as pacman shows it: 1:1.4.0-2.
func (i Info) Version() string {
	if i.Ver == "" {
		return ""
	}
	v := i.Ver + "-" + i.Rel
	if i.Epoch != "" && i.Epoch != "0" {
		v = i.Epoch + ":" + v
	}
	return v
}

// Compare orders two packages' versions as pacman's vercmp does: the
// epoch first, then the version, then the release.
func Compare(a, b Info) int {
	zero := func(e string) string {
		if e == "" {
			return "0"
		}
		return e
	}
	if c := vercmp(zero(a.Epoch), zero(b.Epoch)); c != 0 {
		return c
	}
	if c := vercmp(a.Ver, b.Ver); c != 0 {
		return c
	}
	return vercmp(a.Rel, b.Rel)
}

func digit(c byte) bool { return c >= '0' && c <= '9' }
func alpha(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

// vercmp is pacman's rpmvercmp: runs of digits compare as numbers, runs
// of letters as text, and a number is newer than letters, so that 1.0rc1
// comes before 1.0 and 1.0 before 1.0.1.
func vercmp(a, b string) int {
	if a == b {
		return 0
	}
	take := func(s string, is func(byte) bool) (string, string) {
		n := 0
		for n < len(s) && is(s[n]) {
			n++
		}
		return s[:n], s[n:]
	}
	sep := func(c byte) bool { return !digit(c) && !alpha(c) }
	for a != "" && b != "" {
		var sa, sb string
		sa, a = take(a, sep)
		sb, b = take(b, sep)
		if a == "" || b == "" {
			break
		}
		if len(sa) != len(sb) {
			if len(sa) < len(sb) {
				return -1
			}
			return 1
		}
		is, number := alpha, digit(a[0])
		if number {
			is = digit
		}
		var pa, pb string
		pa, a = take(a, is)
		pb, b = take(b, is)
		if pb == "" { // one is a number and the other letters
			if number {
				return 1
			}
			return -1
		}
		if number {
			pa, pb = strings.TrimLeft(pa, "0"), strings.TrimLeft(pb, "0")
			if len(pa) != len(pb) {
				if len(pa) < len(pb) {
					return -1
				}
				return 1
			}
		}
		if c := strings.Compare(pa, pb); c != 0 {
			return c
		}
	}
	switch {
	case a == "" && b == "":
		return 0
	case a == "" && !alpha(b[0]) || a != "" && alpha(a[0]):
		return -1
	}
	return 1
}
