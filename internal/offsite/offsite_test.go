package offsite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/execx"
	"cirrusux/internal/seal"
)

func sftpSettings() Settings {
	return Settings{Kind: SFTP, Host: "nas.example.net", Port: 22, User: "copy", Folder: "backups/home", Keep: 2}
}

func s3Settings() Settings {
	return Settings{Kind: S3, Endpoint: "https://s3.example.com", Region: "eu-1", Bucket: "home-backups", AccessKey: "AK0001", Keep: 2}
}

func TestCheck(t *testing.T) {
	for _, s := range []Settings{sftpSettings(), s3Settings()} {
		if err := s.Check(); err != nil {
			t.Errorf("%s refused: %v", s.Kind, err)
		}
	}
	bad := map[string]func(*Settings, *Settings){
		"host is an option": func(a, _ *Settings) { a.Host = "-oProxyCommand=x" },
		"host with a line":  func(a, _ *Settings) { a.Host = "nas\nx" },
		"user is an option": func(a, _ *Settings) { a.User = "-l" },
		"no port":           func(a, _ *Settings) { a.Port = 0 },
		"no folder":         func(a, _ *Settings) { a.Folder = "" },
		"folder goes up":    func(a, _ *Settings) { a.Folder = "a/../../etc" },
		"folder with space": func(a, _ *Settings) { a.Folder = "a b" },
		"negative keep":     func(a, _ *Settings) { a.Keep = -1 },
		"mixed kinds":       func(a, _ *Settings) { a.Bucket = "home-backups" },
		"endpoint no url":   func(_, b *Settings) { b.Endpoint = "s3.example.com" },
		"endpoint password": func(_, b *Settings) { b.Endpoint = "https://a:b@s3.example.com" },
		"endpoint path":     func(_, b *Settings) { b.Endpoint = "https://s3.example.com/x" },
		"endpoint file":     func(_, b *Settings) { b.Endpoint = "file:///etc" },
		"bucket path":       func(_, b *Settings) { b.Bucket = "../x" },
		"key with a line":   func(_, b *Settings) { b.AccessKey = "abc\ndef" },
		"other kind":        func(_, b *Settings) { b.Kind = "local" },
	}
	for name, change := range bad {
		a, b := sftpSettings(), s3Settings()
		change(&a, &b)
		if a.Check() == nil && b.Check() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestParseRequestNeverQuotesTheSecret(t *testing.T) {
	for _, raw := range []string{`{"kind":"s3","secret":"hush-hush"`, `{"kind":"s3","secret":"hush-hush","x":1}`, `{"kind":"s3","endpoint":"https://s3.example.com","bucket":"home-backups","accessKey":"AK0001","secret":"hush-hush\n"}`} {
		if _, err := ParseRequest([]byte(raw)); err == nil || strings.Contains(err.Error(), "hush") {
			t.Errorf("%s: %v", raw, err)
		}
	}
}

// fake stands in for rclone and the ssh tools: the other place is a folder.
func testBox() (*seal.Box, error) { return seal.New(bytes.Repeat([]byte{5}, seal.KeySize)) }

type fake struct {
	t      *testing.T
	there  string
	calls  []string
	short  bool   // uploads arrive cut off
	refuse string // the rclone command that fails
}

func (f *fake) run(_ context.Context, env []string, name string, args ...string) ([]byte, error) {
	line := name + " " + strings.Join(args, " ")
	if strings.Contains(line, "hush") {
		f.t.Errorf("a secret on a command line: %s", line)
	}
	switch name {
	case "ssh-keygen":
		if args[0] == "-l" {
			return []byte("256 SHA256:abc nas.example.net (ED25519)\n"), nil
		}
		f.t.Errorf("unexpected: %s", line)
		return nil, nil
	case "ssh-keyscan":
		return []byte("# hi\nnas.example.net ssh-rsa BBBB\nnas.example.net ssh-ed25519 AAAA\n"), nil
	}
	args = args[8:] // the retry and time limits
	f.calls = append(f.calls, args[0])
	if f.refuse == args[0] {
		return nil, errors.New("permission denied")
	}
	path := func(s string) string { return filepath.Join(f.there, filepath.Base(s)) }
	switch args[0] {
	case "mkdir":
		return nil, nil
	case "lsjson":
		es, _ := os.ReadDir(f.there)
		out := []entry{}
		for _, e := range es {
			fi, _ := e.Info()
			out = append(out, entry{e.Name(), fi.Size()})
		}
		return json.Marshal(out)
	case "copyto":
		b, err := os.ReadFile(args[2])
		if f.short {
			b = b[:1]
		}
		return nil, errors.Join(err, os.WriteFile(path(args[3]), b, 0o600))
	case "deletefile":
		return nil, os.Remove(path(args[1]))
	}
	f.t.Fatalf("unexpected: %s", line)
	return nil, nil
}

func names(t *testing.T, dir string) []string {
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func put(t *testing.T, dir string, list ...string) {
	for _, n := range list {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("data of "+n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func day(n string) string { return "homeserver-system-2026-12-" + n + "_033000.tar.zst.age" }

func setUp(t *testing.T, s Settings) (Store, *fake, string) {
	f := &fake{t: t, there: t.TempDir()}
	st := Store{Dir: filepath.Join(t.TempDir(), "copy"), Run: f.run, Now: time.Now, Box: testBox}
	q := Request{Settings: s}
	if s.Kind == S3 {
		q.Secret = "hush-hush"
	}
	if err := st.Set(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	return st, f, t.TempDir()
}

func TestCopySendsWhatIsMissingAndKeepsTheNewest(t *testing.T) {
	for _, s := range []Settings{sftpSettings(), s3Settings()} {
		st, f, dir := setUp(t, s)
		put(t, dir, day("20"), day("21"), day("22"), day("23")+".partial", "notes.txt", "homeserver-system-old.tar.zst")
		put(t, f.there, day("19"), "someone-elses.tar.zst.age")
		if err := st.Copy(context.Background(), dir, "homeserver-system-", func(string) {}); err != nil {
			t.Fatal(err)
		}
		if got, want := names(t, f.there), []string{day("21"), day("22"), "someone-elses.tar.zst.age"}; !slices.Equal(got, want) {
			t.Errorf("%s: there now: %v", s.Kind, got)
		}
		if l := st.Status(context.Background()).Last; l == nil || !l.OK || l.Copied != 2 || l.Kept != 2 {
			t.Errorf("%s: last = %+v", s.Kind, l)
		}
		// Again: nothing to do.
		f.calls = nil
		if err := st.Copy(context.Background(), dir, "homeserver-system-", func(string) {}); err != nil || slices.Contains(f.calls, "copyto") || slices.Contains(f.calls, "deletefile") {
			t.Errorf("%s: second run: %v %v", s.Kind, f.calls, err)
		}
	}
}

func TestCopyThatFailsDeletesNothing(t *testing.T) {
	st, f, dir := setUp(t, sftpSettings())
	put(t, dir, day("21"), day("22"))
	put(t, f.there, day("18"), day("19"))
	f.short = true
	err := st.Copy(context.Background(), dir, "homeserver-system-", func(string) {})
	if err == nil || !strings.Contains(err.Error(), "arrive whole") || !slices.Contains(names(t, f.there), day("18")) {
		t.Errorf("cut off: %v, %v", err, names(t, f.there))
	}
	if l := st.Status(context.Background()).Last; l == nil || l.OK || l.Error == "" {
		t.Errorf("last = %+v", l)
	}
	// The next run sends the cut-off one again.
	f.short = false
	if err := st.Copy(context.Background(), dir, "homeserver-system-", func(string) {}); err != nil {
		t.Error(err)
	}
	f.refuse = "lsjson"
	if err := st.Copy(context.Background(), dir, "homeserver-system-", func(string) {}); err == nil {
		t.Error("an unreadable place counted as a good copy")
	}
}

func TestSetAndOff(t *testing.T) {
	st, _, dir := setUp(t, sftpSettings())
	got := st.Status(context.Background())
	if !strings.HasSuffix(got.PublicKey, " cirrusux-backup-copy") || got.HostKey != "SHA256:abc" || got.Where != "backups/home on nas.example.net" {
		t.Errorf("status %+v", got)
	}
	if b, _ := os.ReadFile(st.file(hostsFile)); string(b) != "nas.example.net ssh-ed25519 AAAA\nnas.example.net ssh-rsa BBBB\n" {
		t.Errorf("known hosts %q", b)
	}
	if fi, _ := os.Stat(st.Dir); fi.Mode().Perm() != 0o700 {
		t.Errorf("folder mode %v", fi.Mode())
	}
	// A bucket needs its secret the first time, and keeps it after.
	if err := st.Set(context.Background(), Request{Settings: s3Settings()}); err == nil {
		t.Error("a bucket without a secret key was accepted")
	}
	if err := st.Set(context.Background(), Request{Settings: s3Settings(), Secret: "hush-hush"}); err != nil {
		t.Fatal(err)
	}
	s := s3Settings()
	s.Keep = 9
	if err := st.Set(context.Background(), Request{Settings: s}); err != nil {
		t.Error(err)
	}
	if b, _ := json.Marshal(st.Status(context.Background())); strings.Contains(string(b), "hush") {
		t.Errorf("the status holds the secret: %s", b)
	}
	// The kept secret mustn't go to another address.
	s.Endpoint = "https://other.example.com"
	if err := st.Set(context.Background(), Request{Settings: s}); err == nil {
		t.Error("the old secret was kept for a new address")
	}
	if err := st.Off(); err != nil || st.Settings() != nil || st.has(secretFile) {
		t.Errorf("off: %v", err)
	}
	if err := st.Copy(context.Background(), dir, "x-", func(string) {}); err != nil {
		t.Errorf("copying while off: %v", err)
	}
}

// With the real tools: rclone serves the other place over SFTP itself.
func TestCopyWithRclone(t *testing.T) {
	for _, tool := range []string{"rclone", "ssh-keygen", "ssh-keyscan"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " isn't installed")
		}
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	there, keys := t.TempDir(), filepath.Join(t.TempDir(), "keys")
	st := Store{Dir: filepath.Join(t.TempDir(), "copy"), Now: time.Now, Run: RunTool, Box: testBox}
	// The key is made before the server starts, as the owner would add it.
	os.MkdirAll(st.Dir, 0o700)
	if out, err := execx.Run(context.Background(), execx.Options{Combined: true}, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", st.file(keyFile)); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	// As 0.16.0 left it: a file in the open, locked the first time it is read.
	pub, _ := os.ReadFile(st.file(keyFile + ".pub"))
	os.WriteFile(keys, pub, 0o600)
	cmd := exec.Command("rclone", "serve", "sftp", there, "--addr", "127.0.0.1:"+strconv.Itoa(port), "--authorized-keys", keys)
	cmd.Env = append(os.Environ(), "XDG_CACHE_HOME="+t.TempDir(), "HOME="+t.TempDir())
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	s := Settings{Kind: SFTP, Host: "127.0.0.1", Port: port, User: "copy", Folder: "home/backups", Keep: 1}
	for i := 0; ; i++ {
		if err = st.Set(context.Background(), Request{Settings: s}); err == nil {
			break
		}
		if i == 40 {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	dir := t.TempDir()
	put(t, dir, day("20"))
	if err := st.Copy(context.Background(), dir, "homeserver-system-", func(string) {}); err != nil {
		t.Fatal(err)
	}
	put(t, dir, day("21"))
	if err := st.Copy(context.Background(), dir, "homeserver-system-", func(string) {}); err != nil {
		t.Fatal(err)
	}
	if got := names(t, filepath.Join(there, "home/backups")); !slices.Equal(got, []string{day("21")}) {
		t.Errorf("there: %v", got)
	}
	if raw, _ := os.ReadFile(st.file(keyFile)); !seal.Sealed(string(raw)) {
		t.Error("the key is still in the open")
	}
	if got := st.Status(context.Background()); !strings.HasPrefix(got.HostKey, "SHA256:") {
		t.Errorf("host key %q", got.HostKey)
	}
	// Another machine at that address is refused.
	os.WriteFile(st.file(hostsFile), []byte("[127.0.0.1]:"+strconv.Itoa(port)+" "+strings.Join(strings.Fields(string(pub))[:2], " ")+"\n"), 0o600)
	if err := st.Copy(context.Background(), dir, "homeserver-system-", func(string) {}); err == nil {
		t.Error("a changed host key was accepted")
	}
}

// The key it makes, and a bucket's secret, are never files in the open; an
// older release can still have them back.
func TestSecretsAreLocked(t *testing.T) {
	st, _, _ := setUp(t, Settings{Kind: SFTP, Host: "nas.example.net", Port: 22, User: "copy", Folder: "b"})
	raw, _ := os.ReadFile(st.file(keyFile))
	pub, _ := os.ReadFile(st.file(keyFile + ".pub"))
	if !seal.Sealed(string(raw)) || !strings.HasPrefix(string(pub), "ssh-ed25519 ") || !strings.HasSuffix(string(pub), " cirrusux-backup-copy\n") {
		t.Errorf("the key: %.30q %q", raw, pub)
	}
	env, err := st.environment(*st.Settings())
	if err != nil || !strings.Contains(strings.Join(env, " "), `KEY_PEM=-----BEGIN OPENSSH PRIVATE KEY-----\n`) {
		t.Errorf("rclone gets %v", err)
	}
	st, _, _ = setUp(t, Settings{Kind: S3, Endpoint: "https://s3.example.com", Bucket: "home-backups", AccessKey: "AK0001"})
	if raw, _ := os.ReadFile(st.file(secretFile)); !seal.Sealed(string(raw)) {
		t.Errorf("the secret: %q", raw)
	}
	if err := st.Unlock(); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(st.file(secretFile)); string(raw) != "hush-hush" {
		t.Errorf("opened: %q", raw)
	}
	if err := st.Lock(); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(st.file(secretFile)); !seal.Sealed(string(raw)) {
		t.Errorf("locked again: %q", raw)
	}
}
