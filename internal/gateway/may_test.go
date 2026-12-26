package gateway

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/files"
	"cirrusux/internal/people"
	"cirrusux/internal/snapshot"
	"cirrusux/internal/storage"
)

// addPerson makes an account that signs in as <id>@example.com and returns
// the headers of its requests.
func addPerson(t *testing.T, s *Server, id, role string, perms people.Perms, folders ...people.Folder) map[string]string {
	t.Helper()
	if err := s.people.Add(people.Person{ID: id, Role: role, Perms: perms, Folders: folders, Tailscale: id + "@example.com"}); err != nil {
		t.Fatal(err)
	}
	return map[string]string{"Tailscale-User-Login": id + "@example.com", "X-Cirrus-Request": "1"}
}

// Every route and every action has a line in may.go, and every line is of
// a route or an action there is.
func TestEverythingHasANeed(t *testing.T) {
	found := map[string]bool{}
	list, _ := filepath.Glob("*.go")
	for _, f := range list {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		for _, m := range regexp.MustCompile(`api\.HandleFunc\("([^"]+)"`).FindAllStringSubmatch(string(b), -1) {
			found[m[1]] = true
			if routeNeeds[m[1]] == nil {
				t.Errorf("%s: %s isn't in routeNeeds, so only owners can use it: say so there", f, m[1])
			}
		}
		if strings.Contains(string(b), "apiMux.Handle") {
			t.Errorf("%s adds a route past routes.HandleFunc, which checks permissions", f)
		}
	}
	if len(found) < 60 {
		t.Fatalf("found only %d routes", len(found))
	}
	for p := range routeNeeds {
		if !found[p] {
			t.Errorf("routeNeeds has %s, which isn't a route", p)
		}
	}
	for a := range actionSpecs {
		if actionNeeds[a] == nil {
			t.Errorf("%s isn't in actionNeeds, so only owners can use it: say so there", a)
		}
	}
	for a := range actionNeeds {
		if _, ok := actionSpecs[a]; !ok {
			t.Errorf("actionNeeds has %s, which isn't an action", a)
		}
	}
}

// What each role may do, by asking.
func TestRolesOverHTTP(t *testing.T) {
	s, h := newTestServer(t)
	snap := awakeSnap()
	snap.Features = []string{"files"}
	if err := s.store.SaveSnapshot(snap); err != nil {
		t.Fatal(err)
	}
	who := map[string]map[string]string{
		"nobody": addPerson(t, s, "nobody", people.Viewer, people.Perms{people.Apps: people.None, people.Code: people.None, people.Server: people.None}),
		"viewer": addPerson(t, s, "viewer", people.Viewer, nil),
		"member": addPerson(t, s, "member", people.Member, nil, people.Folder{Path: "/mnt/media"}, people.Folder{Path: "/srv/m", Change: true}),
		"admin":  addPerson(t, s, "admin", people.Admin, nil),
		"owner":  actor,
	}
	rank := []string{"nobody", "viewer", "member", "admin", "owner"}
	action := func(name string, args ...string) string {
		m := map[string]string{}
		for i := 0; i+1 < len(args); i += 2 {
			m[args[i]] = args[i+1]
		}
		b, _ := json.Marshal(ActionReq{Action: name, Args: m})
		return string(b)
	}
	for _, x := range []struct {
		from, method, path, body string // from is the least role that may
	}{
		{"nobody", "GET", "/api/state", ""}, {"nobody", "GET", "/api/me", ""}, {"nobody", "GET", "/api/changelog", ""},
		{"viewer", "GET", "/api/store", ""}, {"viewer", "GET", "/api/git/repos", ""}, {"viewer", "GET", "/api/digest", ""}, {"viewer", "GET", "/api/release", ""},
		{"admin", "POST", "/api/release/check", ""}, {"admin", "POST", "/api/store/preview", "{}"}, {"admin", "GET", "/api/terminal", ""},
		{"admin", "PUT", "/api/git/mirror/token", "{}"}, {"member", "GET", "/api/files/transfers", ""},
		{"owner", "GET", "/api/people", ""}, {"owner", "POST", "/api/people", "{}"}, {"owner", "PUT", "/api/people/viewer", "{}"},
		{"owner", "PUT", "/api/people/rules", "{}"}, {"owner", "PUT", "/api/people/roles", "{}"}, {"owner", "POST", "/api/people/viewer/invite", ""},
		{"owner", "DELETE", "/api/people/requests/x", ""}, {"owner", "PUT", "/api/people/shared", "{}"}, {"owner", "POST", "/api/people/viewer/reset", "{}"},
		{"member", "POST", "/api/actions", action("container_start", "name", "kavita")},
		{"member", "POST", "/api/actions", action("stay_awake", "minutes", "30")},
		{"admin", "POST", "/api/actions", action("backup_run")}, {"admin", "POST", "/api/actions", action("logs", "source", "container:kavita")},
		{"admin", "POST", "/api/actions", action("os_upgrade")}, {"admin", "POST", "/api/actions", action("sleep_now")},
		{"admin", "POST", "/api/actions", action("transfers")},
		{"member", "POST", "/api/actions", action("files_list", "file", "/mnt/media/films")},
		{"admin", "POST", "/api/actions", action("files_list", "file", "/mnt")}, {"admin", "POST", "/api/actions", action("files_list", "file", "/mnt/mediaX")},
		{"admin", "POST", "/api/actions", action("files_delete", "file", "/mnt/media/a")},
		{"member", "POST", "/api/actions", action("files_delete", "file", "/srv/m/a")},
		{"admin", "POST", "/api/actions", action("files_move", "file", "/srv/m/a", "to", "/mnt/media/a")},
		{"admin", "POST", "/api/actions", action("files_restore", "trash", "20260101-000000-abcdef01", "file", "/srv/m/a")},
		{"admin", "PUT", "/api/files/upload?path=/mnt/media/x", ""}, {"admin", "GET", "/api/files/download?path=/etc/passwd", ""},
		{"admin", "GET", "/api/files/download?path=/mnt/media/../x", ""},
	} {
		allowed := false
		for _, r := range rank {
			allowed = allowed || r == x.from
			if allowed && (strings.Contains(x.path, "download") || strings.Contains(x.path, "upload")) {
				continue // would wait for the server
			}
			w := do(h, x.method, x.path, x.body, who[r])
			if refused := w.Code == http.StatusForbidden && strings.Contains(w.Body.String(), "Your account can't"); refused == allowed {
				t.Errorf("%s %s %s %s: %d %s", r, x.method, x.path, x.body, w.Code, strings.TrimSpace(w.Body.String()))
			}
		}
	}
}

