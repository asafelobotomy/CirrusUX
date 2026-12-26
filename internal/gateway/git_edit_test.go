package gateway

import (
	"net/http"
	"strings"
	"testing"

	"cirrusux/internal/build"
)

func TestPanelChanges(t *testing.T) {
	p := newPushRepo(t)
	p.push("main", map[string]string{"a.txt": "one\n", build.File: testPipeline})
	first := runGit(t, p.work, "rev-parse", "HEAD")
	put := func(body string) (int, string) {
		w := do(p.h, "PUT", "/api/git/repos/notes/file", body, actor)
		return w.Code, w.Body.String()
	}
	if w := do(p.h, "PUT", "/api/git/me", `{"name":"Owner","emails":["o@example.com"]}`, actor); w.Code != http.StatusOK {
		t.Fatalf("profile: %d %s", w.Code, w.Body)
	}
	p.action(`{"action":"git_branch_create","args":{"name":"notes","branch":"work","ref":"main"}}`)
	code, body := put(`{"branch":"work","path":"a.txt","content":"two\n","message":"Two","was":"` + first + `"}`)
	if code != http.StatusOK || !strings.Contains(body, `"commit"`) {
		t.Fatalf("edit: %d %s", code, body)
	}
	refs, _ := p.s.git.Refs(t.Context(), "notes")
	made := refs["refs/heads/work"]
	if made == first || refs["refs/heads/main"] != first {
		t.Fatalf("after the edit: %v", refs)
	}
	if code, body := put(`{"branch":"work","path":"a.txt","content":"three\n","message":"Three","was":"` + first + `"}`); code != http.StatusConflict && code != http.StatusBadRequest || !strings.Contains(body, "CG-714") {
		t.Errorf("a stale edit: %d %s", code, body)
	}
	// Taking it back, and undoing that by the action Activity offers.
	p.action(`{"action":"git_revert","args":{"name":"notes","branch":"work","sha":"` + made + `"}}`)
	if b, _ := p.s.git.Blob(t.Context(), "notes", "work", "a.txt"); b.Text != "one\n" {
		t.Errorf("after the revert: %q", b.Text)
	}
	// main moves; work is rebased onto it. The default branch itself can't be.
	if code, body := put(`{"branch":"main","path":"b.txt","content":"b\n","message":"Add b"}`); code != http.StatusOK {
		t.Fatalf("edit of main: %d %s", code, body)
	}
	p.action(`{"action":"git_rebase","args":{"name":"notes","branch":"work","ref":"main"}}`)
	if b, err := p.s.git.Blob(t.Context(), "notes", "work", "b.txt"); err != nil || b.Text != "b\n" {
		t.Errorf("after the rebase: %v", err)
	}
	if err := p.s.panelMay(t.Context(), "notes", "main", true); err == nil {
		t.Error("the protected default branch could be rebased")
	}
	// A default branch that asks for passed builds isn't edited here.
	p.s.buildSettings.set("notes", BuildSettings{Require: true})
	if code, body := put(`{"branch":"main","path":"a.txt","content":"x\n","message":"X"}`); code == http.StatusOK || !strings.Contains(body, "CG-220") {
		t.Errorf("an edit of a branch that needs builds: %d %s", code, body)
	}
	if code, body := put(`{"branch":"work","path":"a.txt","content":"x\n","message":"X"}`); code != http.StatusOK {
		t.Errorf("an edit of another branch: %d %s", code, body)
	}
}
