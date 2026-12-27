package aur

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestVersionsCompareAsPacman(t *testing.T) {
	// From pacman's own test, test/util/vercmptest.sh.
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"1.5.0", "1.5.0", 0}, {"1.5.1", "1.5.0", 1}, {"1.5.1", "1.5", 1},
		{"1.0a", "1.0alpha", -1}, {"1.0alpha", "1.0b", -1}, {"1.0b", "1.0beta", -1}, {"1.0beta", "1.0rc", -1}, {"1.0rc", "1.0", -1},
		{"1.5.a", "1.5", 1}, {"1.5.b", "1.5.a", 1}, {"1.5.1", "1.5.b", 1},
		{"2.0", "2_0", 0}, {"2.0_a", "2_0.a", 0}, {"2.0a", "2.0.a", -1}, {"2___a", "2_a", 1},
		{"1.10", "1.9", 1}, {"1.02", "1.2", 0}, {"20261231", "1.0", 1},
	} {
		if got := vercmp(c.a, c.b); got != c.want {
			t.Errorf("vercmp %s %s = %d, want %d", c.a, c.b, got, c.want)
		}
		if got := vercmp(c.b, c.a); got != -c.want {
			t.Errorf("vercmp %s %s = %d, want %d", c.b, c.a, got, -c.want)
		}
	}
	old, epoch := Info{Ver: "2.0", Rel: "1"}, Info{Ver: "1.0", Rel: "1", Epoch: "1"}
	if Compare(epoch, old) != 1 || Compare(Info{Ver: "2.0", Rel: "2"}, old) != 1 || Compare(old, Info{Ver: "2.0", Rel: "1", Epoch: "0"}) != 0 {
		t.Error("the epoch and release aren't compared")
	}
}

const tarball = "https://example.com/notes-1.2.0.tar.gz"

func pkg(change func(files map[string]string)) Package {
	sums, _ := SumsOf(strings.NewReader("a tarball"))
	unit, _ := SumsOf(strings.NewReader("unit"))
	f := map[string]string{
		"PKGBUILD":      "pkgname=notes\npkgver=1.2.0\npkgrel=1 # first\nsource=(\"$url/x\")\n",
		"notes.service": "unit", "notes.install": "x",
		".SRCINFO": "pkgbase = notes\n\tpkgver = 1.2.0\n\tpkgrel = 1\n\tinstall = notes.install\n\tsource = notes.tar.gz::" + tarball + "\n\tsource = notes.service\n" +
			"\tsha256sums = " + sums["sha256sums"] + "\n\tsha256sums = " + unit["sha256sums"] + "\n\npkgname = notes\n",
	}
	if change != nil {
		change(f)
	}
	p := Package{Name: "notes", Tag: "v1.2.0", Files: map[string][]byte{}}
	for k, v := range f {
		p.Files[k] = []byte(v)
	}
	return p
}

func fetchTarball(_ context.Context, url string) (Sums, error) {
	if url != tarball {
		return nil, errors.New("not found")
	}
	return SumsOf(strings.NewReader("a tarball"))
}

func TestCheck(t *testing.T) {
	swap := func(file, a, b string) func(map[string]string) {
		return func(f map[string]string) {
			if !strings.Contains(f[file], a) {
				t.Fatalf("%s has no %q", file, a)
			}
			f[file] = strings.Replace(f[file], a, b, 1)
		}
	}
	good := pkg(nil)
	sum := ReadInfo(string(good.Files[".SRCINFO"])).Lists["sha256sums"][0]
	i, r := Check(t.Context(), good, fetchTarball)
	if len(r.Problems) != 0 || len(r.Notes) != 0 || i.Version() != "1.2.0-1" {
		t.Fatalf("a good package: %+v %+v", i, r)
	}
	for _, c := range []struct {
		name   string
		change func(map[string]string)
		want   string // "" for no problem
	}{
		{"another package", swap(".SRCINFO", "pkgbase = notes", "pkgbase = sudo"), "is for \"sudo\""},
		{"another version", swap(".SRCINFO", "pkgver = 1.2.0", "pkgver = 1.1.0"), "but the release is v1.2.0"},
		{"stale .SRCINFO", swap("PKGBUILD", "pkgrel=1", "pkgrel=2"), "pkgrel is 2"},
		{"SKIP", swap(".SRCINFO", sum, "SKIP"), "SKIP"},
		{"zeros", swap(".SRCINFO", sum, strings.Repeat("0", 64)), "placeholder"},
		{"wrong sum", swap(".SRCINFO", sum, strings.Repeat("a", 64)), "another checksum"},
		{"capitals", swap(".SRCINFO", sum, strings.ToUpper(sum)), ""},
		{"not there", swap(".SRCINFO", tarball, "https://example.com/none"), "couldn't be downloaded"},
		{"sum missing", swap(".SRCINFO", "\tsha256sums = "+sum+"\n", ""), "lists 2 files"},
		{"weak sums", func(f map[string]string) { f[".SRCINFO"] = strings.ReplaceAll(f[".SRCINFO"], "sha256sums", "md5sums") }, "no sha256sums"},
		{"changed file", swap("notes.service", "unit", "other"), "notes.service has another"},
		{"no unit", func(f map[string]string) { delete(f, "notes.service") }, "isn't in its folder"},
		{"no install", func(f map[string]string) { delete(f, "notes.install") }, "notes.install, which isn't"},
		{"no .SRCINFO", func(f map[string]string) { delete(f, ".SRCINFO") }, "no .SRCINFO"},
		{"a folder", func(f map[string]string) { f["a/b"] = "x" }, "folder"},
		{"too large", func(f map[string]string) { f["big"] = strings.Repeat("x", MaxFile+1) }, "limit"},
		{"a branch", swap(".SRCINFO", tarball, "git+https://example.com/a.git"), "follows a branch"},
		{"a tag", swap(".SRCINFO", tarball, "git+https://example.com/a.git#tag=v1.2.0"), ""},
	} {
		_, r := Check(t.Context(), pkg(c.change), fetchTarball)
		all := strings.Join(r.Problems, "; ")
		if c.want == "" && all != "" || c.want != "" && !strings.Contains(all, c.want) {
			t.Errorf("%s: %q, want %q", c.name, all, c.want)
		}
	}
	for ver, want := range map[string]string{"1.1.0": "", "1.2.0": "already has 1.2.0-1", "1.10.0": "newer version"} {
		p := pkg(nil)
		p.Now = &Info{Ver: ver, Rel: "1"}
		_, r := Check(t.Context(), p, fetchTarball)
		if all := strings.Join(r.Problems, "; "); want == "" && all != "" || !strings.Contains(all, want) {
			t.Errorf("the AUR has %s: %q", ver, all)
		}
	}
}

func TestTagVersions(t *testing.T) {
	for _, c := range []struct {
		ver, tag string
		want     bool
	}{
		{"1.2.0", "v1.2.0", true}, {"1.2.0", "1.2.0", true}, {"1.2.0", "notes-1.2.0", true}, {"1.2.0_rc.1", "v1.2.0-rc.1", true},
		{"1.2.0", "v1.2.0-rc.1", false}, {"2.0", "v1.2.0", false}, {"", "v1", false},
	} {
		if ofTag(c.ver, c.tag) != c.want {
			t.Errorf("%s of %s: want %v", c.ver, c.tag, c.want)
		}
	}
}
