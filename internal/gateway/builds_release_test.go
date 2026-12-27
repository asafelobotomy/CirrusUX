package gateway

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/sshsig"
)

func TestVersionIn(t *testing.T) {
	for _, c := range []struct{ file, text, want string }{
		{"VERSION", "1.2.3\n", "1.2.3"},
		{"VERSION", " 0.4.0-rc.1 \nmore", "0.4.0-rc.1"},
		{"VERSION", "v1.2.3\n", ""},
		{"VERSION", "1.2\n", ""},
		{"crates/app/Cargo.toml", "[package]\nname = \"x\"\nversion = \"2.0.1\"\n[deps]\nversion = \"9.9.9\"\n", "2.0.1"},
		{"Cargo.toml", "[package]\nversion.workspace = true\n", ""},
		{"package.json", `{"name":"x","version":"3.1.4"}`, "3.1.4"},
		{"package.json", `{"version":`, ""},
	} {
		if got := versionIn(c.file, c.text); got != c.want {
			t.Errorf("%s %q: %q, want %q", c.file, c.text, got, c.want)
		}
	}
	for _, bad := range []string{"../VERSION", "/etc/passwd", "a b", "-x", strings.Repeat("a/", 9) + "V"} {
		if checkTagFrom(bad) == nil {
			t.Errorf("tag_from %q was accepted", bad)
		}
	}
}

const releasePipeline = "tags:\n  - v*\nartifacts:\n  - dist\nrelease:\n  title: Notes {version}\n  notes: dist/NOTES.md\n" + testPipeline

func TestReleaseTagFromAVersionChange(t *testing.T) {
	p := newPushRepo(t)
	there := fakeGitHub(t, p)
	p.action(`{"action":"git_build_settings","args":{"name":"notes","on_push":"yes","wake":"no","tag_from":"VERSION"}}`)
	p.push("main", map[string]string{build.File: testPipeline, ".cirrus/release.yml": releasePipeline, "VERSION": "1.2.0\n"})
	waitFor(t, "the branch's build", func() bool { return len(p.builds()) == 1 })
	settle()
	head := runGit(t, p.work, "rev-parse", "HEAD")
	refs, _ := p.s.git.Refs(t.Context(), "notes")
	if len(p.builds()) != 1 || refs["refs/tags/v1.2.0"] != "" {
		t.Fatalf("tagged before the commit's build passed: %v", refs)
	}
	p.finish(p.builds()[0].ID, build.Passed)
	refs, _ = p.s.git.Refs(t.Context(), "notes")
	if refs["refs/tags/v1.2.0"] != head || len(p.builds()) != 2 {
		t.Fatalf("refs: %v", refs)
	}
	var tagBuild, mainBuild BuildRun
	for _, b := range p.builds() {
		if b.Tag {
			tagBuild = b
		} else {
			mainBuild = b
		}
	}
	if tagBuild.Ref != "v1.2.0" || tagBuild.File != "release" || tagBuild.Commit != head || mainBuild.Ref != "main" {
		t.Fatalf("builds: %+v %+v", tagBuild, mainBuild)
	}
	// A push that leaves the version alone tags nothing; nor does one that
	// writes something that isn't a version, and a tag is never moved.
	p.push("main", map[string]string{"a.txt": "1"})
	p.push("main", map[string]string{"VERSION": "soon\n"})
	runGit(t, p.work, "tag", "v1.3.0", head)
	runGit(t, p.work, "push", "-q", "origin", "v1.3.0")
	p.push("main", map[string]string{"VERSION": "1.3.0\n"})
	settle()
	for _, b := range p.builds() {
		if !b.Tag {
			p.finish(b.ID, build.Passed)
		}
	}
	refs, _ = p.s.git.Refs(t.Context(), "notes")
	if len(refs) != 3 || refs["refs/tags/v1.3.0"] != head {
		t.Fatalf("refs afterwards: %v", refs)
	}

	// Copies once builds pass: the tag goes when its commit's branch build
	// has passed, though the build the tag started hasn't.
	p.action(`{"action":"git_mirror","args":{"name":"notes","url":"https://github.com/me/notes","mode":"green"}}`)
	do(p.h, "PUT", "/api/git/mirror/token", tokenBody, actor)
	p.s.mirrorDue(t.Context(), time.Now())
	if there("refs/tags/v1.2.0") != head {
		t.Fatalf("the tag on GitHub: %q", there("refs/tags/v1.2.0"))
	}
}

