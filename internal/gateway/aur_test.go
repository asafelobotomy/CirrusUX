package gateway

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/build"
	"cirrusux/internal/githost"
)

const aurPipeline = "tags:\n  - v*\nartifacts:\n  - dist\nrelease: true\naur:\n  - dist/aur/notes\n  - dist/aur/notes-bin\n" + testPipeline

func aurKept(ver, url, sum string) map[string]string {
	files := map[string]string{"dist/notes.bin": "the program"}
	for _, pkg := range []string{"notes", "notes-bin"} {
		files["dist/aur/"+pkg+"/PKGBUILD"] = "pkgname=" + pkg + "\npkgver=" + ver + "\npkgrel=1\n"
		files["dist/aur/"+pkg+"/.SRCINFO"] = "pkgbase = " + pkg + "\n\tpkgver = " + ver + "\n\tpkgrel = 1\n\tsource = " + url + "\n\tsha256sums = " + sum + "\n\npkgname = " + pkg + "\n"
	}
	return files
}

// testBox stands in for internal/seal: it turns every bit over.
type testBox struct{}

func (testBox) turn(name string, b []byte) []byte {
	out := []byte(name)
	for _, c := range b {
		out = append(out, ^c)
	}
	return out
}

func (x testBox) WriteFile(path, name string, plain []byte) error {
	return os.WriteFile(path, x.turn(name, plain), 0o600)
}

func (x testBox) ReadFile(path, name string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return x.turn("", b[len(name):]), nil
}

func TestSubmitToTheAUR(t *testing.T) {
	p := newPushRepo(t)
	p.wake()
	there := t.TempDir() + "/"
	for _, pkg := range []string{"notes", "notes-bin"} {
		runGit(t, there, "init", "-q", "--bare", pkg+".git")
	}
	p.s.git.Stand = map[string]string{"https://aur.archlinux.org/": there, "ssh://aur@aur.archlinux.org/": there}
	asked := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		io.WriteString(w, "a tarball")
	}))
	t.Cleanup(srv.Close)
	p.s.aurClient = srv.Client()
	sum := sha256.Sum256([]byte("a tarball"))

	p.push("main", map[string]string{build.File: testPipeline, ".cirrus/release.yml": aurPipeline})
	p.tag("v1.0.0")
	kept := aurKept("1.0.0", srv.URL+"/notes.tar.gz", hex.EncodeToString(sum[:]))
	kept["dist/aur/notes-bin/.SRCINFO"] = strings.Replace(kept["dist/aur/notes-bin/.SRCINFO"], hex.EncodeToString(sum[:]), "SKIP", 1)
	run := p.finishByHand("v1.0.0", "release", pack(t, kept))
	waitFor(t, "the release", func() bool {
		b, _ := p.s.builds.get(run.ID)
		return b.Release != nil
	})
	b, _ := p.s.builds.get(run.ID)
	rel, err := p.s.git.ReleaseOf("notes", "v1.0.0")
	if err != nil || b.Release.Error != "" || len(rel.Aur) != 2 || rel.Aur[0].Version != "1.0.0-1" || len(rel.Files) != 3 {
		t.Fatalf("the release: %+v %+v %v", b.Release, rel, err)
	}
	if asked != 0 {
		t.Error("something was downloaded before anyone looked")
	}

	look := func(pkg string) aurView {
		t.Helper()
		var v aurView
		getJSON(t, p.h, "/api/git/repos/notes/releases/"+rel.ID+"/aur/"+pkg, &v)
		return v
	}
	args := func(pkg, base string) gitArgs {
		return gitArgs{"name": "notes", "id": rel.ID, "tag": "v1.0.0", "package": pkg, "base": base}
	}
	submit := func(pkg, base string) Command {
		t.Helper()
		_, c := postGit(t, p.h, ActionReq{Action: "git_aur_submit", Args: args(pkg, base)})
		return c
	}
	do(p.h, "PUT", "/api/git/me", `{"name":"Sam Smith","emails":["sam@example.com"]}`, actor)
	v := look("notes")
	if len(v.Problems) != 0 || v.Now != "" || v.Base != "" || v.Same || v.Key || len(v.Files) != 2 || v.Version != "1.0.0-1" || v.By != "Sam Smith <sam@example.com>" || asked != 1 {
		t.Fatalf("notes: %+v, %d downloads", v, asked)
	}
	if v := look("notes-bin"); len(v.Problems) != 1 || !strings.Contains(v.Problems[0], "SKIP") {
		t.Errorf("notes-bin: %+v", v.Problems)
	}

	// No key yet; then one is made, and only its public half is told.
	if c := submit("notes", ""); c.State != "failed" || !strings.Contains(c.Error, "CG-564") {
		t.Fatalf("without a key: %+v", c)
	}
	if w := do(p.h, "POST", "/api/git/aur-key", "", actor); w.Code < 400 || p.s.aurKey.there() {
		t.Fatalf("a key was made that can't be sealed: %d %s", w.Code, w.Body)
	}
	p.s.aurKey.box = testBox{}
	made := do(p.h, "POST", "/api/git/aur-key", "", actor)
	private := filepath.Join(p.s.cfg.DataDir, "aur", aurSeed)
	fi, err := os.Stat(private)
	if made.Code != 200 || !strings.Contains(made.Body.String(), "ssh-ed25519 AAAA") || strings.Contains(made.Body.String(), "seed") || err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the key: %d %s %v %v", made.Code, made.Body, fi, err)
	}

	if c := submit("notes-bin", ""); c.State != "failed" || !strings.Contains(c.Error, "CG-563") {
		t.Errorf("a package with a problem: %+v", c)
	}
	if c := submit("notes", strings.Repeat("a", 40)); c.State != "failed" || !strings.Contains(c.Error, "CG-568") {
		t.Errorf("not what was looked at: %+v", c)
	}
	if refs := runGit(t, there+"notes-bin.git", "for-each-ref") + runGit(t, there+"notes.git", "for-each-ref"); refs != "" {
		t.Fatalf("something was submitted: %s", refs)
	}
	if c := submit("notes", ""); c.State != "done" || len(c.Output) != 1 || !strings.Contains(c.Output[0], "aur.archlinux.org/packages/notes") || c.Undo != nil {
		t.Fatalf("submitting: %+v", c)
	}
	if e := lastAudit(p.s); !strings.HasPrefix(e.What, "Submitted notes to the AUR") {
		t.Errorf("Activity says %q", e.What)
	}
	rel, _ = p.s.git.Release("notes", rel.ID)
	if head := runGit(t, there+"notes.git", "rev-parse", "master"); rel.Aur[0].Commit != head || rel.Aur[0].Submitted == nil {
		t.Errorf("noted as %+v, the AUR has %s", rel.Aur[0], head)
	}
	if v := look("notes"); !v.Same || len(v.Problems) != 0 || v.Now != "1.0.0-1" {
		t.Errorf("afterwards: %+v", v)
	}
	if c := submit("notes", rel.Aur[0].Commit); c.State != "failed" || !strings.Contains(c.Error, "already") {
		t.Errorf("twice: %+v", c)
	}

	// A draft, a pre-release or a tag that moved isn't submitted.
	for _, c := range []struct {
		change func(*githost.Release)
		want   string
	}{
		{func(r *githost.Release) { r.Prerelease = true }, "pre-release"},
		{func(r *githost.Release) { r.Commit = strings.Repeat("b", 40) }, "moved"},
		{func(r *githost.Release) { r.Draft = true }, "draft"},
	} {
		if _, err := p.s.git.ChangeRelease("notes", rel.ID, func(r *githost.Release) error { c.change(r); return nil }); err != nil {
			t.Fatal(err)
		}
		if v := look("notes"); !strings.Contains(strings.Join(v.Problems, ";"), c.want) {
			t.Errorf("%s: %v", c.want, v.Problems)
		}
	}
	if w := do(p.h, "DELETE", "/api/git/aur-key", "", actor); w.Code != 200 || p.s.aurKey.there() {
		t.Errorf("deleting the key: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(private); err == nil {
		t.Error("the private half is still there")
	}
}

