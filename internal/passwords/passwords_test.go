package passwords

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

const token = "pst_0123456789abcdefghij::a-key-that-is-hushhush"

// box "seals" by turning the bytes round, enough to see that it was used.
type box struct{}

func turned(b []byte) []byte {
	out := make([]byte, len(b))
	for i, c := range b {
		out[i] = ^c
	}
	return out
}
func (box) WriteFile(path, name string, plain []byte) error {
	return os.WriteFile(path, turned(append([]byte(name+"|"), plain...)), 0o600)
}
func (box) ReadFile(path, name string) ([]byte, error) {
	b, err := os.ReadFile(path)
	rest, ok := strings.CutPrefix(string(turned(b)), name+"|")
	if err != nil || !ok {
		return nil, errors.New("can't open")
	}
	return []byte(rest), nil
}

func unseal() (Box, error) { return box{}, nil }

type rig struct {
	Store
	t   *testing.T
	run string
	at  time.Time
	// fetched is how often Proton was asked for a file.
	fetched int
	pub     string
	key     string // the age identity's file
	copied  string // the vaults a sign-in should know as chosen
}

// The stand-in for pass-cli answers in the shapes that others' code for the
// real one reads. $MODE makes it misbehave.
const tool = `#!/bin/sh
d=$(cat "$(dirname "$0")/mode" 2>/dev/null)
echo "$*" >> "$(dirname "$0")/calls"
env >> "$(dirname "$0")/env"
[ "$1" = login ] || [ -e "$HOME/in" ] || { echo "not signed in" >&2; exit 1; }
case "$1 $2" in
"login ")
	[ "$d" = badtoken ] && { echo "bad token $PROTON_PASS_PERSONAL_ACCESS_TOKEN" >&2; exit 1; }
	touch "$HOME/in" ;;
"logout ") rm "$HOME/in" ;;
"vault list")
	[ "$d" = novault ] && { echo '{"vaults":[]}'; exit; }
	[ "$d" = odd ] && { echo 'Vaults: 2'; exit; }
	echo '{"vaults":[{"name":"Personal","share_id":"SHARE-ONE==","vault_id":"VAULT-ONE=="},{"name":"--Work"}]}' ;;
"item list")
	case "$3" in
	--share-id=SHARE-ONE==) echo '{"items":[{"content":{"title":"bank","password":"correct horse"}},{"content":{}}],"folders":[]}' ;;
	--vault-name=--Work) echo '{"items":[{"content":{}}],"folders":[]}' ;;
	*) echo "no such vault" >&2; exit 1 ;;
	esac ;;
"export archive")
	[ "$d" = noexport ] && { echo "tokens can't export" >&2; exit 1; }
	[ "$d" = skips ] && echo "warning: attachment scan.pdf skipped" >&2
	[ -n "$CIRRUS_ARCHIVE_PASSWORD" ] || exit 1
	for a; do case "$a" in --output=*) echo "<html>locked</html>" > "${a#--output=}" ;; esac; done ;;
*) exit 2 ;;
esac
`

func newRig(t *testing.T) *rig {
	t.Helper()
	dir := t.TempDir()
	r := &rig{t: t, run: filepath.Join(dir, "run"), at: time.Date(2026, 12, 27, 3, 30, 0, 0, time.UTC), key: filepath.Join(dir, "identity")}
	r.Store = Store{Dir: filepath.Join(dir, "state"), ToolDir: filepath.Join(dir, "cache"), Now: func() time.Time { return r.at }}
	for _, bin := range []string{"age", "age-keygen"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip(bin + " isn't installed")
		}
	}
	if out, err := exec.Command("age-keygen", "-o", r.key).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	pub, err := exec.Command("age-keygen", "-y", r.key).Output()
	if err != nil {
		t.Fatal(err)
	}
	r.pub = strings.TrimSpace(string(pub))
	return r
}

