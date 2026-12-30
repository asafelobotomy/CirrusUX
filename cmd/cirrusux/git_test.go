package main

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/agent"
	"cirrusux/internal/build"
	"cirrusux/internal/githost"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/snapshot"
)

// Git runs this very program for its password, as it runs the tool, and
// as the push rules' hook, as it runs the gateway in service.
func TestMain(m *testing.M) {
	if hook, ok := githost.IsHookCall(os.Args); ok {
		os.Exit(githost.RunHook(hook))
	}
	if len(os.Args) > 1 && os.Args[1] == "git-credential" {
		ownKeys = func() keyStore { return fileKeys(os.Getenv("XDG_CONFIG_HOME")) }
		main()
		return
	}
	os.Exit(m.Run())
}

// workspace is an empty folder to work in, with git settings of its own.
func (r *rig) workspace() string {
	r.t.Helper()
	dir := r.t.TempDir()
	r.t.Chdir(dir)
	for k, v := range map[string]string{
		"HOME": dir, "XDG_CONFIG_HOME": r.dir, "GIT_CONFIG_GLOBAL": filepath.Join(dir, "gitconfig"), "GIT_CONFIG_NOSYSTEM": "1", "GIT_TERMINAL_PROMPT": "0", "GIT_SSL_CAINFO": "",
		"GIT_AUTHOR_NAME": "Me", "GIT_AUTHOR_EMAIL": "me@example.com", "GIT_COMMITTER_NAME": "Me", "GIT_COMMITTER_EMAIL": "me@example.com",
	} {
		r.t.Setenv(k, v)
	}
	os.Unsetenv("GIT_SSL_CAINFO") // the settings' file counts, not the computer's
	return dir
}