// pack is a build's kept files, packed as the helper packs them.
func pack(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range []string{"dist/NOTES.md", "dist/app.bin", "dist/sub/app.bin"} {
		if body, ok := files[name]; ok {
			tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
			tw.Write([]byte(body))
		}
	}
	tw.Close()
	gz.Close()
	return buf.String()
}

// fakeReleases stands in for GitHub's releases API.
type fakeReleases struct {
	mu     sync.Mutex
	asked  map[string]any
	assets map[string]string
	auth   []string
}

func (f *fakeReleases) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	body, _ := io.ReadAll(r.Body)
	switch {
	case r.Method == "POST" && r.URL.Path == "/repos/me/notes/releases":
		if f.asked != nil {
			http.Error(w, `{"errors":[{"code":"already_exists"}]}`, http.StatusUnprocessableEntity)
			return
		}
		json.Unmarshal(body, &f.asked)
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, `{"id":7,"html_url":"https://github.com/me/notes/releases/tag/v1.0.0"}`)
	case r.Method == "GET" && r.URL.Path == "/repos/me/notes/releases/tags/v1.0.0":
		io.WriteString(w, `{"id":7,"html_url":"https://github.com/me/notes/releases/tag/v1.0.0"}`)
	case r.Method == "POST" && r.URL.Path == "/repos/me/notes/releases/7/assets":
		name := r.URL.Query().Get("name")
		if _, ok := f.assets[name]; ok {
			http.Error(w, `{"errors":[{"code":"already_exists"}]}`, http.StatusUnprocessableEntity)
			return
		}
		f.assets[name] = string(body)
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, `{}`)
	default:
		http.NotFound(w, r)
	}
}

