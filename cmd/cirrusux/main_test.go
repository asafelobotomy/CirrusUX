package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"cirrusux/internal/agent"
	"cirrusux/internal/gateway"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/seal"
	"cirrusux/internal/snapshot"
)

const agentToken = "0123456789abcdef0123456789abcdef"

// rig is a real gateway behind a certificate nobody vouches for, with an
// agent that says yes to everything but stopping "stuck".
type rig struct {
	*httptest.Server
	t   *testing.T
	dir string
	// may is what the owner picks when the browser opens; "" is no.
	may       string
	keys      keyStore
	answering sync.Once
	// more adds to what the server reports, and does to what it answers.
	more func(*snapshot.Snapshot)
	does func(id, action string, args map[string]string) (output string, known bool)
}

func newRig(t *testing.T) *rig {
	t.Helper()
	box, err := seal.New(bytes.Repeat([]byte{1}, seal.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	cfg := gateway.Config{
		Box:          box,
		AllowedUsers: []string{"owner@example.com"}, AgentToken: agentToken, ServerName: "atlas", ServerHost: "atlas", GatewayName: "gw", Setup: "split",
		TZ: time.UTC, TZName: "UTC", Auth: "tailscale", TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}, Wake: "none",
		Hosts: []string{"127.0.0.1"}, DataDir: t.TempDir(), Git: true, GitDir: t.TempDir(), GitMaxPush: 1 << 20,
	}
	store, err := gateway.OpenStore(cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	s := gateway.NewServer(cfg, store, gateway.NewPower(gateway.PowerOptions{Server: "atlas", Gateway: "gw", Split: true, Dev: true}), fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}})
	t.Cleanup(s.Close)
	r := &rig{Server: httptest.NewTLSServer(s.Handler()), t: t, dir: t.TempDir(), may: "full"}
	r.keys = fileKeys(r.dir)
	r.Config.ErrorLog = nil
	t.Cleanup(r.Close)
	return r
}

func (r *rig) report() {
	r.t.Helper()
	now := time.Now()
	snap := snapshot.Snapshot{Host: "atlas", TakenAt: now, Protocol: snapshot.Protocol, Actions: agent.Actions(), Features: []string{helperapi.ModStayAwake, helperapi.ModSleep}, Power: snapshot.Power{Since: now.Add(-time.Hour)},
		Containers: []snapshot.Container{{Name: "kavita", State: "running", Health: "healthy", Status: "Up \x1b[2J1 hour"}, {Name: "stuck", State: "exited", Health: "exited"}},
		Disk:       &snapshot.Disk{TotalBytes: 4e12, FreeBytes: 1.5e12}}
	if r.more != nil {
		r.more(&snap)
	}
	r.agent("POST", "/agent/snapshot", snap)
	r.answering.Do(func() { go r.answer() })
}

func (r *rig) answer() {
	for r.t.Context().Err() == nil {
		var c struct {
			ID, Action string
			Args       map[string]string
		}
		if !r.agent("GET", "/agent/commands", nil, &c) || c.ID == "" {
			continue
		}
		if c.Args["name"] == "stuck" {
			r.agent("POST", "/agent/results", map[string]any{"id": c.ID, "ok": false, "error": "it won't stop"})
			continue
		}
		if r.does != nil {
			if out, ok := r.does(c.ID, c.Action, c.Args); ok {
				r.agent("POST", "/agent/results", map[string]any{"id": c.ID, "ok": true, "output": []string{out}})
				continue
			}
		}
		r.agent("POST", "/agent/results", map[string]any{"id": c.ID, "ok": true, "output": []string{c.Action + " \x1b[31mran"}})
	}
}

func (r *rig) agent(method, path string, in any, out ...any) bool {
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	q, _ := http.NewRequestWithContext(r.t.Context(), method, r.URL+path, body)
	q.Header.Set("Authorization", "Bearer "+agentToken)
	res, err := r.Client().Do(q)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if len(out) > 0 {
		_ = json.NewDecoder(res.Body).Decode(out[0])
	}
	return res.StatusCode < 300
}

