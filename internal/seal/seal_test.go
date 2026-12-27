package seal

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func testBox(t *testing.T) *Box {
	t.Helper()
	b, err := New(bytes.Repeat([]byte{7}, KeySize))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSealOpen(t *testing.T) {
	b := testBox(t)
	text, err := b.Seal("mirror/own/my repo", "s3cret \"x\"\n")
	if err != nil || !Sealed(text) || strings.Contains(text, "s3cret") || strings.ContainsAny(text, " \"\n") {
		t.Fatalf("%q, %v", text, err)
	}
	if s, err := b.Open("mirror/own/my repo", text); err != nil || s != "s3cret \"x\"\n" {
		t.Errorf("%q, %v", s, err)
	}
	if again, _ := b.Seal("mirror/own/my repo", "s3cret \"x\"\n"); again == text {
		t.Error("the same secret looks the same twice")
	}
	if _, err := b.Open("mirror/token", text); err == nil {
		t.Error("a secret was taken for another")
	}
	// Renaming it by hand doesn't help.
	if _, err := b.Open("mirror/token", strings.Replace(text, "mirror/own/my%20repo", "mirror/token", 1)); !errors.Is(err, ErrLocked) {
		t.Errorf("renamed: %v", err)
	}
	other, _ := New(bytes.Repeat([]byte{8}, KeySize))
	if _, err := other.Open("mirror/own/my repo", text); !errors.Is(err, ErrLocked) {
		t.Errorf("another key: %v", err)
	}
	for _, bad := range []string{prefix, prefix + "a", prefix + "a:!!", text + "x y", prefix + "a:QUJD"} {
		if _, err := b.Open("a", bad); err == nil {
			t.Errorf("%q was opened", bad)
		}
	}
	if s, err := b.Seal("b", ""); s != "" || err != nil {
		t.Errorf("nothing became %q, %v", s, err)
	}
	if s, err := b.Open("a", "from before"); s != "from before" || err != nil {
		t.Errorf("a plain one: %q, %v", s, err)
	}
}

// Without a key nothing new is stored, and what is there keeps working.
func TestNoKey(t *testing.T) {
	b := &Box{}
	if _, err := b.Seal("a", "new"); !errors.Is(err, ErrNoKey) {
		t.Errorf("a new secret: %v", err)
	}
	if s, err := b.Open("a", "old"); s != "old" || err != nil {
		t.Fatalf("%q, %v", s, err)
	}
	if s, err := b.Seal("a", "old"); s != "old" || err != nil {
		t.Errorf("the old one back: %q, %v", s, err)
	}
	text, _ := testBox(t).Seal("a", "x")
	if _, err := b.Open("a", text); !errors.Is(err, ErrNoKey) {
		t.Errorf("a locked one: %v", err)
	}
	// What can't be opened isn't lost when its file is written again.
	if s, err := b.Seal("a", ""); s != text || err != nil || !slices.Equal(b.Lost(), []string{"a"}) {
		t.Errorf("written back: %q, %v", s, err)
	}
	if err := b.WriteFile(filepath.Join(t.TempDir(), "f"), "a", []byte("new")); !errors.Is(err, ErrNoKey) {
		t.Errorf("a file: %v", err)
	}
}

func TestFiles(t *testing.T) {
	b, path := testBox(t), filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(path, []byte("PRIVATE\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the first time it is plain, then locked
		if s, err := b.ReadFile(path, "k"); err != nil || string(s) != "PRIVATE\n" {
			t.Fatalf("%q, %v", s, err)
		}
		raw, _ := os.ReadFile(path)
		fi, _ := os.Stat(path)
		if !Sealed(string(raw)) || fi.Mode().Perm() != 0o600 {
			t.Fatalf("on disk: %q, %v", raw, fi.Mode())
		}
	}
	if changed, err := b.UnlockFile(path, func(s string) string { return s }); !changed || err != nil {
		t.Fatal(changed, err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "PRIVATE\n" {
		t.Errorf("unlocked: %q", raw)
	}
}

func TestEnv(t *testing.T) {
	b, path := testBox(t), filepath.Join(t.TempDir(), "gateway.env")
	const text = "# CIRRUS_AGENT_TOKEN=in a comment\nCIRRUS_AGENT_TOKEN=\"abc def\" # shared\nCIRRUS_LISTEN=1\nASSISTANT_API_KEY=\n" +
		"HTTPS_PROXY=http://proxy:1\nHTTP_PROXY=http://me:pw@proxy:1\nROUTER_PASSWORD=<set in env>\n"
	if err := os.WriteFile(path, []byte(text), 0o640); err != nil {
		t.Fatal(err)
	}
	want := []string{"CIRRUS_AGENT_TOKEN", "HTTP_PROXY"}
	if got, err := EnvPlain(path); err != nil || !slices.Equal(got, want) {
		t.Fatalf("%v, %v", got, err)
	}
	if got, err := b.LockEnv(path); err != nil || !slices.Equal(got, want) {
		t.Fatalf("%v, %v", got, err)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), "abc def") || strings.Contains(string(raw), "me:pw") || !strings.Contains(string(raw), "# CIRRUS_AGENT_TOKEN=in a comment\n") {
		t.Fatalf("%s", raw)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", fi.Mode())
	}
	if got, err := EnvPlain(path); err != nil || got != nil {
		t.Errorf("left: %v, %v", got, err)
	}
	if v, err := b.OpenEnv(path, "CIRRUS_AGENT_TOKEN"); v != "abc def" || err != nil {
		t.Errorf("%q, %v", v, err)
	}
	v, _ := b.Seal("CIRRUS_AGENT_TOKEN", "tok")
	t.Setenv("CIRRUS_AGENT_TOKEN", v)
	if err := b.OpenEnviron(); err != nil || os.Getenv("CIRRUS_AGENT_TOKEN") != "tok" {
		t.Errorf("%q, %v", os.Getenv("CIRRUS_AGENT_TOKEN"), err)
	}
}

// fakeCreds stands in for systemd-creds, with a chip or without.
func fakeCreds(tpm bool) func(context.Context, []byte, ...string) ([]byte, error) {
	return func(_ context.Context, in []byte, args ...string) ([]byte, error) {
		name := ""
		for _, a := range args {
			if strings.HasPrefix(a, "--name=") {
				name = a
			}
		}
		switch args[0] {
		case "has-tpm2":
			if !tpm {
				return nil, errors.New("no")
			}
			return nil, nil
		case "encrypt":
			if slices.Contains(args, "--with-key=host+tpm2") && !slices.Contains(args, "--tpm2-pcrs=") {
				return nil, errors.New("bound to the chip's state")
			}
			return append([]byte(name+"|"), in...), nil
		}
		b, ok := bytes.CutPrefix(in, []byte(name+"|"))
		if !ok {
			return nil, errors.New("another name")
		}
		return b, nil
	}
}

func TestKeys(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		by    string
		creds func(context.Context, []byte, ...string) ([]byte, error)
	}{{ByRoot, nil}, {ByHost, fakeCreds(false)}, {ByTPM, fakeCreds(true)}} {
		k := &Keys{Dir: filepath.Join(t.TempDir(), "keys"), creds: c.creds}
		b, err := k.Box(ctx, Gateway)
		if err != nil {
			t.Fatal(c.by, err)
		}
		text, _ := b.Seal("a", "secret")
		if _, by := k.Find(Gateway); by != c.by {
			t.Errorf("kept as %q, not %q", by, c.by)
		}
		if again, err := k.Box(ctx, Gateway); err != nil {
			t.Error(err)
		} else if s, err := again.Open("a", text); s != "secret" || err != nil {
			t.Errorf("%s: %q, %v", c.by, s, err)
		}
		if fi, _ := os.Stat(k.Dir); fi.Mode().Perm() != 0o700 {
			t.Errorf("folder %v", fi.Mode())
		}
		// A new machine, from a backup.
		out := filepath.Join(t.TempDir(), "out")
		if err := k.Export(ctx, out); err != nil {
			t.Fatal(err)
		}
		n := &Keys{Dir: filepath.Join(t.TempDir(), "keys")}
		if _, err := n.Box(ctx, Gateway); err != nil { // it made one of its own already
			t.Fatal(err)
		}
		if parts, err := n.Import(ctx, out); err != nil || !slices.Equal(parts, []string{Gateway}) {
			t.Fatal(parts, err)
		}
		nb, err := n.Box(ctx, Gateway)
		if err != nil {
			t.Fatal(err)
		}
		if s, err := nb.Open("a", text); s != "secret" || err != nil {
			t.Errorf("%s, brought back: %q, %v", c.by, s, err)
		}
	}
	k := &Keys{Dir: t.TempDir()}
	if _, err := k.Box(ctx, "../x"); err == nil {
		t.Error("a part of any name")
	}
	// A key that can't be opened is never replaced by a new one.
	if err := os.WriteFile(filepath.Join(k.Dir, "root.cred"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Box(ctx, Root); err == nil {
		t.Error("made a new key beside one it can't open")
	}
}

func TestFromService(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CREDENTIALS_DIRECTORY", dir)
	if b, err := FromService(Gateway); err != nil || b.Ready() {
		t.Fatalf("no key: %v, %v", b.Ready(), err)
	}
	if err := os.WriteFile(filepath.Join(dir, Credential(Gateway)), bytes.Repeat([]byte{7}, KeySize), 0o400); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CREDENTIALS_DIRECTORY", dir)
	b, err := FromService(Gateway)
	if err != nil || !b.Ready() || os.Getenv("CREDENTIALS_DIRECTORY") != "" {
		t.Fatalf("%v, %v", b.Ready(), err)
	}
	text, _ := testBox(t).Seal("a", "x")
	if s, _ := b.Open("a", text); s != "x" {
		t.Error("another key")
	}
}
