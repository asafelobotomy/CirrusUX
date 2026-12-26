package restore

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func tools(t *testing.T) {
	for _, tool := range []string{"age", "age-keygen", "zstd", "tar"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " isn't installed")
		}
	}
}

// newKey makes a key pair: age-keygen's whole file, and the public half.
func newKey(t *testing.T) (file, public string) {
	b, err := exec.Command("age-keygen").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(b), regexp.MustCompile(`age1[0-9a-z]+`).FindString(string(b))
}

// archive packs a tree the way cirrusux-backup does.
func archive(t *testing.T, public string, files map[string]string) string {
	root := t.TempDir()
	for name, text := range files {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o750)
		if err := os.WriteFile(p, []byte(text), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(t.TempDir(), "homeserver-system-2026-12-20_033000.tar.zst.age")
	if b, err := exec.Command("bash", "-c", `set -o pipefail; tar -C "$1" -cf - $(ls "$1") | zstd -q | age -r "$2" >"$3"`, "-", root, public, out).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, b)
	}
	return out
}

func TestKey(t *testing.T) {
	key := "AGE-SECRET-KEY-1" + strings.Repeat("Q", 58)
	for _, pasted := range []string{key, "  " + key + "\n", "# created: today\n# public key: age1abc\n" + key + "\n"} {
		if got, err := Key(pasted); err != nil || got != key {
			t.Errorf("%q: %v", pasted, err)
		}
	}
	for _, pasted := range []string{"", "age1abc", "hush", key + "\n" + key, "-----BEGIN AGE ENCRYPTED FILE-----", key[:30]} {
		if _, err := Key(pasted); err == nil || strings.Contains(err.Error(), "hush") || strings.Contains(err.Error(), "QQQQ") {
			t.Errorf("%q: %v", pasted, err)
		}
	}
}

func TestParse(t *testing.T) {
	key := "AGE-SECRET-KEY-1" + strings.Repeat("Q", 58)
	good := `{"job":"0123456789abcdef","action":"restore","file":"a-1.tar.zst.age","app":"immich","key":"` + key + `"}`
	if _, err := Parse([]byte(good), "0123456789abcdef"); err != nil {
		t.Fatal(err)
	}
	for name, swap := range map[string][2]string{
		"another job":  {"0123456789abcdef", "0123456789abcdee"},
		"a path":       {"a-1.tar", "../a.tar"},
		"an option":    {"a-1.tar", "-a.tar"},
		"not a backup": {".age", ".gz"},
		"app a path":   {"immich", "../immich"},
		"no app":       {"immich", ""},
		"check an app": {`"restore"`, `"check"`},
		"bad key":      {"AGE-SECRET", "BGE-SECRET"},
		"more":         {`{"job"`, `{"x":1,"job"`},
	} {
		_, err := Parse([]byte(strings.Replace(good, swap[0], swap[1], 1)), "0123456789abcdef")
		if err == nil || strings.Contains(err.Error(), "QQQQ") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLookAndFolder(t *testing.T) {
	tools(t)
	ctx := context.Background()
	key, public := newKey(t)
	secret, err := Key(key)
	if err != nil {
		t.Fatal(err)
	}
	file := archive(t, public, map[string]string{
		"etc/hostname":                   "homeserver",
		"srv/cirrusux/immich/data/a.txt": "photo",
		"srv/cirrusux/immich2/data/b":    "other",
	})
	c, err := Look(ctx, file, secret, "/srv/cirrusux")
	if err != nil || !slices.Equal(c.Apps, []string{"immich", "immich2"}) || c.Bytes == 0 {
		t.Errorf("look: %+v %v", c, err)
	}
	into := t.TempDir()
	at, err := Folder(ctx, file, secret, "/srv/cirrusux/immich", into)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(at, "data/a.txt")); string(b) != "photo" {
		t.Errorf("a.txt: %q", b)
	}
	// Only that folder came out.
	if _, err := os.Stat(filepath.Join(into, "etc")); err == nil {
		t.Error("etc came out too")
	}
	if _, err := os.Stat(filepath.Join(into, "srv/cirrusux/immich2")); err == nil {
		t.Error("immich2 came out too")
	}
	if _, err := Folder(ctx, file, secret, "/srv/cirrusux/nothere", t.TempDir()); err == nil || !strings.Contains(err.Error(), "isn't in that backup") {
		t.Errorf("not in it: %v", err)
	}

	other, _ := newKey(t)
	wrong, _ := Key(other)
	if _, err := Look(ctx, file, wrong, "/srv/cirrusux"); err == nil || !strings.Contains(err.Error(), "doesn't open") {
		t.Errorf("another key: %v", err)
	}
	if _, err := Look(ctx, file, "AGE-SECRET-KEY-1"+strings.Repeat("Q", 58), "/srv/cirrusux"); err == nil || !strings.Contains(err.Error(), "working age key") {
		t.Errorf("a mistyped key: %v", err)
	}
	// Cut short or changed: never a good answer.
	b, _ := os.ReadFile(file)
	os.WriteFile(file, b[:len(b)-20], 0o600)
	if _, err := Look(ctx, file, secret, "/srv/cirrusux"); err == nil {
		t.Error("a cut-off backup passed")
	}
	if _, err := Folder(ctx, file, secret, "/srv/cirrusux/immich", t.TempDir()); err == nil {
		t.Error("a folder came out of a cut-off backup")
	}
}