func TestStateIsCutDown(t *testing.T) {
	used := uint64(1)
	full := awakeSnap()
	full.Backups.Files = []snapshot.BackupFile{{Name: "secret-backup"}}
	full.Storage = &storage.Result{}
	full.Disk = &snapshot.Disk{TotalBytes: used}
	full.Power.Reasons = []string{"ssh: ana"}
	full.Errors = []string{"x"}
	v := viewFor(people.Access{Role: people.Viewer, Perms: people.Perms{}}, &full)
	if len(v.Containers)+len(v.Backups.Files)+len(v.Errors)+len(v.Power.Reasons) != 0 || v.Storage != nil || v.Disk != nil {
		t.Errorf("someone with nothing sees %+v", v)
	}
	b, _ := json.Marshal(v)
	for _, want := range []string{`"containers":[]`, `"files":[]`, `"temps":[]`, `"timeline":[]`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("no %s in %s", want, b)
		}
	}
	v = viewFor(people.Access{Role: people.Viewer, Perms: people.Starts[people.Viewer]}, &full)
	if len(v.Containers) != 2 || len(v.Backups.Files) != 0 || v.Storage != nil {
		t.Errorf("a viewer sees %+v", v)
	}
	if viewFor(people.Everything("a", ""), &full) != &full || viewFor(people.Access{}, nil) != nil {
		t.Error("an owner's view is cut")
	}
}

