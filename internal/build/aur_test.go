package build

import (
	"strings"
	"testing"
)

const aurSteps = "steps:\n  - name: a\n    image: alpine:3\n    commands:\n      - true\n"

func TestAurFolders(t *testing.T) {
	p, err := Parse([]byte("artifacts:\n  - dist\nrelease: true\naur:\n  - dist/aur/notes\n  - dist/aur/notes-bin/\n" + aurSteps))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"dist/aur/notes/PKGBUILD": "notes PKGBUILD", "dist/aur/notes-bin/.SRCINFO": "notes-bin .SRCINFO",
		"dist/aur/notes-bin/a/b": "notes-bin a/b", "dist/notes.tar.gz": "", "dist/aur/notes-binx/PKGBUILD": "",
	} {
		pkg, file, ok := p.AurFile(name)
		if got := strings.TrimSpace(pkg + " " + file); got != want || ok != (want != "") {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	for text, want := range map[string]string{
		"artifacts:\n  - dist\naur:\n  - dist/a\n":                             "needs release:",
		"artifacts:\n  - dist\nrelease: true\naur:\n  - dist/*\n":              "aur: write a list",
		"artifacts:\n  - dist\nrelease: true\naur:\n  - ../a\n":                "isn't a file or folder",
		"artifacts:\n  - dist\nrelease: true\naur:\n  - dist/a\n  - other/a\n": "two folders",
	} {
		if _, err := Parse([]byte(text + aurSteps)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
}
