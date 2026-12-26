package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cirrusux/internal/build"
	"cirrusux/internal/githost"
)

func with(h map[string]string, kv ...string) map[string]string {
	out := map[string]string{}
	for k, v := range h {
		out[k] = v
	}
	for i := 0; i < len(kv); i += 2 {
		out[kv[i]] = kv[i+1]
	}
	return out
}

func TestReleaseMadeInThePanel(t *testing.T) {
	p := newPushRepo(t)
	p.setBuildSettings("yes", "no")
	p.push("main", map[string]string{build.File: testPipeline, ".cirrus/release.yml": "tags:\n  - v*\n" + testPipeline})
	waitFor(t, "the branch's build", func() bool { return len(p.builds()) == 1 })
	head := runGit(t, p.work, "rev-parse", "HEAD")
	const at = "/api/git/repos/notes/releases"

	var notes struct{ Notes string }
	getJSON(t, p.h, "/api/git/repos/notes/release-notes?tag=v1.0.0", &notes)
	if !strings.HasPrefix(notes.Notes, "The first release.") {
		t.Errorf("notes offered: %q", notes.Notes)
	}

	// A draft makes no tag and starts nothing.
	w := do(p.h, "POST", at, `{"tag":"v1.0.0","message":"One","draft":true,"title":"First"}`, actor)
	var rel githost.Release
	json.Unmarshal(w.Body.Bytes(), &rel)
	if w.Code != http.StatusCreated || !rel.Draft || rel.Title != "First" || rel.Target != head || !rel.NotesWritten {
		t.Fatalf("draft: %d %s", w.Code, w.Body)
	}
	if refs, _ := p.s.git.Refs(t.Context(), "notes"); refs["refs/tags/v1.0.0"] != "" {
		t.Error("a draft made its tag")
	}
	if e := lastAudit(p.s); e.What != "Made a draft release of notes v1.0.0" || e.UndoAction == nil || e.UndoAction.Action != "git_release_delete" {
		t.Errorf("audit: %+v", e)
	}
	if w := do(p.h, "POST", at, `{"tag":"v1.0.0"}`, actor); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "CG-322") {
		t.Errorf("a second release of the tag: %d %s", w.Code, w.Body)
	}
	if w := do(p.h, "POST", at, `{"tag":"v9","github":true}`, actor); !strings.Contains(w.Body.String(), "CG-530") {
		t.Errorf("on GitHub with copies off: %d %s", w.Code, w.Body)
	}

	// Files go up and come down as they were.
	file := at + "/" + rel.ID + "/files/app.bin"
	if w := do(p.h, "PUT", file, "the program", actor); w.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", w.Code, w.Body)
	}
	if w := do(p.h, "PUT", file, "another", actor); w.Code != http.StatusConflict {
		t.Errorf("over a file that is there: %d %s", w.Code, w.Body)
	}
	if w := do(p.h, "GET", file, "", owner); w.Body.String() != "the program" || w.Header().Get("Content-Disposition") != "attachment; filename=app.bin" {
		t.Errorf("download: %d %q %v", w.Code, w.Body, w.Header())
	}

	// The branch moves on; publishing tags what the draft was made at.
	p.push("main", map[string]string{"later.txt": "x"})
	waitFor(t, "the next build", func() bool { return len(p.builds()) == 2 })
	w = do(p.h, "PUT", at+"/"+rel.ID, `{"draft":false,"notes":"Mine","message":"One"}`, actor)
	rel = githost.Release{}
	json.Unmarshal(w.Body.Bytes(), &rel)
	if w.Code != 200 || rel.Draft || rel.Notes != "Mine" || rel.NotesWritten || rel.Published == nil || rel.Commit != head {
		t.Fatalf("publish: %d %s", w.Code, w.Body)
	}
	repo, _ := p.s.git.Info(t.Context(), "notes")
	if len(repo.Tags) != 1 || !repo.Tags[0].Annotated || repo.Tags[0].Commit != head || repo.Tags[0].Subject != "One" {
		t.Fatalf("the tag: %+v", repo.Tags)
	}
	// The tag builds as a pushed one would.
	waitFor(t, "the tag's build", func() bool { b := p.builds(); return len(b) == 3 && b[0].Tag && b[0].File == "release" })

	// Deleting is an action with an undo, and needs the release's own tag.
	if _, c := postGit(t, p.h, ActionReq{Action: "git_release_delete", Args: gitArgs{"name": "notes", "id": rel.ID, "tag": "v2"}}); c.State != "failed" {
		t.Errorf("with another tag: %+v", c)
	}
	list := func() (l []releaseView) { getJSON(t, p.h, at, &l); return l }
	postGit(t, p.h, ActionReq{Action: "git_release_file_delete", Args: gitArgs{"name": "notes", "id": rel.ID, "tag": "v1.0.0", "file": "app.bin"}})
	if l := list(); len(l) != 1 || len(l[0].Files) != 0 || !l[0].Latest || l[0].TagGone {
		t.Fatalf("without its file: %+v", l)
	}
	postGit(t, p.h, *lastAudit(p.s).UndoAction)
	postGit(t, p.h, ActionReq{Action: "git_release_delete", Args: gitArgs{"name": "notes", "id": rel.ID, "tag": "v1.0.0"}})
	if l := list(); len(l) != 0 {
		t.Fatalf("deleted: %+v", l)
	}
	postGit(t, p.h, *lastAudit(p.s).UndoAction)
	postGit(t, p.h, ActionReq{Action: "git_tag_delete", Args: gitArgs{"name": "notes", "tag": "v1.0.0"}})
	if l := list(); len(l) != 1 || len(l[0].Files) != 1 || !l[0].TagGone {
		t.Fatalf("put back, its tag gone: %+v", l)
	}
}

