package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/build"
)

func TestBuildResultsOnGitHub(t *testing.T) {
	p := newPushRepo(t)
	fakeGitHub(t, p)
	var got []string
	answer := http.StatusUnprocessableEntity // GitHub lacks the commit
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if r.Header.Get("Authorization") != "Bearer github_pat_0123456789abcdefghij" || len(body) != 3 {
			t.Errorf("sent %v %v", r.Header, body)
		}
		if answer == http.StatusCreated {
			got = append(got, strings.TrimPrefix(r.URL.Path, "/repos/me/notes/statuses/")+" "+body["state"]+" "+body["context"])
		}
		w.WriteHeader(answer)
		w.Write([]byte("{}"))
	}))
	defer hub.Close()
	p.s.mirror.gitHub.api = hub.URL
	p.setBuildSettings("yes", "no")
	do(p.h, "PUT", "/api/git/mirror/token", tokenBody, actor)
	const set = `{"action":"git_mirror","args":{"name":"notes","url":"https://github.com/me/notes","mode":"off"`
	p.action(set + `}}`)
	p.push("main", map[string]string{build.File: testPipeline})
	waitFor(t, "the build", func() bool { return len(p.builds()) == 1 })
	head, now := p.tip("main"), time.Now()
	answer = http.StatusCreated
	p.s.reportBuilds(t.Context(), "notes", now)
	if len(got) != 0 {
		t.Fatalf("told GitHub without being asked to: %q", got)
	}

	p.action(set + `,"report":"yes"}}`)
	answer = http.StatusUnprocessableEntity
	p.s.reportBuilds(t.Context(), "notes", now)
	answer = http.StatusCreated
	p.s.reportBuilds(t.Context(), "notes", now.Add(time.Minute)) // not asked again yet
	p.s.reportBuilds(t.Context(), "notes", now.Add(6*time.Minute))
	p.s.reportBuilds(t.Context(), "notes", now.Add(7*time.Minute)) // nothing new to say
	if want := head + " pending CirrusUX / build"; len(got) != 1 || got[0] != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	// A refused token is said once, and the result goes when it is let in.
	p.s.builds.update(p.builds()[0].ID, func(b *BuildRun) error { b.State = build.Failed; return nil })
	answer = http.StatusForbidden
	p.s.reportBuilds(t.Context(), "notes", now.Add(8*time.Minute))
	p.s.reportBuilds(t.Context(), "notes", now.Add(30*time.Minute))
	var v MirrorView
	getJSON(t, p.h, "/api/git/repos/notes/mirror", &v)
	if !strings.Contains(v.ReportError, "commit statuses") || p.told("Showing the builds of notes on GitHub (failed)") != 1 {
		t.Fatalf("a refused token: %+v", v)
	}
	answer = http.StatusCreated
	p.s.reportBuilds(t.Context(), "notes", now.Add(31*time.Minute)) // waits before trying again
	p.s.reportBuilds(t.Context(), "notes", now.Add(60*time.Minute))
	v = MirrorView{}
	getJSON(t, p.h, "/api/git/repos/notes/mirror", &v)
	if len(got) != 2 || got[1] != head+" failure CirrusUX / build" || v.ReportError != "" {
		t.Fatalf("afterwards: %q %+v", got, v)
	}
	// A request that doesn't say keeps it on.
	p.action(set + `}}`)
	v = MirrorView{}
	getJSON(t, p.h, "/api/git/repos/notes/mirror", &v)
	if !v.Repo.Report {
		t.Error("switched off by a request that didn't say")
	}
}

// Following a repository elsewhere by the minute: a branch rewritten there
// is followed, unless something was added to it here.
func TestBringInByTheMinute(t *testing.T) {
	p := newPushRepo(t)
	there := otherServer(t, p)
	hub := filepath.Join(t.TempDir(), "hub")
	runGit(t, t.TempDir(), "init", "-q", "-b", "main", hub)
	commit := func(msg string) string {
		runGit(t, hub, "commit", "-q", "--allow-empty", "-m", msg)
		return runGit(t, hub, "rev-parse", "HEAD")
	}
	push := func(ref string) { runGit(t, hub, "push", "-q", "-f", there, "HEAD:"+ref) }
	first := commit("one")
	push("main")
	commit("work")
	push("work")
	push("other")
	p.action(`{"action":"git_mirror","args":{"name":"notes","url":"https://git.example.org/me/notes","mode":"off","pull":"5m"}}`)
	now := time.Now()
	p.s.mirrorDue(t.Context(), now)
	if p.tip("main") != first || p.tip("work") == "" {
		t.Fatalf("main %q, work %q", p.tip("main"), p.tip("work"))
	}
	// Rewritten there: work and main; and here, other has moved on.
	runGit(t, p.work, "fetch", "-q", "origin", "other")
	runGit(t, p.work, "checkout", "-q", "-B", "other", "FETCH_HEAD")
	p.push("other", map[string]string{"mine.txt": "x"})
	was := p.tip("other")
	runGit(t, hub, "reset", "-q", "--hard", first)
	again := commit("work, rewritten")
	push("work")
	push("other")
	runGit(t, hub, "checkout", "-q", "--orphan", "fresh")
	commit("another beginning")
	push("main")
	p.s.mirrorDue(t.Context(), now.Add(4*time.Minute))
	if p.tip("work") == again {
		t.Fatal("brought in before its time")
	}
	p.s.mirrorDue(t.Context(), now.Add(5*time.Minute))
	if p.tip("work") != again || p.tip("main") != first || p.tip("other") != was {
		t.Fatalf("work %s (want %s), main %s (want %s), other %s (want %s)", p.tip("work"), again, p.tip("main"), first, p.tip("other"), was)
	}
}
