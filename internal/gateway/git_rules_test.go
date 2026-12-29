package gateway

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// tryPush pushes the work tree's branch and returns what git said.
func (p *pushRepo) tryPush(files map[string]string, opts ...string) (string, error) {
	p.t.Helper()
	for name, body := range files {
		os.MkdirAll(filepath.Dir(p.work+"/"+name), 0o755)
		writeFile(p.t, p.work+"/"+name, body)
	}
	runGit(p.t, p.work, "add", "-A")
	runGit(p.t, p.work, "commit", "-q", "-m", "change")
	cmd := exec.Command("git", append(append([]string{"push"}, opts...), "origin", "HEAD:main")...)
	cmd.Dir = p.work
	cmd.Env = append(cmd.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestPushRules(t *testing.T) {
	p := newPushRepo(t)
	p.push("main", map[string]string{"a.txt": "one"})
	key := "-----BEGIN OPENSSH " + "PRIVATE KEY-----\nabc\n"
	// A secret is refused by default, and the secret itself isn't printed.
	out, err := p.tryPush(map[string]string{"deploy/id": "x\n" + key})
	if err == nil || !strings.Contains(out, "CirrusUX CG-212:") || strings.Contains(out, "CG-208") || !strings.Contains(out, "deploy/id line 2: looks like a private key") || strings.Contains(out, "abc") {
		t.Fatalf("a push with a key: %v\n%s", err, out)
	}
	head := runGit(t, p.work, "rev-parse", "HEAD")
	if refs, _ := p.s.git.Refs(t.Context(), "notes"); refs["refs/heads/main"] == head {
		t.Fatal("the refused push moved main")
	}
	// Said not to be one, it goes.
	if out, err := p.tryPush(map[string]string{"b.txt": "two"}, "-o", "allow-secrets"); err != nil {
		t.Fatalf("with allow-secrets: %v\n%s", err, out)
	}
	// What is already here isn't checked again.
	if out, err := p.tryPush(map[string]string{"c.txt": "three"}); err != nil {
		t.Fatalf("a later push: %v\n%s", err, out)
	}

	for _, bad := range []string{
		`{"action":"git_push_rules","args":{"name":"notes","secrets":"maybe","max_file":"0","blocked":""}}`,
		`{"action":"git_push_rules","args":{"name":"notes","secrets":"on","max_file":"-1","blocked":""}}`,
		`{"action":"git_push_rules","args":{"name":"notes","secrets":"on","max_file":"0","blocked":"a/b"}}`,
	} {
		if w := do(p.h, "POST", "/api/actions", bad, actor); w.Code != 400 {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
	p.action(`{"action":"git_push_rules","args":{"name":"notes","secrets":"off","max_file":"1","blocked":".env *.pem"}}`)
	var r struct {
		Rules struct {
			Secrets   bool
			MaxFileMB int
			Blocked   []string
		}
	}
	getJSON(t, p.h, "/api/git/repos/notes", &r)
	if r.Rules.Secrets || r.Rules.MaxFileMB != 1 || len(r.Rules.Blocked) != 2 {
		t.Fatalf("%+v", r)
	}
	if out, err := p.tryPush(map[string]string{"k2": key}); err != nil {
		t.Fatalf("a key with the check off: %v\n%s", err, out)
	}
	out, err = p.tryPush(map[string]string{"conf/.env": "A=1", "big.bin": strings.Repeat("x", 2<<20), "cert.pem": "c"})
	if err == nil || !strings.Contains(out, "conf/.env: files named .env") || !strings.Contains(out, "cert.pem") || !strings.Contains(out, "big.bin: 2.0 MiB, and the largest file taken here is 1 MiB") {
		t.Fatalf("blocked names and a large file: %v\n%s", err, out)
	}
}