func TestAurSourcesStayOutside(t *testing.T) {
	s, _ := newGitServer(t, devMode)
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	for _, k := range []string{"HTTPS_PROXY", "https_proxy"} {
		t.Setenv(k, "")
	}
	if _, err := s.aurSource(t.Context(), srv.URL+"/x"); err == nil || !strings.Contains(err.Error(), "inside your own network") {
		t.Errorf("a source on this machine: %v", err)
	}
}

func TestAurFolderThatIsNoPackage(t *testing.T) {
	p := newPushRepo(t)
	p.wake()
	p.push("main", map[string]string{build.File: testPipeline, ".cirrus/release.yml": aurPipeline})
	p.tag("v1.0.0")
	kept := aurKept("1.0.0", "https://example.com/x", "SKIP")
	delete(kept, "dist/aur/notes/.SRCINFO")
	run := p.finishByHand("v1.0.0", "release", pack(t, kept))
	waitFor(t, "the release", func() bool {
		b, _ := p.s.builds.get(run.ID)
		return b.Release != nil
	})
	b, _ := p.s.builds.get(run.ID)
	rel, _ := p.s.git.ReleaseOf("notes", "v1.0.0")
	if !strings.Contains(b.Release.Error, "notes can't be kept: it has no .SRCINFO") || len(rel.Aur) != 1 || rel.Aur[0].Name != "notes-bin" || len(rel.Files) != 3 {
		t.Errorf("%+v %+v", b.Release, rel)
	}
	// The server isn't sent what it may not know.
	if p := b.Pipeline; p == nil || len(p.Aur) != 2 {
		t.Errorf("the build's pipeline: %+v", p)
	}
}
