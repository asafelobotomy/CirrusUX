package gateway

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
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
	"cirrusux/internal/helperapi"
	"cirrusux/internal/sshsig"
)

func TestTodoList(t *testing.T) {
	p := newPushRepo(t)
	const at = "/api/git/repos/notes/todo"
	for _, c := range []struct {
		what, method, path, body string
		code                     int
		says                     string
	}{
		{"empty", "GET", at, "", 200, `"list":[]`},
		{"no words", "POST", at, `{"text":" "}`, 400, "CG-731"},
		{"add", "POST", at, `{"text":"Write the readme"}`, 200, `"id":1`},
		{"tick", "PUT", at + "/1", `{"done":true}`, 200, `"done":true`},
		{"no such", "PUT", at + "/7", `{"done":true}`, 404, "CG-732"},
		{"not a number", "DELETE", at + "/x", "", 404, "CG-732"},
		{"clear the done", "DELETE", at + "/done", "", 200, `"list":[]`},
		{"another repository", "GET", "/api/git/repos/nowhere/todo", "", 404, "CG-301"},
	} {
		if w := do(p.h, c.method, c.path, c.body, actor); w.Code != c.code || !strings.Contains(w.Body.String(), c.says) {
			t.Errorf("%s: %d %s", c.what, w.Code, w.Body)
		}
	}
}

