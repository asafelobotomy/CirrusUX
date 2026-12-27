package aur

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"regexp"
	"slices"
	"strings"
)

const (
	// MaxFile is the largest file the AUR takes.
	MaxFile = 256_000
	// MaxFiles is the most files one package has here.
	MaxFiles = 100
)

// Sums are a file's checksums in hex, by their name in a PKGBUILD.
type Sums map[string]string

// hashes are the checksums that are strong and can be made here, the
// strongest first.
var hashes = []struct {
	key string
	new func() hash.Hash
}{{"sha512sums", sha512.New}, {"sha384sums", sha512.New384}, {"sha256sums", sha256.New}, {"sha224sums", sha256.New224}}

// SumsOf reads r to its end and sums it.
func SumsOf(r io.Reader) (Sums, error) {
	hs := make([]hash.Hash, len(hashes))
	ws := make([]io.Writer, len(hashes))
	for i, h := range hashes {
		hs[i] = h.new()
		ws[i] = hs[i]
	}
	if _, err := io.Copy(io.MultiWriter(ws...), r); err != nil {
		return nil, err
	}
	out := Sums{}
	for i, h := range hashes {
		out[h.key] = hex.EncodeToString(hs[i].Sum(nil))
	}
	return out, nil
}

// CheckFiles says why files can't be an AUR package at all, "" if they can.
func CheckFiles(files map[string][]byte) string {
	if len(files) > MaxFiles {
		return fmt.Sprintf("it has more than %d files", MaxFiles)
	}
	for _, need := range []string{"PKGBUILD", ".SRCINFO"} {
		if len(files[need]) == 0 {
			return "it has no " + need
		}
	}
	for name, b := range files {
		switch {
		case strings.Contains(name, "/"):
			return "it has a folder in it (" + name + "), which can't be submitted"
		case strings.EqualFold(name, ".git") || strings.ContainsFunc(name, func(c rune) bool { return c < ' ' || c == 0x7f }):
			return fmt.Sprintf("a file can't be called %q", name)
		case len(b) > MaxFile:
			return fmt.Sprintf("%s is over the AUR's limit of %d KB a file", name, MaxFile/1000)
		}
	}
	return ""
}

// Package is what is looked over before it is submitted.
type Package struct {
	Name  string
	Tag   string // the release's tag
	Files map[string][]byte
	// Now is what the AUR has, nil for a package that isn't there yet.
	Now *Info
}

// Report is what a look found. A problem stops the package from being
// submitted; a note is for the person to weigh.
type Report struct {
	Problems []string `json:"problems"`
	Notes    []string `json:"notes"`
}

func (r *Report) problem(f string, a ...any) { r.Problems = append(r.Problems, fmt.Sprintf(f, a...)) }
func (r *Report) note(f string, a ...any)    { r.Notes = append(r.Notes, fmt.Sprintf(f, a...)) }

// Check looks a package over. fetch downloads an https address and sums
// what is there.
func Check(ctx context.Context, p Package, fetch func(ctx context.Context, url string) (Sums, error)) (Info, Report) {
	r := Report{Problems: []string{}, Notes: []string{}}
	if why := CheckFiles(p.Files); why != "" {
		r.problem("%s", strings.ToUpper(why[:1])+why[1:])
		return Info{}, r
	}
	i := ReadInfo(string(p.Files[".SRCINFO"]))
	if i.Base != p.Name || !ValidName(p.Name) {
		r.problem("Its .SRCINFO is for %q, but its folder is called %q", i.Base, p.Name)
	}
	if len(i.Names) == 0 || i.Ver == "" || i.Rel == "" {
		r.problem("Its .SRCINFO has no pkgname, pkgver or pkgrel")
	}
	if !ofTag(i.Ver, p.Tag) {
		r.problem("Its version is %s, but the release is %s", i.Ver, p.Tag)
	}
	sameScript(&r, i, string(p.Files["PKGBUILD"]))
	if p.Now != nil {
		if c := Compare(i, *p.Now); c < 0 {
			r.problem("The AUR has a newer version, %s", p.Now.Version())
		} else if c == 0 {
			r.problem("The AUR already has %s. A change to the same version needs a higher pkgrel", p.Now.Version())
		}
	}
	for _, f := range i.Needs {
		if _, ok := p.Files[f]; !ok {
			r.problem("It names %s, which isn't in its folder", f)
		}
	}
	checkSources(ctx, &r, i, p.Files, fetch)
	return i, r
}

