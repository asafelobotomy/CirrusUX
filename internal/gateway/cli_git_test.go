package gateway

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestGitPassEnds(t *testing.T) {
	cfg := testConfig()
	cfg.Git, cfg.GitDir = true, t.TempDir()
	s, h := newTestServerWith(t, cfg)
	secret, id := addCLIKey(t, h, mcpFull)
	pass := func() string {
		w := do(h, "POST", "/cli/api/cli/git", "", auth(secret))
		var v struct{ Password string }
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 || v.Password == "" {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return v.Password
	}
	in := func(p string) bool {
		c, ok, err := s.gitByPass(p)
		if !ok {
			t.Fatal("not taken for a pass")
		}
		return err == nil && c.CanPush && c.Repo == ""
	}
	p := pass()
	if !in(p) {
		t.Error("a fresh pass isn't accepted")
	}
	if in(gitPassPrefix + "made-up") {
		t.Error("a made-up pass is accepted")
	}
	s.cli.now = func() time.Time { return time.Now().Add(gitPassFor) }
	if in(p) {
		t.Error("it works for longer than an hour")
	}
	s.cli.now = time.Now
	if !in(p) {
		t.Fatal("the clock went back, and the pass didn't")
	}
	if w := do(h, "DELETE", "/api/cli/keys/"+id, "", ownerPost); w.Code != http.StatusNoContent {
		t.Fatal(w.Code)
	}
	if in(p) {
		t.Error("it outlives its key")
	}
	// The key itself is no password for git, and the panel makes no passes.
	if _, ok, _ := s.gitByPass(secret); ok {
		t.Error("the key was taken for a pass")
	}
	if w := do(h, "POST", "/api/cli/git", "", ownerPost); w.Code != http.StatusForbidden {
		t.Errorf("the panel got a pass: %d", w.Code)
	}
	look, _ := addCLIKey(t, h, mcpLook)
	if w := do(h, "POST", "/cli/api/cli/git", "", auth(look)); w.Code != http.StatusForbidden || w.Header().Get(problemHeader) != "level" {
		t.Errorf("a view only key got a pass: %d", w.Code)
	}
}

func TestGitPassesAreLimited(t *testing.T) {
	st := openCLI(t.TempDir() + "/cli.json")
	for range maxGitPasses + 5 {
		st.pass(CLIKey{ID: "x"})
	}
	if len(st.passes) != maxGitPasses {
		t.Errorf("%d passes kept", len(st.passes))
	}
	st.now = func() time.Time { return time.Now().Add(2 * gitPassFor) }
	st.pass(CLIKey{ID: "x"})
	if len(st.passes) != 1 {
		t.Errorf("%d passes kept once they ended", len(st.passes))
	}
}