func (r *rig) get(_ context.Context, url string, _ int64) ([]byte, error) {
	r.fetched++
	if url != versionsURL {
		return []byte(tool), nil
	}
	sum := sha256.Sum256([]byte(tool))
	return fmt.Appendf(nil, `{"formatVersion":1,"passCliVersions":{"version":"2.8.2","urls":{"linux":{%q:{"url":%q,"hash":%q}}}}}`,
		toolArch[runtime.GOARCH], toolURLs+"2.8.2/pass-cli-linux", hex.EncodeToString(sum[:])), nil
}

// once does what the unit does.
func (r *rig) once(mode string) Status {
	r.t.Helper()
	ctx := context.Background()
	os.RemoveAll(r.run)
	if err := os.Mkdir(r.run, 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := r.Open(ctx, unseal, r.get, r.run); err == nil {
		os.WriteFile(filepath.Join(r.ToolDir, "mode"), []byte(mode), 0o600)
		f := Fetcher{Tool: r.Tool(), Run: r.run, Recipients: []string{r.pub}, Now: r.Now}
		_ = f.Fetch(ctx)
	}
	if err := r.Keep(r.run); err != nil {
		r.t.Fatal(err)
	}
	r.at = r.at.Add(24 * time.Hour)
	return r.Status()
}

func (r *rig) on() {
	r.t.Helper()
	if err := r.Set(box{}, Request{Token: token}); err != nil {
		r.t.Fatal(err)
	}
}

func TestACopyOpensWithTheOwnersKeyOnly(t *testing.T) {
	r := newRig(t)
	if r.Status().On {
		t.Fatal("on before a token was entered")
	}
	r.on()
	s := r.once("")
	if !s.On || s.Last == nil || !s.Last.OK || s.Last.Items != 3 || s.Last.Vaults != 2 || s.Copies != 1 || s.Last.Missing != "" {
		t.Fatalf("%+v %+v", s, s.Last)
	}
	name := r.copies()[0]
	file := r.file(copiesDir, name)
	if name != "proton-pass-2026-12-27_033000-3-items.tar.age" {
		t.Error(name)
	}
	if fi, _ := os.Stat(file); fi.Mode().Perm() != 0o600 {
		t.Error(fi.Mode())
	}
	out := t.TempDir()
	if b, err := exec.Command("sh", "-c", `age -d -i "$1" "$2" | tar -xf - -C "$3"`, "", r.key, file, out).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, b)
	}
	for f, want := range map[string]string{"vaults/1.json": "correct horse", "vaults/2.json": "--Work", "archive.html": "locked", "README.txt": "27 December 2026"} {
		if b, _ := os.ReadFile(filepath.Join(out, f)); !strings.Contains(string(b), want) {
			t.Errorf("%s: %q", f, b)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(out, "archive-password.txt")); len(strings.TrimSpace(string(b))) < 20 {
		t.Errorf("password %q", b)
	}

	// Nothing readable is left anywhere, and the tool saw the token once.
	filepath.WalkDir(filepath.Dir(r.Dir), func(p string, d os.DirEntry, _ error) error {
		if b, _ := os.ReadFile(p); !d.IsDir() && !strings.HasPrefix(p, r.ToolDir) && (strings.Contains(string(b), token) || strings.Contains(string(b), "correct horse")) {
			t.Errorf("%s is readable", p)
		}
		return nil
	})
	calls, _ := os.ReadFile(filepath.Join(r.ToolDir, "calls"))
	if strings.Contains(string(calls), "pst_") || !strings.HasSuffix(string(calls), "logout\n") {
		t.Errorf("calls: %s", calls)
	}
	env, _ := os.ReadFile(filepath.Join(r.ToolDir, "env"))
	if n := strings.Count(string(env), token); n != 1 {
		t.Errorf("the token was in %d environments", n)
	}
}