func TestTagMadeInThePanel(t *testing.T) {
	p := newPushRepo(t)
	p.setBuildSettings("yes", "no")
	p.push("main", map[string]string{build.File: "tags:\n  - v*\n" + testPipeline})
	waitFor(t, "the branch's build", func() bool { return len(p.builds()) == 1 })
	if _, c := postGit(t, p.h, ActionReq{Action: "git_tag_create", Args: gitArgs{"name": "notes", "tag": "v0.1.0", "ref": "main", "message": "Try it"}}); c.State != "done" {
		t.Fatalf("tag: %+v", c)
	}
	waitFor(t, "the tag's build", func() bool { b := p.builds(); return len(b) == 2 && b[0].Tag && b[0].Who == "owner@example.com" })
	repo, _ := p.s.git.Info(t.Context(), "notes")
	if len(repo.Tags) != 1 || repo.Tags[0].Tagger != "owner@example.com" {
		t.Errorf("tagger: %+v", repo.Tags)
	}
	e := lastAudit(p.s)
	if e.What != "Made the tag v0.1.0 in notes" || e.UndoAction == nil {
		t.Fatalf("audit: %+v", e)
	}
	postGit(t, p.h, *e.UndoAction)
	if repo, _ := p.s.git.Info(t.Context(), "notes"); len(repo.Tags) != 0 {
		t.Errorf("after the undo: %+v", repo.Tags)
	}
	if _, c := postGit(t, p.h, ActionReq{Action: "git_tag_create", Args: gitArgs{"name": "notes", "tag": "v0.2.0", "ref": "nowhere"}}); c.State != "failed" || !strings.Contains(c.Error, "CG-306") {
		t.Errorf("at nothing: %+v", c)
	}
}

func TestReleasesWithAToken(t *testing.T) {
	p := newPushRepo(t)
	p.push("main", map[string]string{"a.txt": "1"})
	if err := p.s.git.Create(t.Context(), "other", ""); err != nil {
		t.Fatal(err)
	}
	basic := func(scope, repo string) map[string]string {
		secret, _, err := p.s.gitTokens.Create("owner@example.com", scope+repo, scope, repo, 0)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", "/", nil)
		r.SetBasicAuth("x", secret)
		return map[string]string{"Authorization": r.Header.Get("Authorization")}
	}
	write, read, elsewhere := basic("read-write", "notes"), basic("read", ""), basic("read-write", "other")
	asJSON := []string{"Content-Type", "application/json"}
	const at = "/git/notes/releases"
	for _, c := range []struct {
		what, method, path, body string
		hdr                      map[string]string
		code                     int
		says                     string
	}{
		{"a token that isn't one", "GET", at, "", map[string]string{"Authorization": "Basic eDp5"}, 401, "CG-102"},
		{"reading token", "POST", at, `{"tag":"v1"}`, with(read, asJSON...), 403, "CG-104"},
		{"another repository's token", "GET", at, "", elsewhere, 404, "CG-301"},
		{"a form", "POST", at, `{"tag":"v1"}`, with(write, "Content-Type", "text/plain"), 400, "CG-908"},
		{"another site's page", "POST", at, `{"tag":"v1"}`, with(write, append(asJSON, "Sec-Fetch-Site", "cross-site")...), 400, "CG-908"},
		{"make", "POST", at, `{"tag":"app/v1.0.0","message":"One"}`, with(write, asJSON...), 201, `"tag":"app/v1.0.0"`},
		{"make a draft", "POST", at, `{"tag":"v2.0.0","draft":true}`, with(write, asJSON...), 201, `"draft":true`},
		{"add a file", "PUT", at + "/download/app/v1.0.0/app.bin", "the program", write, 201, `"sha256"`},
		{"add to nothing", "PUT", at + "/download/v3/app.bin", "x", write, 404, "CG-321"},
		{"reading token adds", "PUT", at + "/download/app/v1.0.0/b", "x", read, 403, "CG-104"},
		{"delete", "DELETE", at + "/tag/v2.0.0", "", write, 405, ""},
		{"download", "GET", at + "/download/app/v1.0.0/app.bin", "", read, 200, "the program"},
		{"download, by the clone address", "GET", "/git/notes.git/releases/latest/download/app.bin", "", read, 200, "the program"},
		{"latest", "GET", at + "/latest", "", read, 200, `"latest":true`},
		{"by tag", "GET", at + "/tag/app/v1.0.0", "", read, 200, `"app.bin"`},
		{"a draft, to a writer", "GET", at + "/tag/v2.0.0", "", write, 200, `"draft":true`},
		{"a draft, to a reader", "GET", at + "/tag/v2.0.0", "", read, 404, "CG-321"},
		{"no such file", "GET", at + "/latest/download/nope", "", read, 404, "CG-326"},
		{"nothing there", "GET", at + "/what", "", read, 404, "CG-326"},
	} {
		w := do(p.h, c.method, c.path, c.body, c.hdr)
		if w.Code != c.code || !strings.Contains(w.Body.String(), c.says) {
			t.Errorf("%s: %d %s, want %d %q", c.what, w.Code, w.Body, c.code, c.says)
		}
	}
	if e := lastAudit(p.s); !strings.Contains(e.Who, "token") || e.What != "Added app.bin to the release app/v1.0.0 of notes" {
		t.Errorf("audit: %+v", e)
	}
	// Cloning still works beside it.
	if w := do(p.h, "GET", "/git/notes.git/info/refs?service=git-upload-pack", "", read); w.Code != 200 {
		t.Errorf("clone: %d %s", w.Code, w.Body)
	}
}