// ofTag reports whether a pkgver is a tag's version. A pkgver can't hold
// a dash, so 1.2.0-rc.1 is written 1.2.0_rc.1 or 1.2.0rc.1.
func ofTag(ver, tag string) bool {
	if ver == "" {
		return false
	}
	for _, v := range []string{tag, strings.TrimPrefix(tag, "v")} {
		for _, dash := range []string{"-", "_", ".", ""} {
			if ver == strings.ReplaceAll(v, "-", dash) {
				return true
			}
		}
	}
	return strings.HasSuffix(tag, "-"+ver) || strings.HasSuffix(tag, "-v"+ver) // notes-1.2.0
}

var assignRe = regexp.MustCompile(`(?m)^(pkgver|pkgrel|epoch)=(["']?)([^"'\s#$` + "`" + `]*)(["']?)\s*(?:#.*)?$`)

// sameScript compares the PKGBUILD with the .SRCINFO where the script
// writes a plain value: the AUR shows the one and people build the other.
func sameScript(r *Report, i Info, script string) {
	want := map[string]string{"pkgver": i.Ver, "pkgrel": i.Rel, "epoch": i.Epoch}
	seen := map[string]bool{}
	for _, m := range assignRe.FindAllStringSubmatch(script, -1) {
		if seen[m[1]] = true; m[3] != want[m[1]] {
			r.problem("%s is %s in the PKGBUILD but %q in .SRCINFO. Make .SRCINFO again with makepkg --printsrcinfo", m[1], m[3], want[m[1]])
		}
	}
	if !seen["pkgver"] {
		r.note("The PKGBUILD works its version out, so it couldn't be compared with .SRCINFO")
	}
}

func checkSources(ctx context.Context, r *Report, i Info, files map[string][]byte, fetch func(context.Context, string) (Sums, error)) {
	keys := []string{}
	for k := range i.Lists {
		if k == "source" || strings.HasPrefix(k, "source_") {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	got := map[string]Sums{}
	for _, k := range keys {
		arch := strings.TrimPrefix(k, "source")
		sources := i.Lists[k]
		algo, sums := "", []string(nil)
		for _, h := range hashes {
			if l := i.Lists[h.key+arch]; len(l) > 0 {
				algo, sums = h.key, l
				break
			}
		}
		if algo == "" {
			// Repositories need no checksum, nor does nothing at all.
			if !slices.ContainsFunc(sources, func(s string) bool { return !isRepo(address(s)) }) {
				sums = make([]string, len(sources))
			} else {
				r.problem("%s has no sha256sums or sha512sums, so its downloads can't be checked", k)
				continue
			}
		}
		if len(sums) != len(sources) {
			r.problem("%s lists %d files but %s%s %d", k, len(sources), algo, arch, len(sums))
			continue
		}
		for n, src := range sources {
			checkSource(ctx, r, src, algo, strings.ToLower(sums[n]), files, got, fetch)
		}
	}
}

// address is a source without the name it is saved under.
func address(src string) string {
	if _, url, ok := strings.Cut(src, "::"); ok {
		return url
	}
	return src
}

var repoRe = regexp.MustCompile(`^(git|hg|svn|bzr|fossil)(\+[a-z]+)?://`)

func isRepo(url string) bool { return repoRe.MatchString(url) }

func checkSource(ctx context.Context, r *Report, src, algo, want string, files map[string][]byte, got map[string]Sums, fetch func(context.Context, string) (Sums, error)) {
	url := address(src)
	if isRepo(url) {
		if !strings.Contains(url, "#commit=") && !strings.Contains(url, "#tag=") {
			r.problem("%s follows a branch. Name a commit or a tag", url)
		} else {
			r.note("%s is a repository, so it wasn't downloaded", url)
		}
		return
	}
	if want == "skip" {
		if strings.HasSuffix(url, ".sig") || strings.HasSuffix(url, ".asc") || strings.HasSuffix(url, ".sign") {
			return // a signature is checked with its maker's key
		}
		r.problem("%s has SKIP in place of a checksum", url)
		return
	}
	if strings.Trim(want, "0") == "" {
		r.problem("%s has a placeholder in place of a checksum", url)
		return
	}
	sums, ok := got[url]
	switch {
	case ok:
	case !strings.Contains(url, "://"):
		b, there := files[url]
		if !there {
			r.problem("It names %s, which isn't in its folder", url)
			return
		}
		sums, _ = SumsOf(strings.NewReader(string(b)))
	case !strings.HasPrefix(url, "https://"):
		r.note("%s isn't an https address, so its checksum wasn't checked", url)
		return
	default:
		var err error
		if sums, err = fetch(ctx, url); err != nil {
			r.problem("%s couldn't be downloaded: %v", url, err)
			return
		}
	}
	got[url] = sums
	if sums[algo] != want {
		r.problem("%s has another checksum than the PKGBUILD gives", url)
	}
}
