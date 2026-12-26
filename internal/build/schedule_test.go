package build

import (
	"strings"
	"testing"
	"time"
)

func TestSchedule(t *testing.T) {
	const steps = "\nsteps:\n  - name: a\n    image: alpine\n    commands:\n      - true\n"
	p, err := Parse([]byte("schedule:\n  - daily 03:00\n  - weekly mon 12:30\n  - hourly" + steps))
	if err != nil {
		t.Fatal(err)
	}
	at := func(s string) time.Time {
		v, err := time.Parse("2006-01-02 15:04", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	daily := Pipeline{Schedule: p.Schedule[:1]}
	weekly := Pipeline{Schedule: p.Schedule[1:2]}
	hourly := Pipeline{Schedule: p.Schedule[2:]}
	// 2026-12-28 is a Monday.
	for _, c := range []struct {
		p         Pipeline
		prev, now string
		want      bool
	}{
		{daily, "2026-12-28 02:59", "2026-12-28 03:00", true},
		{daily, "2026-12-28 03:00", "2026-12-28 03:01", false},
		{daily, "2026-12-27 23:00", "2026-12-28 02:59", false},
		{daily, "2026-12-27 02:00", "2026-12-28 02:00", true}, // yesterday's, missed
		{weekly, "2026-12-28 12:29", "2026-12-28 12:30", true},
		{weekly, "2026-12-29 12:29", "2026-12-29 12:30", false},
		{weekly, "2026-12-28 12:30", "2027-01-04 12:29", false},
		{hourly, "2026-12-28 12:59", "2026-12-28 13:00", true},
		{hourly, "2026-12-28 13:00", "2026-12-28 13:59", false},
		{Pipeline{}, "2026-12-01 00:00", "2026-12-28 13:59", false},
	} {
		if got := c.p.Due(at(c.prev), at(c.now)); got != c.want {
			t.Errorf("%v from %s to %s: due %v, want %v", c.p.Schedule, c.prev, c.now, got, c.want)
		}
	}
	for _, bad := range []string{"daily", "daily 3:00", "daily 24:00", "weekly 03:00", "weekly monday 03:00", "hourly 10", "0 3 * * *", ""} {
		if _, err := Parse([]byte("schedule:\n  - \"" + bad + "\"" + steps)); err == nil || !strings.Contains(err.Error(), "schedule") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestPrivilegedStep(t *testing.T) {
	p, err := Parse([]byte("steps:\n  - name: a\n    image: alpine\n    privileged: true\n    commands:\n      - true\n"))
	if err != nil || !p.Steps[0].Privileged {
		t.Fatal(p, err)
	}
	r := Request{Job: "b0123456789abcdef", Repo: "x", Pipeline: p}
	args := strings.Join(RunArgs(r, 0, "/w", "", "", Limits{MemoryMB: 256, CPUs: 1, Pids: 10, Modules: "/lib/modules"}), " ")
	for _, want := range []string{"--privileged", "--user 0:0", "--volume /dev:/dev", "--network " + Network, "--memory 256m", "src=/lib/modules,dst=/lib/modules,readonly"} {
		if !strings.Contains(args, want) {
			t.Errorf("no %q in %s", want, args)
		}
	}
	for _, not := range []string{"--cap-drop", "no-new-privileges", "--read-only"} {
		if strings.Contains(args, not) {
			t.Errorf("%q in %s", not, args)
		}
	}
	p.Steps[0].Privileged = false
	if args := strings.Join(RunArgs(Request{Job: r.Job, Pipeline: p}, 0, "/w", "", "", Limits{}), " "); strings.Contains(args, "--privileged") || !strings.Contains(args, "--cap-drop ALL") {
		t.Error(args)
	}
}

func TestRelease(t *testing.T) {
	steps := "steps:\n  - name: a\n    image: alpine:3\n    commands:\n      - true\n"
	p, err := Parse([]byte("tags:\n  - v*\nartifacts:\n  - dist\nrelease:\n  title: Notes {version}\n  notes: dist/NOTES.md\n" + steps))
	if err != nil || p.Release == nil || p.Release.Name("v1.2.3") != "Notes 1.2.3" || p.Release.Notes != "dist/NOTES.md" {
		t.Fatalf("%+v %v", p.Release, err)
	}
	p, err = Parse([]byte("artifacts:\n  - dist\n  - shots\nrelease:\n  files:\n    - dist/*.AppImage\n    - out\n" + steps))
	if err != nil || !p.Release.Offers("dist/a.AppImage") || !p.Release.Offers("out/x/y") || p.Release.Offers("shots/1.png") || p.Release.Offers("dist/sub/a.AppImage") {
		t.Fatalf("files: %+v %v", p.Release, err)
	}
	p, err = Parse([]byte("artifacts:\n  - dist\nrelease: true\n" + steps))
	if err != nil || p.Release == nil || p.Release.Name("v2") != "v2" {
		t.Fatalf("release: true: %+v %v", p.Release, err)
	}
	p, err = Parse([]byte("artifacts:\n  - dist\nrelease:\n  draft: true\n  prerelease: false\n  github: false\n" + steps))
	if err != nil || !p.Release.Draft || p.Release.Prerelease == nil || *p.Release.Prerelease || !p.Release.Here {
		t.Fatalf("a draft kept here: %+v %v", p.Release, err)
	}
	if _, err := Parse([]byte("artifacts:\n  - dist\nrelease:\n  draft: maybe\n" + steps)); err == nil || !strings.Contains(err.Error(), "true or false") {
		t.Errorf("draft: maybe: %v", err)
	}
	if p, err = Parse([]byte("release: false\n" + steps)); err != nil || p.Release != nil {
		t.Fatalf("release: false: %+v %v", p.Release, err)
	}
	for _, bad := range []string{
		"release: true\n", // nothing kept to offer
		"artifacts:\n  - dist\nrelease: yes please\n",          // not true or a mapping
		"artifacts:\n  - dist\nrelease:\n  latest: true\n",     // a setting there isn't
		"artifacts:\n  - dist\nrelease:\n  notes: dist/*.md\n", // one file, not a pattern
		"artifacts:\n  - dist\nrelease:\n  notes: ../notes\n",
	} {
		if _, err := Parse([]byte(bad + steps)); err == nil {
			t.Errorf("accepted:\n%s", bad)
		}
	}
}