func TestWhatGoesWrongIsSaidWithoutSecrets(t *testing.T) {
	r := newRig(t)
	r.on()
	for mode, want := range map[string]string{"badtoken": "signing in to Proton Pass: bad token …", "novault": "may read no vault", "odd": "doesn't know"} {
		s := r.once(mode)
		if s.Last.OK || !strings.Contains(s.Last.Error, want) || strings.Contains(s.Last.Error, "hush") || s.Copies != 0 {
			t.Errorf("%s: %+v", mode, s.Last)
		}
	}
	for mode, want := range map[string]string{"noexport": "tokens can't export", "skips": "scan.pdf skipped"} {
		if s := r.once(mode); !s.Last.OK || !strings.Contains(s.Last.Missing, want) {
			t.Errorf("%s: %+v", mode, s.Last)
		}
	}
	if r.fetched != 2 {
		t.Errorf("asked Proton %d times for one tool", r.fetched)
	}
	r.on() // a new token brings the newest tool
	if s := r.once(""); !s.Last.OK || r.fetched != 4 {
		t.Errorf("%+v, asked %d times", s.Last, r.fetched)
	}
}

func TestAToolThatIsNotAsListedIsRefused(t *testing.T) {
	r := newRig(t)
	r.on()
	real := r.get
	bad := func(ctx context.Context, url string, max int64) ([]byte, error) {
		b, err := real(ctx, url, max)
		if url != versionsURL {
			b = append(b, '#')
		}
		return b, err
	}
	os.MkdirAll(r.run, 0o700)
	if err := r.Open(context.Background(), unseal, bad, r.run); err == nil {
		t.Fatal("kept")
	}
	if _, err := os.Stat(r.Tool()); err == nil {
		t.Error("the tool is there")
	}
	if _, err := os.Stat(filepath.Join(r.run, handedFile)); err == nil {
		t.Error("the token was handed over all the same")
	}
	if r.Keep(r.run); !strings.Contains(r.Status().Last.Error, "wasn't kept") {
		t.Errorf("%+v", r.Status().Last)
	}
	elsewhere := func(context.Context, string, int64) ([]byte, error) {
		return fmt.Appendf(nil, `{"passCliVersions":{"urls":{"linux":{%q:{"url":"https://example.com/x","hash":%q}}}}}`, toolArch[runtime.GOARCH], strings.Repeat("a", 64)), nil
	}
	if err := r.installTool(context.Background(), elsewhere); err == nil {
		t.Error("a tool from another site was taken")
	}
}

// What the unprivileged part leaves behind isn't believed.
func TestKeepTrustsNothing(t *testing.T) {
	r := newRig(t)
	r.on()
	secret := filepath.Join(t.TempDir(), "shadow")
	os.WriteFile(secret, []byte(ageHeader+"root's own"), 0o600)
	put := func(name, text string) { os.WriteFile(filepath.Join(r.run, name), []byte(text), 0o600) }
	for name, set := range map[string]func(){
		"nothing":       func() {},
		"plain copy":    func() { put(resultFile, `{"ok":true,"items":3}`); put(copyFile, "bank: correct horse and more of it") },
		"no items":      func() { put(resultFile, `{"ok":true}`); put(copyFile, ageHeader) },
		"a link":        func() { put(resultFile, `{"ok":true,"items":3}`); os.Symlink(secret, filepath.Join(r.run, copyFile)) },
		"linked result": func() { os.Symlink(secret, filepath.Join(r.run, resultFile)) },
	} {
		os.RemoveAll(r.run)
		os.MkdirAll(r.run, 0o700)
		set()
		_ = r.Keep(r.run)
		if s := r.Status(); s.Last == nil || s.Last.OK || s.Last.Error == "" || s.Copies != 0 {
			t.Errorf("%s: %+v", name, s.Last)
		}
	}
	put(resultFile, `{"error":"a\nb\u001b[31m`+strings.Repeat("x", 900)+`"}`)
	os.Remove(filepath.Join(r.run, copyFile))
	_ = r.Keep(r.run)
	if e := r.Status().Last.Error; strings.ContainsAny(e, "\n\x1b") || len(e) > 320 {
		t.Errorf("%q", e)
	}
}

