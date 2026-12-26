package gateway

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"cirrusux/internal/githost"
	"cirrusux/internal/people"
)

func TestGitActivityAndProfile(t *testing.T) {
	p := newPushRepo(t)
	p.push("main", map[string]string{"README.md": "hello"})
	p.push("side", map[string]string{"b.txt": "b"})
	var a GitActivity
	if c := getJSON(t, p.h, "/api/git/activity", &a); c != 200 {
		t.Fatal(c)
	}
	if len(a.Repos) != 1 || a.Repos[0].All != 2 || a.Repos[0].Mine != 0 || a.Repos[0].Weeks[activityWeeks-1] != 2 {
		t.Errorf("repos: %+v", a.Repos)
	}
	// owner signs in with an address, which is the first guess at theirs.
	if len(a.Me.Emails) != 1 || a.Me.Emails[0] != "owner@example.com" || len(a.Emails) != 1 || a.Emails[0].Mine {
		t.Fatalf("me: %+v, seen: %+v", a.Me, a.Emails)
	}
	theirs := a.Emails[0].Email
	put := func(body string) int { return do(p.h, "PUT", "/api/git/me", body, actor).Code }
	if c := put(`{"name":"Alex","emails":["` + theirs + `","` + theirs + `"]}`); c != 200 {
		t.Fatal(c)
	}
	a = GitActivity{}
	getJSON(t, p.h, "/api/git/activity", &a)
	if a.Me.Name != "Alex" || len(a.Me.Emails) != 1 || a.Repos[0].Mine != 2 || len(a.RecentMine) != 2 || a.First == nil {
		t.Errorf("after claiming the address: %+v", a)
	}
	total := [2]int{}
	for _, d := range a.Days {
		total[0] += d[0]
		total[1] += d[1]
	}
	if total != [2]int{2, 2} {
		t.Errorf("days: %v", a.Days)
	}
	for _, bad := range []string{`{"emails":["not an address"]}`, `{"name":"a\nb"}`, `{"emails":["Alex <a@example.com>"]}`, `nope`} {
		if c := put(bad); c != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, c)
		}
	}
	if again := openGitPeople(p.s.gitPeople.path); again.get("owner@example.com").Name != "Alex" {
		t.Error("the profile isn't kept")
	}
}

func TestActivityCountsDaysHere(t *testing.T) {
	zone := time.FixedZone("east", 10*3600)
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, zone)
	a := GitActivity{Days: map[string][2]int{}}
	late := time.Date(2026, 12, 25, 20, 0, 0, 0, time.UTC) // the 26th in the east
	h := githost.History{Commits: []githost.Authored{{At: late, Email: "a@b"}, {At: now.AddDate(-9, 0, 0), Email: "a@b"}, {At: now.AddDate(1, 0, 0), Email: "a@b"}}}
	ra := a.count("x", h, map[string]bool{"a@b": true}, map[string]*EmailSeen{}, now.AddDate(-activityYears, 0, 0), now)
	if a.Days["2026-12-26"] != [2]int{1, 1} || len(a.Days) != 1 || ra.All != 3 {
		t.Errorf("%+v %+v", a.Days, ra)
	}
}

func TestAllBuildsAndPipelines(t *testing.T) {
	p := newPushRepo(t)
	p.push("main", map[string]string{
		".cirrus/build.yml":   "steps:\n  - name: test\n    image: alpine:3\n    commands:\n      - true\n",
		".cirrus/nightly.yml": "schedule:\n  - daily 03:00\nsteps:\n  - name: links\n    image: alpine:3\n    commands:\n      - true\n",
		".cirrus/broken.yml":  "steps: what\n",
	})
	var all AllPipelines
	if c := getJSON(t, p.h, "/api/git/pipelines", &all); c != 200 || len(all.Pipelines) != 3 {
		t.Fatalf("%d %+v", c, all)
	}
	byName := map[string]PipelineInfo{}
	for _, x := range all.Pipelines {
		byName[x.Name] = x
	}
	if x := byName["build"]; x.Branch != "main" || len(x.Steps) != 1 || x.Steps[0] != "test" || x.Error != "" {
		t.Errorf("build: %+v", x)
	}
	if x := byName["nightly"]; len(x.Schedule) != 1 || x.Next != nil {
		t.Errorf("a schedule that is off has no next time: %+v", x)
	}
	if byName["broken"].Error == "" {
		t.Error("a broken pipeline doesn't say so")
	}
	if _, err := p.s.buildSettings.set("notes", BuildSettings{OnSchedule: true}); err != nil {
		t.Fatal(err)
	}
	all = AllPipelines{}
	getJSON(t, p.h, "/api/git/pipelines", &all)
	for _, x := range all.Pipelines {
		if x.Name == "nightly" && (x.Next == nil || !x.Next.After(time.Now()) || x.Next.After(time.Now().Add(25*time.Hour))) {
			t.Errorf("next: %v", x.Next)
		}
	}
	for _, r := range []*BuildRun{{ID: "0123456789abcdef", Repo: "notes", State: "passed", Created: time.Now()}, {ID: "0123456789abcdee", Repo: "gone", State: "passed", Created: time.Now()}} {
		if err := p.s.builds.add(r); err != nil {
			t.Fatal(err)
		}
	}
	var runs []BuildRun
	if getJSON(t, p.h, "/api/git/builds", &runs); len(runs) != 1 || runs[0].Repo != "notes" {
		t.Errorf("builds: %+v", runs)
	}
}

// A repository's answer says whether this person may change it.
func TestRepoSaysWhoMayChangeIt(t *testing.T) {
	p := newPushRepo(t)
	if err := p.s.people.Add(people.Person{ID: "ana", Role: people.Member, Tailscale: "ana@example.com"}); err != nil {
		t.Fatal(err)
	}
	ana := map[string]string{"Tailscale-User-Login": "ana@example.com", "X-Cirrus-Request": "1"}
	may := func(hdr map[string]string) bool {
		w := do(p.h, "GET", "/api/git/repos/notes", "", hdr)
		var r struct {
			MayChange *bool `json:"mayChange"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil || r.MayChange == nil {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		return *r.MayChange
	}
	if !may(actor) || may(ana) {
		t.Error("only the owner may change it at first")
	}
	if err := p.s.people.MadeRepo("ana", "notes"); err != nil {
		t.Fatal(err)
	}
	if !may(ana) {
		t.Error("someone may not change the repository they made")
	}
}
