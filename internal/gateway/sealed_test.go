package gateway

import (
	"encoding/json"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/people"
	"cirrusux/internal/seal"
	"cirrusux/internal/sshsig"
)

// putSecrets fills a data folder with one of each secret, locked with
// testBox and saying PLAIN inside, and returns the terminal's key.
func putSecrets(t *testing.T, dir string) string {
	t.Helper()
	key, err := sshsig.NewPrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	private := string(sshsig.MarshalPrivateKey(key, "PLAIN"))
	box, at := testBox(), func(name string) string { return filepath.Join(dir, name) }
	for _, err := range []error{
		os.MkdirAll(at("terminal"), 0o700),
		putStore(box, at("build-secrets.json"), `{"site":{"DEPLOY":{"value":"PLAIN-build"}}}`, (*buildSecrets).each),
		putStore(box, at("git-mirror.json"), `{"token":"PLAIN-git","default":{"mode":"off"},"own":{"site":{"token":"PLAIN-own"}},"repos":{"site":{"url":"https://example.com/x"}}}`, (*mirrorFile).each),
		putStore(box, at("models.json"), `{"connections":[{"id":"m1","kind":"openai","base":"https://api.openai.com/v1","key":"PLAIN-model"}]}`, (*modelDoc).each),
		putStore(box, at("git-webhooks.json"), `{"repos":{"site":[{"id":"h1","url":"https://example.com/PLAIN-hook","secret":"PLAIN-sign"}]}}`, (*webhookFile).each),
		putStore(box, at("notices.json"), `{"url":"https://ntfy.example/PLAIN-topic","format":"ntfy"}`, (*noticeFile).each),
		putStore(box, at("mcp.json"), `{"on":true,"secret":"PLAIN-mcp"}`, (*mcpDoc).each),
		box.WriteFile(at("build-signing-key"), secretBuildKey, []byte(strings.Repeat("ab", 32))),
		box.WriteFile(at("terminal/id_ed25519"), secretTerminalKey, []byte(private)),
		os.WriteFile(at("terminal/id_ed25519.pub"), []byte("ssh-ed25519 AAAA x\n"), 0o600),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	st := people.Load(at("people.json"), box, []string{"me@example.com"}, true)
	if err := st.Update("me@example.com", func(p *people.Person) error {
		p.TOTP = &people.TOTP{Secret: "PLAINPLAINPLAINPLAINPLAINPLAINPL"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return private
}

// putStore writes a store's file as the gateway does.
func putStore[T any](box *seal.Box, path, text string, each func(*T, eachSecret)) error {
	var doc T
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		return err
	}
	return writeSealed(box, path, doc, each)
}

func sealedServer(t *testing.T, dir string, box *seal.Box) *Server {
	t.Helper()
	cfg := testConfig()
	cfg.DataDir, cfg.GitDir, cfg.Git, cfg.Box = dir, filepath.Join(dir, "git"), true, box
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(cfg, store, NewPower(PowerOptions{}), nil)
	t.Cleanup(s.Close)
	return s
}

func checkOpened(t *testing.T, s *Server) {
	t.Helper()
	if v, missing := s.secrets.values("site", []string{"DEPLOY"}); v["DEPLOY"] != "PLAIN-build" || missing != nil {
		t.Errorf("build secret: %v", v)
	}
	if m := s.mirror.f; m.Token != "PLAIN-git" || m.Own["site"].Token != "PLAIN-own" {
		t.Errorf("GitHub tokens: %+v", m)
	}
	if k := s.models.read().Conns[0].Key; k != "PLAIN-model" {
		t.Errorf("model key: %q", k)
	}
	if h := s.webhooks.f.Repos["site"][0]; h.URL != "https://example.com/PLAIN-hook" || h.Secret != "PLAIN-sign" {
		t.Errorf("webhook: %+v", h)
	}
	if s.notices.f.URL != "https://ntfy.example/PLAIN-topic" || s.mcp.read().Secret != "PLAIN-mcp" {
		t.Errorf("notices %q, apps %q", s.notices.f.URL, s.mcp.read().Secret)
	}
	if err := s.people.Broken(); err != nil {
		t.Error(err)
	}
	if _, err := s.mirror.buildKey.get(); err != nil {
		t.Error(err)
	}
	if _, err := s.terminalKey(); err != nil {
		t.Error(err)
	}
}

// No secret is on the disk in the open, and all of them work, then and
// after a restart. One somebody put there unlocked isn't used.
func TestSecretsAreLocked(t *testing.T) {
	dir := t.TempDir()
	private := putSecrets(t, dir)
	checkOpened(t, sealedServer(t, dir, testBox()))
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(p)
		for _, plain := range []string{"PLAIN", strings.Repeat("ab", 32), "PRIVATE KEY", strings.Split(private, "\n")[2]} {
			if strings.Contains(string(raw), plain) {
				t.Errorf("%s has a plain secret", p)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	checkOpened(t, sealedServer(t, dir, testBox()))
	os.WriteFile(filepath.Join(dir, "build-secrets.json"), []byte(`{"site":{"DEPLOY":{"value":"in the open"}}}`), 0o600)
	if _, missing := sealedServer(t, dir, testBox()).secrets.values("site", []string{"DEPLOY"}); len(missing) != 1 {
		t.Error("a secret in the open was used")
	}
}

// Started without its key, the gateway says so and saves nothing new plain;
// with the key back everything is as it was, also what was saved meanwhile.
func TestKeyMissingForAWhile(t *testing.T) {
	dir := t.TempDir()
	putSecrets(t, dir)
	sealedServer(t, dir, testBox())

	s := sealedServer(t, dir, &seal.Box{})
	if s.people.Broken() == nil {
		t.Error("the accounts opened without the second step's secret")
	}
	if l := s.notices.view().List; len(l) == 0 || l[0].Kind != NoticeSecurity {
		t.Errorf("no notice: %+v", l)
	}
	if _, missing := s.secrets.values("site", []string{"DEPLOY"}); len(missing) != 1 {
		t.Error("a secret that can't be opened went to a build")
	}
	if _, err := s.secrets.set("site", "NEW", "NEW-plain"); err == nil {
		t.Error("a new secret was saved without a key")
	}
	s.mirrorSave("site", func(m *mirrorState) { m.Error = "x" })
	if raw, _ := os.ReadFile(filepath.Join(dir, "git-mirror.json")); !strings.Contains(string(raw), `"error": "x"`) {
		t.Errorf("the rest of a store can't be saved: %s", raw)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "build-secrets.json")); strings.Contains(string(raw), "NEW-plain") {
		t.Error("the new secret is on disk")
	}
	checkOpened(t, sealedServer(t, dir, testBox()))
}

// ssh gets at the terminal's key through the agent, never as a file.
func TestTerminalKeyThroughAgent(t *testing.T) {
	s := sealedServer(t, t.TempDir(), testBox())
	line, err := s.terminalKey()
	if err != nil || !strings.HasPrefix(line, "ssh-ed25519 ") || !strings.Contains(line, terminalKeyName) {
		t.Fatalf("%q, %v", line, err)
	}
	opts := s.keyOptions()
	sock := strings.TrimPrefix(opts[len(opts)-1], "IdentityAgent=")
	add, err := exec.LookPath("ssh-add")
	if err != nil {
		t.Skip("no ssh-add")
	}
	cmd := exec.Command(add, "-L")
	cmd.Env = []string{"SSH_AUTH_SOCK=" + sock}
	out, err := cmd.CombinedOutput()
	if f := strings.Fields(line); err != nil || !strings.Contains(string(out), f[1]) {
		t.Errorf("ssh-add: %v %s", err, out)
	}
	if again := s.keyOptions(); again[len(again)-1] != opts[len(opts)-1] {
		t.Error("a second agent for the same key")
	}
	sshWithKey(t, line, opts)
	s.Close()
	if _, err := os.Stat(sock); err == nil {
		t.Error("the agent's socket is still there")
	}
}

// sshWithKey signs in to a real SSH server with the terminal's options.
func sshWithKey(t *testing.T, public string, opts []string) {
	t.Helper()
	sshd, err := exec.LookPath("sshd")
	if err != nil || os.Getuid() != 0 {
		t.Log("no real sign-in: that needs sshd, and root to run it")
		return
	}
	dir := t.TempDir()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(l.Addr().String())
	l.Close()
	host := filepath.Join(dir, "host")
	key, _ := sshsig.NewPrivateKey()
	os.WriteFile(host, sshsig.MarshalPrivateKey(key, "host"), 0o600)
	os.WriteFile(filepath.Join(dir, "keys"), []byte(public+"\n"), 0o600)
	os.MkdirAll("/run/sshd", 0o755)
	server := exec.CommandContext(t.Context(), sshd, "-D", "-e", "-f", "/dev/null", "-h", host, "-p", port, "-o", "ListenAddress=127.0.0.1",
		"-o", "AuthorizedKeysFile="+filepath.Join(dir, "keys"), "-o", "StrictModes=no", "-o", "PermitRootLogin=yes", "-o", "PidFile=none")
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { server.Process.Kill(); server.Wait() }()
	args := append(slices.Clone(opts), "-F", "/dev/null", "-p", port, "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "root@127.0.0.1", "echo signed in")
	var out []byte
	for range 30 {
		if out, err = exec.Command("ssh", args...).CombinedOutput(); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil || !strings.Contains(string(out), "signed in") {
		t.Errorf("ssh with the terminal's key: %v %s", err, out)
	}
}