func TestDraftFromABuildGoesToGitHubWhenPublished(t *testing.T) {
	p := newPushRepo(t)
	there := fakeGitHub(t, p)
	fake := &fakeReleases{assets: map[string]string{}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	p.s.mirror.gitHub.api, p.s.mirror.gitHub.uploads = srv.URL, srv.URL
	p.wake()
	p.action(`{"action":"git_mirror","args":{"name":"notes","url":"https://github.com/me/notes","mode":"always"}}`)
	do(p.h, "PUT", "/api/git/mirror/token", tokenBody, actor)
	p.push("main", map[string]string{".cirrus/release.yml": "tags:\n  - v*\nartifacts:\n  - dist\nrelease:\n  draft: true\n  prerelease: true\n" + testPipeline})
	p.tag("v1.0.0")
	w := do(p.h, "POST", "/api/git/repos/notes/builds", `{"ref":"v1.0.0","pipeline":"release"}`, actor)
	var asked BuildRun
	json.Unmarshal(w.Body.Bytes(), &asked)
	if w := do(p.h, "GET", "/agent/builds/"+asked.ID, "", agentHdr); w.Code != 200 || strings.Contains(w.Body.String(), "draft") {
		t.Errorf("the server is told about the release: %d %s", w.Code, w.Body)
	}
	run := p.finishByHand("v1.0.0", "release", pack(t, map[string]string{"dist/app.bin": "the program"}))
	waitFor(t, "the draft", func() bool { b, _ := p.s.builds.get(run.ID); return b.Release != nil })
	rel, err := p.s.git.ReleaseOf("notes", "v1.0.0")
	if err != nil || !rel.Draft || !rel.Prerelease || !rel.NotesWritten || !strings.Contains(rel.Notes, "The first release") {
		t.Fatalf("the draft: %+v %v", rel, err)
	}
	fake.mu.Lock()
	if fake.asked != nil {
		t.Error("a draft went to GitHub")
	}
	fake.mu.Unlock()
	if w := do(p.h, "PUT", "/api/git/repos/notes/releases/"+rel.ID, `{"draft":false}`, actor); w.Code != 200 {
		t.Fatalf("publish: %d %s", w.Code, w.Body)
	}
	waitFor(t, "GitHub's copy", func() bool {
		rel, _ = p.s.git.ReleaseOf("notes", "v1.0.0")
		return rel.GitHub.URL != ""
	})
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if rel.GitHub.Error != "" || fake.asked["prerelease"] != true || fake.asked["generate_release_notes"] != true || fake.assets["app.bin"] != "the program" || there("refs/tags/v1.0.0") == "" {
		t.Errorf("GitHub: %+v asked %v given %v", rel.GitHub, fake.asked, fake.assets)
	}
}

func TestReleaseCutShortByARestartIsMade(t *testing.T) {
	p := newPushRepo(t)
	p.wake()
	p.push("main", map[string]string{".cirrus/release.yml": "tags:\n  - v*\nartifacts:\n  - dist\nrelease: true\n" + testPipeline})
	p.tag("v1.0.0")
	run := p.finishByHand("v1.0.0", "release", pack(t, map[string]string{"dist/app.bin": "x"}))
	released := func() bool { b, _ := p.s.builds.get(run.ID); return b.Release != nil }
	waitFor(t, "the release", released)
	rel, _ := p.s.git.ReleaseOf("notes", "v1.0.0")
	p.s.git.DeleteRelease("notes", rel.ID)
	p.s.builds.update(run.ID, func(b *BuildRun) error { b.Release = nil; return nil })
	p.s.resumeReleases()
	if !released() {
		t.Fatal("not taken up again")
	}
	if again, err := p.s.git.ReleaseOf("notes", "v1.0.0"); err != nil || len(again.Files) != 3 {
		t.Errorf("the release: %+v %v", again, err)
	}
}