// owner makes a request as the owner's browser does.
func (r *rig) owner(method, at string, form url.Values) (*http.Response, string) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	q, err := http.NewRequest(method, at, body)
	if err != nil {
		r.t.Fatal(err)
	}
	q.Header.Set("Tailscale-User-Login", "owner@example.com")
	q.Header.Set("X-Cirrus-Request", "1")
	if form != nil {
		q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := r.Client().Do(q)
	if err != nil {
		r.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

var nextRe = regexp.MustCompile(`http-equiv="refresh" content="0;url=([^"]+)"`)

// browse is the owner answering the page that login opens.
func (r *rig) browse(page string) (err error) {
	defer func() {
		if err != nil {
			r.t.Errorf("the browser: %v", err)
		}
	}()
	res, body := r.owner("GET", page, nil)
	if res.StatusCode != 200 || !strings.Contains(body, "Let laptop use atlas?") {
		return errors.New("the page: " + body)
	}
	form := url.Values{"request": {res.Request.URL.Query().Get("request")}, "answer": {"allow"}, "may": {r.may}}
	if r.may == "" {
		form.Set("answer", "deny")
	}
	_, body = r.owner("POST", r.URL+"/oauth/approve", form)
	m := nextRe.FindStringSubmatch(body)
	if m == nil {
		return errors.New("the answer: " + body)
	}
	next, err := http.Get(html.UnescapeString(m[1]))
	if err == nil {
		defer next.Body.Close()
		if next.StatusCode != 200 {
			err = errors.New(m[1] + ": " + next.Status)
		}
	}
	return err
}

type result struct {
	code     int
	out, err string
}

// run runs the tool. in is what is typed; "" is nobody there.
func (r *rig) run(in string, args ...string) result {
	var out, errs bytes.Buffer
	t := &tool{in: strings.NewReader(in), out: &out, err: &errs, getenv: func(string) string { return "" }, asks: in != "", dir: r.dir, browse: r.browse, keys: r.keys}
	code := t.main(args)
	return result{code, out.String(), errs.String()}
}

func (r *rig) want(got result, code int, out, errs string) {
	r.t.Helper()
	if got.code != code || !strings.Contains(got.out, out) || !strings.Contains(got.err, errs) {
		r.t.Errorf("exit %d\nout: %s\nerr: %s\nwanted exit %d, %q, %q", got.code, got.out, got.err, code, out, errs)
	}
}

func (r *rig) login() {
	r.t.Helper()
	if got := r.run("y\n", "login", r.URL, "--name", "laptop"); got.code != 0 {
		r.t.Fatalf("login: %d %s", got.code, got.err)
	}
}

func TestLogin(t *testing.T) {
	r := newRig(t)
	r.want(r.run("", "status"), exitSignin, "", "cirrusux login")
	r.want(r.run("", "login", r.URL), exitUsage, "", "add --fingerprint")
	r.want(r.run("n\n", "login", r.URL), exitFailed, "", "not signed in")
	r.may = ""
	r.want(r.run("y\n", "login", r.URL, "--name", "laptop"), exitSignin, "", "the panel said no")
	r.may = "full"
	r.login()
	b, err := os.ReadFile(filepath.Join(r.dir, "cirrusux", "config.json"))
	if err != nil || !strings.Contains(string(b), `"keep": "system"`) || strings.Contains(string(b), "cxl_") {
		t.Fatalf("settings: %v %s", err, b)
	}
	if fi, _ := os.Stat(filepath.Join(r.dir, "cirrusux", "config.json")); fi.Mode().Perm() != 0o600 {
		t.Errorf("others can read the settings: %v", fi.Mode())
	}
	// Signing in again takes the place of the key before.
	r.login()
	if _, body := r.owner("GET", r.URL+"/api/cli", nil); strings.Count(body, `"laptop"`) != 1 {
		t.Errorf("keys: %s", body)
	}
	r.want(r.run("", "servers"), 0, "usual", "")
	r.want(r.run("", "servers"), 0, "atlas", "") // by the name it gave itself
	// Another certificate at the same address isn't accepted.
	b, _ = os.ReadFile(filepath.Join(r.dir, "cirrusux", "config.json"))
	s := string(b)
	i := strings.Index(s, `"fingerprint": "`) + len(`"fingerprint": "`)
	if err := os.WriteFile(filepath.Join(r.dir, "cirrusux", "config.json"), []byte(s[:i]+strings.Repeat("0", 64)+s[i+64:]), 0o600); err != nil {
		t.Fatal(err)
	}
	r.want(r.run("", "status"), exitFailed, "", "isn't the one you accepted")
	r.login()
	r.want(r.run("", "logout"), 0, "", "Signed out")
	if _, body := r.owner("GET", r.URL+"/api/cli", nil); strings.Contains(body, `"laptop"`) {
		t.Errorf("the key outlived logout: %s", body)
	}
	r.want(r.run("", "status"), exitSignin, "", "")
	r.login()
	// A key that can't be read here any more is left, and the tool says so.
	if err := r.keys.remove(r.URL); err != nil {
		t.Fatal(err)
	}
	r.want(r.run("y\n", "login", r.URL, "--name", "laptop"), 0, "", "couldn't be removed")
	if _, body := r.owner("GET", r.URL+"/api/cli", nil); strings.Count(body, `"laptop"`) != 2 {
		t.Errorf("keys: %s", body)
	}
}

func TestNeedsHTTPS(t *testing.T) {
	for in, want := range map[string]string{
		"homeserver.example.ts.net": "https://homeserver.example.ts.net", "https://A.example:8443/x?y": "https://a.example:8443", "http://127.0.0.1:8064": "http://127.0.0.1:8064",
		"http://192.0.2.1": "", "": "", "ftp://x": "", "https://me:pw@x": "",
	} {
		u, err := panelURL(in)
		if got := ""; err == nil && u.String() != want || err != nil && got != want {
			t.Errorf("%q: %v %v, want %q", in, u, err, want)
		}
	}
}

func TestEverydayCommands(t *testing.T) {
	r := newRig(t)
	r.login()
	r.report()
	r.want(r.run("", "status"), 0, "1 of 2 running", "")
	r.want(r.run("", "status"), 0, "1.5 TB free of 4.0 TB", "")
	got := r.run("", "apps")
	r.want(got, 0, "kavita", "")
	if strings.Contains(got.out, "\x1b") {
		t.Errorf("an escape reached the terminal: %q", got.out)
	}
	r.want(r.run("", "apps", "--json"), 0, `"name": "kavita"`, "")
	r.want(r.run("", "backup"), 0, "none yet", "")
	r.want(r.run("", "wake"), 0, "", "awake already")

	// A change is asked about, and isn't made without an answer.
	r.want(r.run("", "apps", "restart", "kavita"), exitUsage, "", "needs --yes")
	r.want(r.run("n\n", "apps", "restart", "kavita"), exitFailed, "", "nothing was changed")
	r.want(r.run("y\n", "--no-input", "apps", "restart", "kavita"), exitUsage, "", "needs --yes")
	r.want(r.run("", "activity"), 0, "", "")
	if got := r.run("", "activity"); strings.Contains(got.out, "Restarted") {
		t.Errorf("it was restarted without a yes: %s", got.out)
	}
	r.want(r.run("y\n", "apps", "restart", "kavita"), 0, "container_restart [31mran", "Restarted kavita")
	r.want(r.run("", "activity"), 0, "Restarted kavita (from the command line, laptop)", "")
	r.want(r.run("", "apps", "stop", "kavita", "-y"), 0, "", "To undo it: cirrusux do container_start name=kavita")
	r.want(r.run("", "apps", "stop", "stuck", "--yes"), exitFailed, "", "it failed: it won't stop")
	r.want(r.run("", "apps", "stop", "nothing", "--yes"), exitFailed, "", "unknown container")
	r.want(r.run("", "logs", "kavita", "--lines", "5"), 0, "logs", "")
	r.want(r.run("", "awake", "off", "-y"), 0, "allow_sleep", "")
	r.want(r.run("", "sleep", "--wait"), exitUsage, "", "doesn't take --wait")
}

func TestDoAndAPI(t *testing.T) {
	r := newRig(t)
	r.login()
	r.want(r.run("", "do", "git_create", "name=notes", "--yes"), 0, "", "To undo it: cirrusux do git_delete name=notes")
	r.want(r.run("", "api", "/api/git/repos"), 0, `"name":"notes"`, "")
	// Its failure comes after it was accepted.
	r.want(r.run("", "do", "git_delete", "name=nothing", "--yes"), exitFailed, "", "CG-")
	got := r.run("", "do", "git_delete", "name=notes", "--yes", "--json")
	var o outcome
	if err := json.Unmarshal([]byte(got.out), &o); err != nil || o.Undo == nil {
		t.Fatalf("%v %+v", err, got)
	}
	trash := "trash=" + o.Undo.Args["trash"]
	r.want(r.run("", "do", "git_purge", trash, "--yes"), exitUsage, "", "needs --confirm notes")
	r.want(r.run("", "do", "git_purge", trash, "--confirm", "other"), exitUsage, "", `has to be "notes"`)
	r.want(r.run("y\n", "do", "git_purge", trash), exitFailed, "", "nothing was changed")
	r.want(r.run("notes\n", "do", "git_purge", trash), 0, "", "Done.")

	r.want(r.run("", "actions"), 0, "container_restart", "")
	r.want(r.run("", "actions", "git_purge"), 0, "--confirm", "")
	r.want(r.run("", "do", "nonsense"), exitFailed, "", "unknown action")
	r.want(r.run("", "do", "git_create", "name"), exitUsage, "", "NAME=VALUE")
	for _, p := range []string{"/api/people", "/api/mcp", "/api/cli", "/api/setup", "/api/me/signin"} {
		r.want(r.run("", "api", p), exitRefused, "", "Only the panel")
	}
	r.want(r.run("", "api", "POST", "/api/git/tokens", "-y"), exitRefused, "", "Only the panel")
	r.want(r.run("", "api", "POST", "/api/updates/check"), exitUsage, "", "needs --yes")
	r.want(r.run("", "api", "POST", "/api/actions"), exitUsage, "", "cirrusux do")
	r.want(r.run(`{"name":"Me","emails":["me@example.com"]}`, "api", "PUT", "/api/git/me", "--data", "-", "-y"), 0, "", "")
	r.want(r.run("", "activity"), 0, "on their Git profile (from the command line, laptop)", "")
	r.want(r.run("", "api", "POST", "/api/updates/check", "-y"), 0, "", "")
	r.want(r.run("", "activity"), 0, "Used the command line, laptop: POST /api/updates/check", "")
	r.want(r.run("", "sleep", "-y"), exitAsleep, "", "isn't awake")
}

// A server that never sleeps says so in a sentence, and nothing is tried.
func TestSleepNotSetUp(t *testing.T) {
	r := newRig(t)
	r.more = func(s *snapshot.Snapshot) { s.Features = []string{"backup"} }
	r.does = func(_, action string, _ map[string]string) (string, bool) {
		t.Errorf("the server was asked for %s", action)
		return "", false
	}
	r.login()
	r.report()
	for _, args := range [][]string{{"sleep", "-y"}, {"awake", "30", "-y"}, {"awake", "off", "-y"}} {
		got := r.run("", args...)
		if got.code == 0 || !strings.Contains(got.err, "Sleep isn't set up on this server.") || strings.Contains(got.err, "helper") {
			t.Errorf("%v: %d %s", args, got.code, got.err)
		}
	}
	if got := r.run("", "activity"); strings.Contains(got.out, "awake") || strings.Contains(got.out, "sleep") {
		t.Errorf("Activity: %s", got.out)
	}
}

func TestViewOnly(t *testing.T) {
	r := newRig(t)
	r.may = "look"
	r.login()
	r.report()
	r.want(r.run("", "status"), 0, "running", "")
	r.want(r.run("", "do", "os_check"), 0, "os_check", "")
	r.want(r.run("", "logs", "kavita"), exitRefused, "", "view only")
	r.want(r.run("", "apps", "restart", "kavita", "-y"), exitRefused, "", "view only")
	r.want(r.run("", "api", "/api/chat"), exitRefused, "", "view only")
	r.want(r.run("", "api", "DELETE", "/api/chat", "-y"), exitRefused, "", "view only")
	if got := r.run("", "actions"); strings.Contains(got.out, "container_restart") || strings.Contains(got.out, "\nlogs") {
		t.Errorf("it is offered what it may not do: %s", got.out)
	}
}

func TestFlags(t *testing.T) {
	rest, f, err := parseFlags([]string{"-y", "do", "--confirm=a b", "x", "--lines", "3", "--", "--yes=no", "-z"})
	if err != nil || strings.Join(rest, "|") != "do|x|--yes=no|-z" || !f.on("yes") || f["confirm"] != "a b" || f["lines"] != "3" {
		t.Errorf("%v %v %v", rest, f, err)
	}
	for _, bad := range [][]string{{"--nope"}, {"-x"}, {"--yes=1"}, {"--lines"}, {"--confirm="}, {"-yes"}} {
		if _, _, err := parseFlags(bad); err == nil {
			t.Errorf("%v was taken", bad)
		}
	}
	r := &rig{t: t, dir: t.TempDir()}
	r.want(r.run("", "help"), 0, "login ADDRESS", "")
	r.want(r.run("", "help", "do"), 0, "--confirm NAME", "")
	r.want(r.run("", "nonsense"), exitUsage, "", "no command")
	r.want(r.run("", "version"), 0, "cirrusux", "")
	r.want(r.run("", "--version"), 0, "cirrusux ", "")
	if got := quote("it's"); got != `'it'\''s'` {
		t.Errorf("quote: %s", got)
	}
}