func TestTheFullestCopyIsNeverDeleted(t *testing.T) {
	r := newRig(t)
	r.on()
	leave := func(items int) {
		os.RemoveAll(r.run)
		os.MkdirAll(r.run, 0o700)
		b, _ := json.Marshal(Last{OK: true, Items: items})
		os.WriteFile(filepath.Join(r.run, resultFile), b, 0o600)
		os.WriteFile(filepath.Join(r.run, copyFile), []byte(ageHeader+"x"), 0o600)
		if err := r.Keep(r.run); err != nil {
			t.Fatal(err)
		}
		r.at = r.at.Add(24 * time.Hour)
	}
	leave(200)
	leave(3)
	if s := r.Status(); s.Last.Before != 200 {
		t.Errorf("the drop went unseen: %+v", s.Last)
	}
	for range KeepCopies + 5 {
		leave(3)
	}
	all := r.copies()
	if len(all) != KeepCopies+1 || itemsIn(all[len(all)-1]) != 200 {
		t.Errorf("%d copies, oldest %s", len(all), all[len(all)-1])
	}
	if err := r.Off(); err != nil {
		t.Fatal(err)
	}
	if s := r.Status(); s.On || s.Copies != KeepCopies+1 {
		t.Errorf("%+v", s)
	}
	if _, err := os.Stat(r.file(TokenFile)); err == nil {
		t.Error("the token is still there")
	}
}

// A total hides a vault that was emptied while another grew.
func TestAnEmptiedVaultIsNoticedAndItsLastCopyKept(t *testing.T) {
	r := newRig(t)
	if err := r.set(box{}, made{Token: token, Chosen: []string{"VAULT-ONE==", "VAULT-TWO=="}}); err != nil {
		t.Fatal(err)
	}
	leave := func(counts map[string]int) Status {
		os.RemoveAll(r.run)
		os.MkdirAll(r.run, 0o700)
		items := 0
		for _, n := range counts {
			items += n
		}
		if err := writeResult(r.run, result{Last{OK: true, Items: items}, counts}); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(r.run, copyFile), []byte(ageHeader+"x"), 0o600)
		if err := r.Keep(r.run); err != nil {
			t.Fatal(err)
		}
		r.at = r.at.Add(24 * time.Hour)
		return r.Status()
	}
	if s := leave(map[string]int{"VAULT-ONE==": 1, "VAULT-TWO==": 2}); s.Last.Shrunk != 0 {
		t.Errorf("%+v", s.Last)
	}
	full := r.copies()[0]
	s := leave(map[string]int{"VAULT-ONE==": 0, "VAULT-TWO==": 9, "bad id": 4})
	if s.Last.Shrunk != 1 || s.Last.Before != 0 || s.Chosen != nil || s.Counts != nil || s.Held != nil {
		t.Errorf("%+v %+v", s, s.Last)
	}
	// One that is gone though chosen is told; one no longer chosen isn't,
	// but its last copy stays as well.
	if s := leave(map[string]int{"VAULT-ONE==": 5}); s.Last.Shrunk != 1 {
		t.Errorf("%+v", s.Last)
	}
	if err := r.set(box{}, made{Token: token, Chosen: []string{"VAULT-TWO=="}}); err != nil {
		t.Fatal(err)
	}
	dropped := r.copies()[0]
	if s := leave(map[string]int{"VAULT-TWO==": 9}); s.Last.Shrunk != 0 {
		t.Errorf("%+v", s.Last)
	}
	for range KeepCopies + 5 {
		leave(map[string]int{"VAULT-TWO==": 9})
	}
	if all := r.copies(); !slices.Contains(all, full) || !slices.Contains(all, dropped) || len(all) > KeepCopies+keepHeld+1 {
		t.Errorf("kept %q", all)
	}
}

func TestTokens(t *testing.T) {
	for _, ok := range []string{token, " " + token + "\n", `export PROTON_PASS_PERSONAL_ACCESS_TOKEN="` + token + `"`} {
		if got, err := Token(ok); err != nil || got != token {
			t.Errorf("%q: %q %v", ok, got, err)
		}
	}
	for _, bad := range []string{"", "short", token + " " + token, token + "\nX=1"} {
		if _, err := Token(bad); err == nil || strings.Contains(err.Error(), "hush") {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if _, err := ParseRequest([]byte(`{"token":"` + token + `","x":1}`)); err == nil {
		t.Error("an unknown field was taken")
	}
}