func (r *rig) git(ok bool, args ...string) string {
	r.t.Helper()
	out, err := exec.Command("git", args...).CombinedOutput()
	if (err == nil) != ok {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func (r *rig) commit(file, text, subject string) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
	r.git(true, "add", "-A")
	r.git(true, "commit", "-qm", subject)
}

// notesHere makes the repository notes, clones it and pushes a commit.
func (r *rig) notesHere() {
	r.t.Helper()
	r.workspace()
	r.want(r.run("", "repos", "create", "notes", "-y"), 0, "", "Done")
	if got := r.run("", "repos", "clone", "notes"); got.code != 0 {
		r.t.Fatalf("clone: %s", got.err)
	}
	r.t.Chdir("notes")
	r.git(true, "checkout", "-qB", "main")
	r.commit("a.txt", "one\n", "First")
	r.git(true, "push", "-q", "origin", "main")
}

func TestGitSignsIn(t *testing.T) {
	r := newRig(t)
	r.login()
	r.notesHere()
	r.want(r.run("", "repos"), 0, "notes", "")
	r.want(r.run("", "activity"), 0, "Pushed to notes", "")
	r.want(r.run("", "repos", "clone", "nothing"), exitFailed, "", "CG-")
	if b, _ := os.ReadFile(".git/config"); strings.Contains(string(b), "cxl_") || strings.Contains(string(b), "cxw_") {
		t.Errorf("the clone's settings hold a secret:\n%s", b)
	}

	// Elsewhere git isn't signed in until it is told to ask the tool.
	url := r.URL + "/git/notes.git"
	t.Chdir(t.TempDir())
	r.git(false, "ls-remote", url)
	r.want(r.run("", "git", "setup"), exitUsage, "", "needs --yes")
	for range 2 {
		r.want(r.run("", "git", "setup", "-y"), 0, "", "Done")
	}
	if n := strings.Count(r.git(true, "config", "--global", "--get-regexp", "helper"), "git-credential"); n != 1 {
		t.Errorf("the helper is there %d times", n)
	}
	r.git(true, "ls-remote", url)
	r.want(r.run("", "git", "remove", "-y"), 0, "", "")
	r.git(false, "ls-remote", url)
	r.want(r.run("", "git", "setup", "-y"), 0, "", "Done")

	// An address that isn't the server's gets nothing.
	r.want(r.run("protocol=https\nhost=evil.example\n\n", "git-credential", "get"), 0, "", "")
	if got := r.run("protocol=https\nhost=evil.example\n\n", "git-credential", "get"); got.out != "" {
		t.Errorf("another server was told %q", got.out)
	}

	// The pass opens git and nothing else, and ends with the key.
	got := r.run("protocol=https\nhost="+strings.TrimPrefix(r.URL, "https://")+"\n\n", "git-credential", "get")
	m := regexp.MustCompile(`password=(cxw_\S+)`).FindStringSubmatch(got.out)
	if m == nil {
		t.Fatalf("no pass: %+v", got)
	}
	ask := func(path, header string) int {
		q, _ := http.NewRequest("GET", r.URL+path, nil)
		if header == "" {
			q.SetBasicAuth("x", m[1])
		} else {
			q.Header.Set("Authorization", header)
		}
		res, err := r.Client().Do(q)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	const refs = "/git/notes.git/info/refs?service=git-upload-pack"
	if code := ask(refs, ""); code != 200 {
		t.Errorf("the pass on git: %d", code)
	}
	for _, p := range []string{"/cli/api/state", "/api/state", "/mcp"} {
		if ask(p, "") == 200 || ask(p, "Bearer "+m[1]) == 200 {
			t.Errorf("the pass opens %s", p)
		}
	}
	_, body := r.owner("GET", r.URL+"/api/cli", nil)
	var v struct{ Keys []struct{ ID string } }
	if err := json.Unmarshal([]byte(body), &v); err != nil || len(v.Keys) != 1 {
		t.Fatalf("%v %s", err, body)
	}
	q, _ := http.NewRequest("PUT", r.URL+"/api/cli/keys/"+v.Keys[0].ID, strings.NewReader(`{"may":"look"}`))
	q.Header.Set("Tailscale-User-Login", "owner@example.com")
	q.Header.Set("X-Cirrus-Request", "1")
	if res, err := r.Client().Do(q); err != nil || res.StatusCode != 200 {
		t.Fatal(res, err)
	}
	if code := ask(refs, ""); code != http.StatusUnauthorized {
		t.Errorf("the pass of a key that is view only now: %d", code)
	}
	if out := r.git(false, "ls-remote", url); !strings.Contains(out, "view only") {
		t.Errorf("git doesn't say why: %s", out)
	}
}

// saidOnce sees that Activity has each of these once, with the key's name,
// and no second line for any.
func (r *rig) saidOnce(what ...string) {
	r.t.Helper()
	log := r.run("", "activity", "--limit", "100").out
	if strings.Contains(log, "Used the command line") {
		r.t.Errorf("a change is in Activity twice:\n%s", log)
	}
	for _, w := range what {
		n := 0
		for line := range strings.Lines(log) {
			if strings.Contains(line, w) && strings.Contains(line, "(from the command line, laptop)") {
				n++
			}
		}
		if n != 1 {
			r.t.Errorf("%q is in Activity %d times:\n%s", w, n, log)
		}
	}
}

func TestPullRequests(t *testing.T) {
	r := newRig(t)
	r.login()
	r.notesHere()
	r.want(r.run("", "pr"), 0, "", "None")
	r.git(true, "checkout", "-qb", "more")
	r.commit("b.txt", "two\n", "Add more")
	r.git(true, "push", "-q", "origin", "more")
	r.want(r.run("", "pr", "create"), exitUsage, "", "needs --yes")
	r.want(r.run("", "pr", "create", "-y"), 0, "1  Add more", "to bring more into main")
	r.want(r.run("", "pr"), 0, "more → main", "")
	r.want(r.run("", "pr", "comment", "1", "Looks right", "-y"), 0, "Looks right", "")
	r.want(r.run("", "pr", "close", "1", "-y"), 0, "closed", "")
	r.want(r.run("", "pr"), 0, "", "None")
	r.want(r.run("", "pr", "--all"), 0, "closed", "")
	r.want(r.run("", "pr", "reopen", "#1", "-y"), 0, "open", "")
	r.want(r.run("", "pr", "merge", "1", "--method", "sideways", "-y"), exitFailed, "", "")
	r.want(r.run("", "pr", "merge", "1", "--method", "squash", "-y"), 0, "", "To undo it")
	r.want(r.run("", "pr", "show", "1", "--json"), 0, `"state": "merged"`, "")
	r.want(r.run("", "pr", "show", "9"), exitFailed, "", "CG-")
	r.want(r.run("", "pr", "show"), exitUsage, "", "use it as")
	r.saidOnce("Opened pull request 1", "Added a note to", "Closed pull request 1", "Reopened pull request 1", "Merged pull request 1")
	t.Chdir(t.TempDir())
	r.want(r.run("", "pr"), exitUsage, "", "--repo NAME")
	r.want(r.run("", "pr", "--repo", "notes", "--all"), 0, "merged", "")
}

func TestReleases(t *testing.T) {
	r := newRig(t)
	r.login()
	r.notesHere()
	if err := os.WriteFile("notes.tar", []byte("the file"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.want(r.run("", "releases", "create", "v1.0.0", "missing.tar", "-y"), exitFailed, "", "missing.tar")
	r.want(r.run("", "releases"), 0, "", "None")
	r.want(r.run("What is new", "--no-input", "releases", "create", "v1.0.0", "notes.tar", "--notes", "-", "-y"), 0, "", "Made v1.0.0")
	r.want(r.run("", "releases"), 0, "latest", "")
	r.want(r.run("", "releases", "show", "latest"), 0, "What is new", "")
	r.want(r.run("", "releases", "create", "v1.1.0", "--draft", "-y"), 0, "", "Made v1.1.0")
	r.want(r.run("", "releases", "upload", "v1.1.0", "notes.tar", "-y"), 0, "", "Added notes.tar")
	r.want(r.run("", "releases", "publish", "v1.1.0", "-y"), 0, "", "Released v1.1.0")
	r.want(r.run("", "releases", "publish", "v1.1.0", "-y"), exitFailed, "", "isn't a draft")
	r.want(r.run("", "releases", "download", "v1.0.0"), exitFailed, "", "exists")
	t.Chdir(t.TempDir())
	r.want(r.run("", "releases", "download", "v1.0.0", "--repo", "notes"), 0, "", "Saved notes.tar")
	if b, _ := os.ReadFile("notes.tar"); string(b) != "the file" {
		t.Errorf("it saved %q", b)
	}
	r.want(r.run("", "releases", "download", "v1.0.0", "../x", "--repo", "notes"), exitFailed, "", "isn't a file's name")
	r.want(r.run("", "releases", "download", "v1.0.0", "notes.tar", "--output", "-", "--repo", "notes"), 0, "the file", "")
	r.saidOnce("Made a draft release of notes v1.0.0", "Added notes.tar to the release v1.0.0", "Released notes v1.0.0")
	r.want(r.run("", "releases", "delete", "v1.0.0", "--repo", "notes", "-y"), 0, "", "To undo it")
	r.want(r.run("", "releases", "show", "v1.0.0", "--repo", "notes"), exitFailed, "", "no release v1.0.0")
}

// builder answers build commands as the server does: a commit whose
// subject says "breaks" fails.
func (r *rig) builder() {
	now := time.Now()
	r.agent("POST", "/agent/snapshot", snapshot.Snapshot{Host: "atlas", TakenAt: now, Protocol: snapshot.Protocol, Actions: agent.Actions(), Power: snapshot.Power{Since: now}, Features: []string{helperapi.ModBuilds}})
	go func() {
		for r.t.Context().Err() == nil {
			var c struct {
				ID, Action string
				Args       map[string]string
			}
			if !r.agent("GET", "/agent/commands", nil, &c) || c.Action != "build_run" {
				continue
			}
			var q build.Request
			r.agent("GET", "/agent/builds/"+c.Args["run"], nil, &q)
			st := build.NewStatus(q, now)
			r.agent("POST", "/agent/builds/"+q.Job+"/progress", map[string]any{"status": st, "from": 0, "log": []byte("compiling\n")})
			r.agent("POST", "/agent/results", map[string]any{"id": c.ID, "ok": true})
			end := time.Now()
			st.State, st.Finished, st.Steps[0].State = build.Passed, &end, build.Passed
			if strings.HasPrefix(q.Pipeline.Steps[0].Name, "breaks") {
				st.State, st.Error, st.Steps[0].State = build.Failed, "the step broke", build.Failed
			}
			r.agent("POST", "/agent/builds/"+q.Job+"/progress", map[string]any{"status": st, "from": 10, "log": []byte("\x1b[1mlinking\n")})
		}
	}()
}

func TestBuilds(t *testing.T) {
	r := newRig(t)
	r.login()
	r.notesHere()
	r.want(r.run("", "builds", "show"), exitFailed, "", "no builds yet")
	r.want(r.run("", "builds", "run", "-y"), exitFailed, "", "aren't set up")
	r.builder()
	r.want(r.run("", "builds", "run", "-y"), exitFailed, "", "no .cirrus/build.yml")
	step := func(name string) string {
		return "steps:\n  - name: " + name + "\n    image: docker.io/library/alpine:3\n    commands:\n      - make\n"
	}
	r.commit(".cirrus/build.yml", step("works"), "Build it")
	r.commit(".cirrus/bad.yml", step("breaks"), "And break it")
	r.git(true, "push", "-q", "origin", "main")
	got := r.run("", "builds", "run", "--wait", "-y")
	r.want(got, 0, "compiling\n", "The build passed")
	if !strings.Contains(got.out, "linking") || strings.Contains(got.out, "\x1b") {
		t.Errorf("the log: %q", got.out)
	}
	r.want(r.run("", "builds", "run", "--pipeline", "bad", "--wait", "-y"), exitFailed, "", "the build failed: the step broke")
	r.want(r.run("", "builds"), 0, "pipeline bad", "")
	r.want(r.run("", "builds", "show"), 0, "breaks", "")
	r.want(r.run("", "builds", "log"), 0, "linking", "")
	r.want(r.run("", "builds", "cancel", "-y"), exitFailed, "", "already ended")
	r.want(r.run("", "builds", "files"), exitFailed, "", "no files")
	r.want(r.run("", "builds", "again", "--wait", "-y"), exitFailed, "", "the build failed")
	r.want(r.run("", "builds", "show", "0123456789abcdef"), exitFailed, "", "no such build")

	r.want(r.run("", "secrets"), 0, "", "None")
	r.want(r.run("hunter2-hunter2\n", "--no-input", "secrets", "set", "DEPLOY_TOKEN"), exitUsage, "", "--yes")
	r.want(r.run("hunter2-hunter2\n", "--no-input", "secrets", "set", "DEPLOY_TOKEN", "-y"), 0, "", "Set DEPLOY_TOKEN")
	got = r.run("", "secrets")
	r.want(got, 0, "DEPLOY_TOKEN", "")
	r.want(r.run("", "secrets", "remove", "DEPLOY_TOKEN", "-y"), exitUsage, "", "--confirm DEPLOY_TOKEN")
	r.want(r.run("", "secrets", "remove", "DEPLOY_TOKEN", "--confirm", "DEPLOY_TOKEN"), 0, "", "Deleted")
	r.want(r.run("", "secrets"), 0, "", "None")
	r.saidOnce("Set secret DEPLOY_TOKEN", "Deleted secret DEPLOY_TOKEN")
}