func (p *pushRepo) finishByHand(ref, pipeline, kept string) BuildRun {
	p.t.Helper()
	w := do(p.h, "POST", "/api/git/repos/notes/builds", `{"ref":"`+ref+`","pipeline":"`+pipeline+`"}`, actor)
	if w.Code != http.StatusAccepted {
		p.t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	var run BuildRun
	json.Unmarshal(w.Body.Bytes(), &run)
	now := time.Now()
	st := build.Status{Job: run.ID, State: build.Passed, Started: now, Finished: &now, Artifacts: &build.Artifacts{Files: 2, Bytes: int64(len(kept))},
		Steps: []build.StepStatus{{Name: "test", Image: "golang:1.25", State: build.Passed}}}
	b, _ := json.Marshal(map[string]any{"status": st, "from": -1})
	if w := do(p.h, "POST", "/agent/builds/"+run.ID+"/progress", string(b), agentHdr); w.Code != 200 {
		p.t.Fatalf("progress: %d %s", w.Code, w.Body)
	}
	if w := do(p.h, "POST", "/agent/builds/"+run.ID+"/artifacts", kept, agentHdr); w.Code != 200 {
		p.t.Fatalf("upload: %d %s", w.Code, w.Body)
	}
	return run
}

func TestReleasePublishedWithASignedRecord(t *testing.T) {
	p := newPushRepo(t)
	there := fakeGitHub(t, p)
	fake := &fakeReleases{assets: map[string]string{}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	p.s.mirror.gitHub.api, p.s.mirror.gitHub.uploads = srv.URL, srv.URL
	p.wake()
	p.push("main", map[string]string{build.File: testPipeline, ".cirrus/release.yml": releasePipeline})
	p.tag("v1.0.0")
	head := runGit(t, p.work, "rev-parse", "HEAD")
	kept := pack(t, map[string]string{"dist/NOTES.md": "What changed.\n", "dist/app.bin": "the program"})
	get := func(id string) BuildRun {
		var b BuildRun
		getJSON(t, p.h, "/api/git/builds/"+id, &b)
		return b
	}

	// Copying is off: the record is signed, and the release is kept here only.
	run := p.finishByHand("v1.0.0", "release", kept)
	waitFor(t, "the release's answer", func() bool { return get(run.ID).Release != nil })
	got, first := get(run.ID), run.ID
	if !got.Tag || !got.Record || got.Release.Error != "" || got.Release.Kept != 3 || got.Release.URL != "" || fake.asked != nil {
		t.Fatalf("with copying off: %+v %+v", got, got.Release)
	}
	rel, err := p.s.git.ReleaseOf("notes", "v1.0.0")
	if err != nil || rel.ID != got.Release.ID || rel.Title != "Notes 1.0.0" || rel.Notes != "What changed.\n" || rel.Commit != head || rel.Draft || len(rel.Files) != 3 {
		t.Fatalf("the release here: %+v %v", rel, err)
	}
	record := do(p.h, "GET", "/api/git/builds/"+run.ID+"/record", "", owner).Body.Bytes()
	sig := do(p.h, "GET", "/api/git/builds/"+run.ID+"/record/sig", "", owner).Body.Bytes()
	var key struct{ Signer, Namespace, AllowedSigners string }
	getJSON(t, p.h, "/api/git/build-key", &key)
	fields := strings.Fields(key.AllowedSigners)
	blob, err := base64.StdEncoding.DecodeString(fields[len(fields)-1])
	if err != nil || key.Signer != "cirrusux-builds" || key.Namespace != "cirrusux-build" {
		t.Fatalf("key: %+v %v", key, err)
	}
	if err := sshsig.Verify(ed25519.PublicKey(blob[len(blob)-32:]), key.Namespace, record, sig); err != nil {
		t.Fatalf("the record's signature: %v\n%s", err, sig)
	}
	var rec buildRecord
	json.Unmarshal(record, &rec)
	sum := sha256.Sum256([]byte("the program"))
	if rec.Repo != "notes" || rec.Commit != head || !rec.Tag || rec.Ref != "v1.0.0" || rec.Pipeline != ".cirrus/release.yml" || rec.StartedBy != "hand" ||
		len(rec.Files) != 2 || rec.Files[1].Path != "dist/app.bin" || rec.Files[1].SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("record: %s", record)
	}

	// Copying on: the tag goes to GitHub, then the release and its files,
	// which are still the first build's, as is their record.
	p.action(`{"action":"git_mirror","args":{"name":"notes","url":"https://github.com/me/notes","mode":"green"}}`)
	do(p.h, "PUT", "/api/git/mirror/token", tokenBody, actor)
	run = p.finishByHand("v1.0.0", "release", kept)
	waitFor(t, "the release", func() bool { return get(run.ID).Release != nil })
	got = get(run.ID)
	if got.Release.Error != "" || got.Release.Kept != 0 || got.Release.Files != 3 || got.Release.URL != "https://github.com/me/notes/releases/tag/v1.0.0" {
		t.Fatalf("release: %+v", got.Release)
	}
	if there("refs/tags/v1.0.0") == "" {
		t.Error("the tag isn't on GitHub")
	}
	fake.mu.Lock()
	if fake.asked["tag_name"] != "v1.0.0" || fake.asked["name"] != "Notes 1.0.0" || fake.asked["body"] != "What changed.\n" ||
		fake.assets["app.bin"] != "the program" || len(fake.assets) != 3 || fake.assets["cirrus-build-release.json.sig"] == "" ||
		!strings.Contains(fake.assets["cirrus-build-release.json"], first) {
		t.Errorf("GitHub was asked %v, given %v", fake.asked, fake.assets)
	}
	for _, a := range fake.auth {
		if a != "Bearer github_pat_0123456789abcdefghij" {
			t.Errorf("authorization %q", a)
		}
	}
	fake.mu.Unlock()

	// Two kept files of one name can't both be release files; a branch's
	// build publishes nothing.
	run = p.finishByHand("v1.0.0", "release", pack(t, map[string]string{"dist/NOTES.md": "n", "dist/app.bin": "1", "dist/sub/app.bin": "2"}))
	waitFor(t, "the refusal", func() bool { return get(run.ID).Release != nil })
	if e := get(run.ID).Release.Error; !strings.Contains(e, "two kept files are called app.bin") {
		t.Errorf("same names: %q", e)
	}
	run = p.finishByHand("main", "release", kept)
	waitFor(t, "the branch build's record", func() bool { return get(run.ID).Record })
	settle()
	if get(run.ID).Release != nil {
		t.Error("a branch's build published a release")
	}
}