func TestWebhooksAndBuildsByToken(t *testing.T) {
	p := newPushRepo(t)
	var mu sync.Mutex
	got := map[string]map[string]any{}
	signed := true
	there := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte("s3cret"))
		mac.Write(body)
		var what map[string]any
		json.Unmarshal(body, &what)
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("X-Cirrus-Signature") != "sha256="+hex.EncodeToString(mac.Sum(nil)) {
			signed = false
		}
		got[r.Header.Get("X-Cirrus-Event")] = what
	}))
	defer there.Close()
	seen := func(event string) map[string]any {
		t.Helper()
		for range 100 {
			mu.Lock()
			what := got[event]
			mu.Unlock()
			if what != nil {
				return what
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("no %s message came", event)
		return nil
	}
	const at = "/api/git/repos/notes/webhooks"
	if w := do(p.h, "POST", at, `{"url":"ftp://example.com/x"}`, actor); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "CG-541") {
		t.Errorf("a bad address: %d %s", w.Code, w.Body)
	}
	w := do(p.h, "POST", at, `{"url":"`+there.URL+`/hook?key=hidden","secret":"s3cret"}`, actor)
	var view struct{ List []WebhookView }
	json.Unmarshal(w.Body.Bytes(), &view)
	if w.Code != http.StatusOK || len(view.List) != 1 || !view.List[0].Signed || strings.Contains(w.Body.String(), "hidden") || strings.Contains(w.Body.String(), "s3cret") {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	if w := do(p.h, "POST", at+"/"+view.List[0].ID+"/test", "", actor); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"lastEvent":"ping"`) {
		t.Errorf("test: %d %s", w.Code, w.Body)
	}
	seen("ping")

	p.push("main", map[string]string{"a.txt": "one\n", build.File: testPipeline})
	push := seen("push")
	changes, _ := push["changes"].([]any)
	if push["repo"] != "notes" || len(changes) != 1 || changes[0].(map[string]any)["ref"] != "refs/heads/main" {
		t.Errorf("push message: %v", push)
	}

	// A build started with a token, and its end told to the webhook.
	snap := awakeSnap()
	snap.Features = []string{helperapi.ModBuilds}
	if err := p.s.store.SaveSnapshot(snap); err != nil {
		t.Fatal(err)
	}
	basic := func(scope string) map[string]string {
		secret, _, err := p.s.gitTokens.Create("owner@example.com", scope, scope, "notes", 0)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", "/", nil)
		r.SetBasicAuth("x", secret)
		return map[string]string{"Authorization": r.Header.Get("Authorization"), "Content-Type": "application/json"}
	}
	write, read := basic("read-write"), basic("read")
	if w := do(p.h, "POST", "/git/notes/builds", `{"ref":"main"}`, read); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "CG-104") {
		t.Errorf("a reading token started a build: %d %s", w.Code, w.Body)
	}
	if w := do(p.h, "POST", "/git/notes/builds", `{"ref":"nowhere"}`, write); w.Code < 400 {
		t.Errorf("a build of no branch: %d %s", w.Code, w.Body)
	}
	p.push("deploy", map[string]string{".cirrus/deploy.yml": deployPipeline})
	if w := do(p.h, "POST", "/git/notes/builds", `{"ref":"deploy","pipeline":"deploy"}`, write); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "DEPLOY_TOKEN") {
		t.Errorf("a token started a build with secrets: %d %s", w.Code, w.Body)
	}
	w = do(p.h, "POST", "/git/notes.git/builds", `{"ref":"main"}`, write)
	var run BuildRun
	json.Unmarshal(w.Body.Bytes(), &run)
	if w.Code != http.StatusAccepted || run.State != build.Queued || !strings.Contains(run.Who, "read-write") {
		t.Fatalf("start: %d %s", w.Code, w.Body)
	}
	if w := do(p.h, "GET", "/git/notes/builds/"+run.ID, "", read); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"state":"queued"`) {
		t.Errorf("asking after it: %d %s", w.Code, w.Body)
	}
	if w := do(p.h, "GET", "/git/notes/builds/nope", "", read); w.Code != http.StatusNotFound {
		t.Errorf("asking after no build: %d", w.Code)
	}
	now := time.Now()
	if _, err := p.s.builds.update(run.ID, func(b *BuildRun) error {
		b.State, b.Finished = build.Passed, &now
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p.s.hookBuilds()
	if b := seen("build"); b["id"] != run.ID || b["state"] != build.Passed || b["ref"] != "main" {
		t.Errorf("build message: %v", b)
	}
	mu.Lock()
	if !signed {
		t.Error("a message came without the right signature")
	}
	mu.Unlock()

	// It follows a rename and goes with a removal.
	p.s.webhooks.rename("notes", "journal")
	if v := p.s.webhooks.view("journal"); len(v) != 1 {
		t.Errorf("after a rename: %v", v)
	}
	p.s.webhooks.rename("journal", "notes")
	if w := do(p.h, "DELETE", at+"/"+view.List[0].ID, "", actor); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"list":[]`) {
		t.Errorf("remove: %d %s", w.Code, w.Body)
	}
}

func TestSignedCommitsLinksAndDependencies(t *testing.T) {
	p := newPushRepo(t)
	p.push("main", map[string]string{"a.txt": "one\n", "go.mod": "module x\n\nrequire golang.org/x/text v0.3.0\n", "requirements.txt": "django==3.2.1\n"})
	sha := runGit(t, p.work, "rev-parse", "HEAD")

	// Signing keys: public Ed25519 keys only.
	_, key, _ := ed25519.GenerateKey(nil)
	line := sshsig.PublicKey(key.Public().(ed25519.PublicKey))
	if w := do(p.h, "PUT", "/api/git/signing-keys", `{"keys":["ssh-rsa AAAA"]}`, actor); w.Code != http.StatusBadRequest {
		t.Errorf("an RSA key: %d %s", w.Code, w.Body)
	}
	if w := do(p.h, "PUT", "/api/git/signing-keys", `{"keys":["`+line+` me@laptop","","`+line+`"]}`, actor); w.Code != http.StatusOK || strings.Count(w.Body.String(), "SHA256:") != 1 || !strings.Contains(w.Body.String(), "me@laptop") {
		t.Errorf("keys: %d %s", w.Code, w.Body)
	}
	if w := do(p.h, "GET", "/api/git/repos/notes/commit/"+sha, "", owner); w.Code != http.StatusOK || strings.Contains(w.Body.String(), `"signature"`) || !strings.Contains(w.Body.String(), `"files"`) {
		t.Errorf("an unsigned commit: %d %s", w.Code, w.Body)
	}

	// Link rules.
	for _, bad := range []string{"1x=https://e.example/<num>", "T-=https://e.example/", "T-=javascript:alert(<num>)", "T-=https://e.example/<num> t-=https://e.example/<num>"} {
		body, _ := json.Marshal(map[string]any{"action": "git_links", "args": map[string]string{"name": "notes", "links": bad}})
		if w := do(p.h, "POST", "/api/actions", string(body), actor); w.Code == http.StatusOK || w.Code == http.StatusAccepted {
			t.Errorf("link rules %q were taken: %d", bad, w.Code)
		}
	}
	p.action(`{"action":"git_links","args":{"name":"notes","links":"TICKET-=https://tracker.example/browse/TICKET-<num>"}}`)
	if w := do(p.h, "GET", "/api/git/repos/notes", "", owner); !strings.Contains(w.Body.String(), `"links":[{"prefix":"TICKET-","url":"https://tracker.example/browse/TICKET-\u003cnum\u003e"}]`) {
		t.Errorf("after setting links: %s", w.Body)
	}

	// The dependency check asks a stand-in for the database.
	var asked []string
	osv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Queries []struct {
				Package struct{ Name, Ecosystem string }
				Version string
			}
		}
		json.NewDecoder(r.Body).Decode(&q)
		out := []string{}
		for _, x := range q.Queries {
			asked = append(asked, x.Package.Ecosystem+" "+x.Package.Name+" "+x.Version)
			if x.Package.Name == "django" {
				out = append(out, `{"vulns":[{"id":"GHSA-xxxx-yyyy-zzzz"}]}`)
			} else {
				out = append(out, `{}`)
			}
		}
		io.WriteString(w, `{"results":[`+strings.Join(out, ",")+`]}`)
	}))
	defer osv.Close()
	p.s.deps.addr, p.s.deps.client = osv.URL, osv.Client()
	if w := do(p.h, "GET", "/api/git/repos/notes/deps", "", owner); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "last") {
		t.Errorf("before a check: %d %s", w.Code, w.Body)
	}
	w := do(p.h, "POST", "/api/git/repos/notes/deps/check", "", actor)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"packages":2`) || !strings.Contains(w.Body.String(), "GHSA-xxxx-yyyy-zzzz") || !strings.Contains(w.Body.String(), `"commit":"`+sha) {
		t.Fatalf("check: %d %s", w.Code, w.Body)
	}
	if len(asked) != 2 || asked[0] != "Go golang.org/x/text 0.3.0" || asked[1] != "PyPI django 3.2.1" {
		t.Errorf("asked %v", asked)
	}
	if got := lastAuditWith(p.s, "dependencies"); !strings.Contains(got, "against 1 package") {
		t.Errorf("activity: %q", got)
	}
	osv.Close()
	if w := do(p.h, "POST", "/api/git/repos/notes/deps/check", "", actor); w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "CG-552") {
		t.Errorf("a database that is down: %d %s", w.Code, w.Body)
	}
	if w := do(p.h, "GET", "/api/git/repos/notes/deps", "", owner); !strings.Contains(w.Body.String(), "GHSA-xxxx-yyyy-zzzz") {
		t.Errorf("the last result didn't stand: %s", w.Body)
	}
}
