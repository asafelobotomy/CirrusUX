package gateway

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/people"
	"cirrusux/internal/snapshot"
)

func addCLIKey(t *testing.T, h http.Handler, may string) (secret, id string) {
	t.Helper()
	w := do(h, "POST", "/api/cli/keys", `{"name":"Desk","may":"`+may+`","days":30}`, ownerPost)
	var v struct {
		Secret string
		Key    cliKeyView
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != http.StatusCreated {
		t.Fatalf("make a key: %d %s", w.Code, w.Body)
	}
	return v.Secret, v.Key.ID
}

func auth(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

func TestCLIKnowsEveryRoute(t *testing.T) {
	for p := range routeNeeds {
		if _, ok := cliNeeds[p]; !ok {
			t.Errorf("%s isn't in cliNeeds, so the command line can't use it: say so there", p)
		}
	}
	for p := range cliNeeds {
		if routeNeeds[p] == nil {
			t.Errorf("cliNeeds has %s, which isn't a route", p)
		}
	}
	for p := range cliQuiet {
		if cliNeeds[p] == cliNever {
			t.Errorf("cliQuiet has %s, which the command line can't use", p)
		}
	}
	// What changes something is never for a key that only looks, but for
	// actions, which are checked one by one.
	for p, need := range cliNeeds {
		if need == cliLook && !strings.HasPrefix(p, "GET ") && p != "POST /api/actions" && p != "POST /api/actions/check" {
			t.Errorf("a view only key may %s", p)
		}
	}
}

func TestEveryActionIsExplained(t *testing.T) {
	for a := range actionSpecs {
		if actionAbouts[a].About == "" {
			t.Errorf("%s isn't in actionAbouts: say what it does", a)
		}
	}
	for a := range actionAbouts {
		if _, ok := actionSpecs[a]; !ok {
			t.Errorf("actionAbouts has %s, which isn't an action", a)
		}
	}
}

func TestCLINeedsItsOwnKey(t *testing.T) {
	s, h := newTestServer(t)
	if err := s.store.SaveSnapshot(awakeSnap()); err != nil {
		t.Fatal(err)
	}
	secret, id := addCLIKey(t, h, mcpFull)
	mcpKey, _ := func() (string, string) {
		do(h, "PUT", "/api/mcp", `{"on":true}`, ownerPost)
		return addMCPKey(t, h, mcpFull)
	}()
	for name, hdr := range map[string]map[string]string{
		"nothing": nil, "the panel's sign-in": ownerPost, "a made-up key": auth("cxl_" + strings.Repeat("a", 52)),
		"its hash": auth(hashToken(secret)), "a connected app's key": auth(mcpKey), "no Bearer": {"Authorization": "Basic " + secret},
	} {
		if w := do(h, "GET", "/cli/api/state", "", hdr); w.Code != http.StatusUnauthorized && !strings.HasPrefix(name, "no") || w.Code == 200 {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if w := do(h, "GET", "/cli/api/state", "", auth(secret)); w.Code != 200 {
		t.Fatalf("the key: %d %s", w.Code, w.Body)
	}
	// The key is for its own address only.
	for _, p := range []string{"/api/state", "/mcp", "/"} {
		if w := do(h, "GET", p, "", auth(secret)); w.Code == 200 && p != "/" {
			t.Errorf("%s took the key", p)
		}
	}
	// A page of another site can't use it, nor reach past /cli.
	cross := auth(secret)
	cross["Origin"] = "https://evil.example"
	if w := do(h, "POST", "/cli/api/wake", "", cross); w.Code != http.StatusForbidden {
		t.Errorf("another site: %d", w.Code)
	}
	for _, p := range []string{"/cli/", "/cli/x", "/cli/agent/commands"} {
		if w := do(h, "GET", p, "", auth(secret)); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	b, err := json.Marshal(s.cli.list())
	if err != nil || strings.Contains(string(b), secret) {
		t.Errorf("the key itself is kept: %v", err)
	}
	if w := do(h, "DELETE", "/api/cli/keys/"+id, "", ownerPost); w.Code != http.StatusNoContent {
		t.Fatalf("remove: %d", w.Code)
	}
	w := do(h, "GET", "/cli/api/state", "", auth(secret))
	if w.Code != http.StatusUnauthorized || w.Header().Get(problemHeader) != "signin" {
		t.Errorf("removed: %d %q", w.Code, w.Header().Get(problemHeader))
	}
}

func TestCLIStaysOutOfThePanelsOwn(t *testing.T) {
	_, h := newTestServer(t)
	secret, _ := addCLIKey(t, h, mcpFull)
	for p, need := range cliNeeds {
		if need != cliNever {
			continue
		}
		method, path, _ := strings.Cut(p, " ")
		path = strings.NewReplacer("{id}", "x", "{login}", "x").Replace(path)
		if w := do(h, method, "/cli"+path, "{}", auth(secret)); w.Code != http.StatusForbidden || w.Header().Get(problemHeader) != "panel" {
			t.Errorf("%s: %d %q", p, w.Code, w.Body)
		}
	}
}

// The approval page and docs/CLI.md promise a view only key the same.
func TestLookWordsMatchDocs(t *testing.T) {
	doc, err := os.ReadFile("../../docs/CLI.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), "| **View only** | "+lookWords+" |") {
		t.Errorf("docs/CLI.md doesn't say of View only: %s", lookWords)
	}
	ui, err := os.ReadFile("../../web/src/pages/CommandLine.svelte")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ui), lookWords) {
		t.Errorf("the New key dialog doesn't say of View only: %s", lookWords)
	}
}

func withFiles(s snapshot.Snapshot) snapshot.Snapshot {
	s.Features = []string{helperapi.ModFiles, helperapi.ModSleep, helperapi.ModStayAwake}
	return s
}

func TestCLILevels(t *testing.T) {
	s, h := newTestServer(t)
	if err := s.store.SaveSnapshot(withFiles(awakeSnap())); err != nil {
		t.Fatal(err)
	}
	secret, id := addCLIKey(t, h, mcpLook)
	act := func(body string) (int, string) {
		w := do(h, "POST", "/cli/api/actions", body, auth(secret))
		return w.Code, w.Header().Get(problemHeader)
	}
	const logs, awake = `{"action":"logs","args":{"source":"container:kavita"}}`, `{"action":"stay_awake","args":{"minutes":"30"}}`
	// Folders and file names are files too (lookWords).
	const list, places, moved = `{"action":"files_list","args":{"file":"/srv/media"}}`, `{"action":"files_places"}`, `{"action":"transfers"}`
	for _, body := range []string{logs, awake, list, places, moved} {
		if code, why := act(body); code != http.StatusForbidden || why != "level" {
			t.Errorf("view only, %s: %d %q", body, code, why)
		}
	}
	if w := do(h, "GET", "/cli/api/git/tokens", "", auth(secret)); w.Code != http.StatusForbidden || w.Header().Get(problemHeader) != "level" {
		t.Errorf("view only, the access tokens: %d", w.Code)
	}
	// Nor the answer to a listing the panel asked for.
	asked := do(h, "POST", "/api/actions", list, ownerPost)
	var made struct{ ID string }
	if err := json.Unmarshal(asked.Body.Bytes(), &made); err != nil || made.ID == "" {
		t.Fatalf("the panel's listing: %d %s", asked.Code, asked.Body)
	}
	if w := do(h, "GET", "/cli/api/actions/"+made.ID, "", auth(secret)); w.Code != http.StatusForbidden {
		t.Errorf("view only, a listing's answer: %d", w.Code)
	}
	// Activity, without what was done with files: it names them.
	s.record(AuditEntry{Who: "owner@example.com", What: "Viewed /srv/media/letter.pdf", Area: people.Files})
	s.record(AuditEntry{Who: "owner@example.com", What: "Checked for updates"})
	if w := do(h, "GET", "/cli/api/changelog", "", auth(secret)); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "letter.pdf") || !strings.Contains(w.Body.String(), "Checked for updates") {
		t.Errorf("view only, Activity: %d %s", w.Code, w.Body)
	}
	if code, _ := act(`{"action":"os_check"}`); code != http.StatusAccepted {
		t.Errorf("view only, os_check: %d", code)
	}
	if w := do(h, "PUT", "/api/cli/keys/"+id, `{"may":"full"}`, ownerPost); w.Code != 200 {
		t.Fatalf("full access: %d %s", w.Code, w.Body)
	}
	for _, body := range []string{logs, awake} {
		if code, _ := act(body); code != http.StatusAccepted {
			t.Errorf("full access, %s: %d", body, code)
		}
	}
	for _, body := range []string{`{"may":"everything"}`, `{}`} {
		if w := do(h, "PUT", "/api/cli/keys/"+id, body, ownerPost); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", body, w.Code)
		}
	}
	if w := do(h, "PUT", "/api/cli/keys/none", `{"may":"look"}`, ownerPost); w.Code != http.StatusNotFound {
		t.Errorf("no such key: %d", w.Code)
	}
}

func TestCLIKeysEnd(t *testing.T) {
	now := time.Now()
	past, soon := now.Add(-time.Minute), now.Add(time.Hour)
	for name, c := range map[string]struct {
		k     CLIKey
		ended bool
	}{
		"for good": {CLIKey{Created: now.Add(-9000 * time.Hour)}, false},
		"past":     {CLIKey{Expires: &past}, true},
		"to come":  {CLIKey{Expires: &soon}, false},
	} {
		if got := c.k.ended(now); got != c.ended {
			t.Errorf("%s: ended is %v", name, got)
		}
	}
	s, _ := newTestServer(t)
	secret, k, err := s.cli.add("owner@example.com", "laptop", mcpLook, 0, true)
	if err != nil || k.Expires == nil || time.Until(*k.Expires).Round(time.Hour) != cliIdleFor {
		t.Fatalf("a signed-in key: %+v %v", k, err)
	}
	if err := s.cli.change(func(list []CLIKey) ([]CLIKey, error) { list[0].Expires = &past; return list, nil }); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.cli.check(secret); ok {
		t.Error("a key that wasn't used for 30 days still works")
	}
	for _, bad := range []struct {
		name, may string
		days      int
	}{{"", mcpFull, 1}, {"x", "", 1}, {"x", mcpFull, -1}, {"x", mcpFull, 100000}} {
		if _, _, err := s.cli.add("owner@example.com", bad.name, bad.may, bad.days, false); err == nil {
			t.Errorf("%+v was taken", bad)
		}
	}
}

// Cutting a key off ends what it has open, such as a log that streams.
func TestCLICutOffEndsRequests(t *testing.T) {
	s, _ := newTestServer(t)
	_, k, err := s.cli.add("owner@example.com", "laptop", mcpFull, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	stopped := make(chan struct{})
	done, ok := s.cli.begin(k, func() { close(stopped) })
	if !ok {
		t.Fatal("a fresh key can't begin")
	}
	defer done()
	if _, err := s.cli.remove(func(x CLIKey) bool { return x.ID == k.ID }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Error("its request goes on")
	}
	if _, ok := s.cli.begin(k, func() {}); ok {
		t.Error("a removed key began a request")
	}
}

func TestCLISigninRefuses(t *testing.T) {
	_, h := newTestServer(t)
	good := url.Values{"port": {"40000"}, "state": {strings.Repeat("s", 43)}, "name": {"laptop"}, "challenge": {strings.Repeat("c", 43)}}
	w := do(h, "GET", "/cli/signin?"+good.Encode(), "", owner)
	to := w.Header().Get("Location")
	if w.Code != http.StatusSeeOther || !strings.HasPrefix(to, "/oauth/approve?request=") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := do(h, "GET", to, "", owner); w.Code != 200 || !strings.Contains(w.Body.String(), "Let laptop use") || !strings.Contains(w.Body.String(), lookWords) {
		t.Errorf("the page: %d %s", w.Code, w.Body)
	}
	if w := do(h, "GET", to, "", nil); w.Code == 200 {
		t.Error("anybody sees the page")
	}
	for k, v := range map[string]string{"port": "80", "state": "short", "name": "", "challenge": "x"} {
		q := url.Values{}
		for n := range good {
			q.Set(n, good.Get(n))
		}
		q.Set(k, v)
		if w := do(h, "GET", "/cli/signin?"+q.Encode(), "", owner); w.Code != http.StatusBadRequest {
			t.Errorf("%s=%q: %d", k, v, w.Code)
		}
	}
	form := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	if w := do(h, "POST", "/cli/key", "code=made-up&verifier=x", form); w.Code != http.StatusBadRequest {
		t.Errorf("a made-up code: %d", w.Code)
	}
}

// The code of one kind of sign-in is no good for the other, and a stolen
// one is no good without the verifier.
func TestCLICodeIsItsOwn(t *testing.T) {
	s, h := mcpOn(t, testConfig())
	code := func(cli bool) string {
		c := newSecret()
		s.mcpAsks.mu.Lock()
		putAsk(&s.mcpAsks.codes, hashToken(c), mcpAsk{cli: cli, owner: "owner@example.com", may: mcpFull, name: "x", challenge: strings.Repeat("c", 43)}, mcpCodeFor)
		s.mcpAsks.mu.Unlock()
		return c
	}
	form := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	for _, cli := range []bool{true, false} {
		if w := do(h, "POST", "/cli/key", url.Values{"code": {code(cli)}, "verifier": {"not it"}}.Encode(), form); w.Code != http.StatusBadRequest {
			t.Errorf("cli %v: %d", cli, w.Code)
		}
	}
	if w := do(h, "POST", "/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {code(true)}, "code_verifier": {strings.Repeat("v", 43)}}.Encode(), form); w.Code == 200 {
		t.Error("a connected app swapped the tool's code")
	}
	if len(s.cli.list()) != 0 {
		t.Error("a key was made")
	}
}

func TestActionsAreExplained(t *testing.T) {
	cfg := testConfig()
	cfg.ManyPeople = false // as it is outside tests
	s, h := newTestServerWith(t, cfg)
	if err := s.store.SaveSnapshot(awakeSnap()); err != nil {
		t.Fatal(err)
	}
	w := do(h, "POST", "/api/actions/check", `{"action":"stay_awake","args":{"minutes":"30"}}`, ownerPost)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"log"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := do(h, "GET", "/api/changelog", "", owner); strings.Contains(w.Body.String(), "awake") {
		t.Errorf("checking took the action: %s", w.Body)
	}
	if w := do(h, "POST", "/api/actions/check", `{"action":"nonsense"}`, ownerPost); w.Code < 400 {
		t.Errorf("nonsense: %d", w.Code)
	}
	var list []struct{ Action string }
	if err := json.Unmarshal(do(h, "GET", "/api/actions", "", owner).Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(list, func(a struct{ Action string }) bool { return a.Action == "account_create" }) {
		t.Error("it lists an action nobody may take")
	}
}