func TestOthersActionsAreHidden(t *testing.T) {
	s, h := newTestServer(t)
	if err := s.store.SaveSnapshot(awakeSnap()); err != nil {
		t.Fatal(err)
	}
	sam, kim := addPerson(t, s, "sam", people.Member, nil), addPerson(t, s, "kim", people.Member, people.Perms{people.Server: people.None})
	w := do(h, "POST", "/api/actions", `{"action":"container_start","args":{"name":"nginx_server"}}`, sam)
	var got struct{ ID string }
	if json.Unmarshal(w.Body.Bytes(), &got) != nil || got.ID == "" {
		t.Fatal(w.Code, w.Body)
	}
	for name, x := range map[string]struct {
		hdr  map[string]string
		code int
	}{"sam": {sam, 200}, "kim": {kim, 404}, "owner": {actor, 200}} {
		if w := do(h, "GET", "/api/actions/"+got.ID, "", x.hdr); w.Code != x.code {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	s.record(AuditEntry{Who: "sam", What: "Deleted /srv/x", Area: people.Files})
	s.record(AuditEntry{Who: "owner@example.com", What: "Locked an account"})
	s.record(AuditEntry{Who: "owner@example.com", What: "Changed the sign-in rules", Area: areaPeople})
	s.record(AuditEntry{Who: "owner@example.com", What: "Installed x", Area: people.Apps, Undo: "Remove", UndoAction: &ActionReq{Action: "app_remove"}})
	sees := func(hdr map[string]string) string { return do(h, "GET", "/api/changelog", "", hdr).Body.String() }
	if b := sees(kim); strings.Contains(b, "/srv/x") || strings.Contains(b, "Locked") || strings.Contains(b, "rules") || !strings.Contains(b, "Installed x") || strings.Contains(b, "app_remove") {
		t.Errorf("kim sees %s", b)
	}
	if b := sees(sam); !strings.Contains(b, "/srv/x") || !strings.Contains(b, "Locked") || strings.Contains(b, "rules") {
		t.Errorf("sam sees %s", b)
	}
	if b := sees(actor); !strings.Contains(b, "rules") || !strings.Contains(b, "app_remove") {
		t.Errorf("the owner sees %s", b)
	}
}

func TestChosenFoldersOnly(t *testing.T) {
	a := people.Access{Role: people.Member, Perms: people.Perms{people.Files: people.Own}, Folders: []people.Folder{{Path: "/mnt/media/films"}, {Path: "/srv/sam", Change: true}, {Path: "/nowhere/x"}}}
	o := placesFor(a, files.Overview{
		Drives:  []files.Drive{{Path: "/mnt/media", Reach: map[string]string{"ana": "change"}}, {Path: "/srv"}, {Path: "/mnt/private"}},
		Deleted: []files.Deleted{{Path: "/srv/sam/a"}, {Path: "/srv/ana/b"}, {Path: "/mnt/media/films/c"}},
	})
	if len(o.Drives) != 2 || o.Drives[0].Path != "/mnt/media/films" || len(o.Drives[0].Reach) != 0 || o.Drives[1].Label != "sam" {
		t.Errorf("drives: %+v", o.Drives)
	}
	if len(o.Deleted) != 1 || o.Deleted[0].Path != "/srv/sam/a" {
		t.Errorf("deleted: %+v", o.Deleted)
	}
	b, _ := json.Marshal(files.Listing{Path: "/mnt/media/films"})
	c := answerFor(a, Command{ActionReq: ActionReq{Action: "files_list"}, Output: []string{string(b)}})
	if !strings.Contains(c.Output[0], `"readOnly":true`) {
		t.Errorf("a folder to read only: %s", c.Output[0])
	}
	if c := answerFor(a, Command{ActionReq: ActionReq{Action: "files_places"}, Output: []string{"not json"}}); len(c.Output) != 0 {
		t.Error("an answer that couldn't be cut down was passed on")
	}
}

func TestOwnRepositories(t *testing.T) {
	s, h := newGitServer(t)
	sam, kim, vic := addPerson(t, s, "sam", people.Member, nil), addPerson(t, s, "kim", people.Member, nil), addPerson(t, s, "vic", people.Viewer, nil)
	act := func(hdr map[string]string, action, args string) (int, Command) {
		w := do(h, "POST", "/api/actions", `{"action":"`+action+`","args":`+args+`}`, hdr)
		var got struct{ ID string }
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		var c Command
		for i := 0; got.ID != "" && i < 200; i++ {
			if c, _ = s.queue.Get(got.ID); c.State == "done" || c.State == "failed" {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		return w.Code, c
	}
	if code, c := act(sam, "git_create", `{"name":"diary"}`); code != http.StatusAccepted || c.State != "done" {
		t.Fatal(code, c)
	}
	if code, _ := act(vic, "git_create", `{"name":"x"}`); code != http.StatusForbidden {
		t.Errorf("a viewer made a repository: %d", code)
	}
	if code, _ := act(kim, "git_describe", `{"name":"diary","description":"mine"}`); code != http.StatusForbidden {
		t.Errorf("kim changed sam's: %d", code)
	}
	if code, c := act(sam, "git_rename", `{"name":"diary","to":"notes"}`); code != http.StatusAccepted || c.State != "done" {
		t.Errorf("sam's own rename: %d %+v", code, c)
	}
	if code, _ := act(sam, "git_mirror", `{"name":"notes","to":"ana/other","mode":"on"}`); code == http.StatusAccepted {
		t.Error("a member chose where the GitHub token writes")
	}
	push := "/git/notes.git/info/refs?service=git-receive-pack"
	fetch := "/git/notes.git/info/refs?service=git-upload-pack"
	for name, x := range map[string]struct {
		hdr  map[string]string
		path string
		code int
	}{"sam pushes": {sam, push, 200}, "kim pushes": {kim, push, 403}, "kim fetches": {kim, fetch, 200}, "vic fetches": {vic, fetch, 200}, "the owner pushes": {actor, push, 200}} {
		if w := do(h, "GET", x.path, "", x.hdr); w.Code != x.code {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	// A token does no more than its owner, whatever it says.
	basic := func(secret string) map[string]string {
		return map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte("git:"+secret))}
	}
	secret, _, err := s.gitTokens.Create("kim", "t", "read-write", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if w := do(h, "GET", push, "", basic(secret)); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "CG-107") {
		t.Errorf("kim's token pushes: %d %s", w.Code, w.Body)
	}
	if err := s.people.Update("kim", func(p *people.Person) error { p.Perms = people.Perms{people.Code: people.None}; return nil }); err != nil {
		t.Fatal(err)
	}
	if w := do(h, "GET", fetch, "", basic(secret)); w.Code == http.StatusOK {
		t.Error("a token outlived its owner's access")
	}
	code, c := act(sam, "git_delete", `{"name":"notes"}`)
	if code != http.StatusAccepted || c.Undo == nil {
		t.Fatal(code, c)
	}
	if code, _ := act(vic, "git_restore", `{"trash":"`+c.Undo.Args["trash"]+`"}`); code != http.StatusForbidden {
		t.Errorf("vic undid it: %d", code)
	}
	if code, c := act(sam, "git_restore", `{"trash":"`+c.Undo.Args["trash"]+`"}`); code != http.StatusAccepted || c.State != "done" {
		t.Errorf("sam's own undo: %d %+v", code, c)
	}
	// Removing someone takes their tokens with them.
	if w := do(h, "DELETE", "/api/people/kim", "", actor); w.Code != http.StatusNoContent {
		t.Fatal(w.Code, w.Body)
	}
	if _, ok := s.gitTokens.Check(secret); ok {
		t.Error("a removed person's token still works")
	}
}

func TestSettingsArePersonal(t *testing.T) {
	s, h := newTestServer(t)
	s.store.ui = UIDoc{Version: 3, Data: json.RawMessage(`{"css":"old"}`)}
	vic := addPerson(t, s, "vic", people.Viewer, nil)
	if w := do(h, "PUT", "/api/ui", `{"baseVersion":3,"data":{"css":"vic's"}}`, vic); w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body)
	}
	if b := do(h, "GET", "/api/ui", "", actor).Body.String(); !strings.Contains(b, "old") {
		t.Errorf("the owner got %s", b)
	}
	if b := do(h, "GET", "/api/ui", "", vic).Body.String(); !strings.Contains(b, "vic's") {
		t.Errorf("vic got %s", b)
	}
}

func TestPanelHearsWhatItCannotDo(t *testing.T) {
	s, _ := newTestServer(t)
	of := func(role string, change people.Perms) []string {
		return s.refusedTo(people.Access{ID: "x", Role: role, Perms: change})
	}
	if got := of(people.Owner, nil); len(got) != 0 {
		t.Errorf("an owner is refused %v", got)
	}
	got := of(people.Member, people.Perms{people.Apps: people.Use, people.Server: people.Look})
	for a, want := range map[string]bool{"container_restart": false, "app_install": true, "os_upgrade": true, "stay_awake": false, "git_create": false} {
		if slices.Contains(got, a) != want {
			t.Errorf("a member's list has %s: %v, want %v", a, !want, want)
		}
	}
}

// The Activity page asks for more entries than the pages that show the
// latest few, up to a limit.
func TestActivityLimit(t *testing.T) {
	s, h := newTestServer(t)
	for range 130 {
		s.record(AuditEntry{Who: "sam", What: "x"})
	}
	for query, want := range map[string]int{"": 100, "?limit=5": 5, "?limit=120": 120, "?limit=-1": 100, "?limit=x": 100, "?limit=99999": 130} {
		var got []AuditEntry
		if c := getJSON(t, h, "/api/changelog"+query, &got); c != 200 || len(got) != want {
			t.Errorf("%q: %d, %d entries, want %d", query, c, len(got), want)
		}
	}
}
