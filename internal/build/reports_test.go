package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func same(s string) string { return s }

func report(t *testing.T, r Reports, files map[string]string) *ReportResult {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := ReadReports(dir, r, same)
	if err := out.check(); err != nil {
		t.Errorf("a summary its own check refuses: %v", err)
	}
	return out
}

const junit = `<?xml version="1.0" encoding="UTF-8"?>
<testsuites><testsuite name="outer" tests="999">
<testcase classname="pkg.A" name="works" time="1.5"/>
<testcase name="breaks" time="0.2"><failure message="want 1" type="AssertionError">want 1
at a.py:3` + "\x1b[31m" + `</failure><system-out>noise</system-out></testcase>
<testcase name="blows up"><error type="ValueError"/></testcase>
<testcase name="later"><skipped/></testcase>
</testsuite></testsuites>`

func TestJUnit(t *testing.T) {
	r := report(t, Reports{Tests: []string{"out/*.xml"}}, map[string]string{"out/a.xml": junit})
	s := r.Tests
	if s == nil || s.Total != 4 || s.Failed != 2 || s.Skipped != 1 || r.Problem != "" {
		t.Fatalf("%+v %+v", s, r)
	}
	if f := s.Failures[0]; f.Suite != "outer" || f.Name != "breaks" || f.Message != "want 1\nat a.py:3" {
		t.Errorf("%+v", f)
	}
	if s.Failures[1].Message != "ValueError" || s.Slowest[0].Name != "works" || s.Slowest[0].Suite != "pkg.A" {
		t.Errorf("%+v", s)
	}
}

func TestGoTestJSON(t *testing.T) {
	r := report(t, Reports{Tests: []string{"t.json"}}, map[string]string{"t.json": `{"Action":"start","Package":"m/a"}
{"Action":"run","Package":"m/a","Test":"TestX"}
{"Action":"output","Package":"m/a","Test":"TestX","Output":"=== RUN   TestX\n"}
{"Action":"output","Package":"m/a","Test":"TestX","Output":"    a_test.go:5: got 2\n"}
not json
{"Action":"fail","Package":"m/a","Test":"TestX","Elapsed":0.4}
{"Action":"pass","Package":"m/a","Test":"TestY","Elapsed":0}
{"Action":"skip","Package":"m/a","Test":"TestZ","Elapsed":0}
{"Action":"fail","Package":"m/a","Elapsed":0.5}
{"ImportPath":"m/b [m/b.test]","Action":"build-output","Output":"b.go:3:1: syntax error\n"}
{"ImportPath":"m/b [m/b.test]","Action":"build-fail"}
{"Action":"fail","Package":"m/b","Elapsed":0,"FailedBuild":"m/b [m/b.test]"}
{"Action":"pass","Package":"m/c","Elapsed":1}
`})
	s := r.Tests
	if s == nil || s.Total != 4 || s.Failed != 2 || s.Skipped != 1 {
		t.Fatalf("%+v %q", s, r.Problem)
	}
	if f := s.Failures[0]; f.Name != "TestX" || f.Message != "a_test.go:5: got 2" {
		t.Errorf("%+v", f)
	}
	if f := s.Failures[1]; f.Suite != "m/b" || !strings.Contains(f.Message, "syntax error") {
		t.Errorf("a package that didn't compile: %+v", f)
	}
}

func TestCoverageFormats(t *testing.T) {
	for name, c := range map[string]struct {
		text           string
		covered, total int
	}{
		// One block twice, as -coverpkg writes it: it counts once.
		"go":        {"mode: set\nm/a.go:1.2,3.4 3 0\nm/a.go:1.2,3.4 3 1\nm/a.go:5.2,6.4 1 0\n", 3, 4},
		"lcov":      {"TN:\nSF:a.js\nDA:1,5\nDA:2,0\nend_of_record\nSF:a.js\nDA:2,10\nDA:3,0\nend_of_record\n", 2, 3},
		"cobertura": {`<coverage line-rate="1"><packages><package><classes><class filename="a.py"><methods><method><lines><line number="1" hits="1"/></lines></method></methods><lines><line number="1" hits="1"/><line number="2" hits="0"/></lines></class></classes></package></packages></coverage>`, 1, 2},
		"jacoco":    {`<!DOCTYPE report PUBLIC "x" "report.dtd"><report name="x"><package name="p"><sourcefile name="A.java"><line nr="1" mi="0" ci="3"/><line nr="2" mi="2" ci="0"/></sourcefile></package></report>`, 1, 2},
	} {
		r := report(t, Reports{Coverage: []string{"c"}}, map[string]string{"c": c.text})
		if r.Coverage == nil || r.Coverage.Covered != c.covered || r.Coverage.Total != c.total {
			t.Errorf("%s: %+v %q", name, r.Coverage, r.Problem)
		}
	}
}

func TestReportsThatCantBeRead(t *testing.T) {
	want := Reports{Tests: []string{"t/*"}, Coverage: []string{"c"}, MinCoverage: 80}
	r := report(t, want, map[string]string{
		"t/html": "<html></html>", "t/cut": "<testsuite><testcase name='a'>", "t/deep": strings.Repeat("<a>", 5000), "t/text": "ok", "t/none": "",
	})
	for _, p := range []string{"not a JUnit report", "well-formed", "nested too deeply", "neither JUnit", "is empty", "no file matched reports: coverage"} {
		if !strings.Contains(r.Problem, p) {
			t.Errorf("missing %q in %q", p, r.Problem)
		}
	}
	if r.Coverage != nil || r.TooLow(80) == "" {
		t.Error("a minimum passed without any coverage")
	}
	// Good files still count beside bad ones; a link out isn't followed.
	dir := t.TempDir()
	os.WriteFile(dir+"/outside.xml", []byte(junit), 0o644)
	ws := filepath.Join(dir, "ws")
	os.Mkdir(ws, 0o755)
	os.Symlink("../outside.xml", ws+"/link.xml")
	if r := ReadReports(ws, Reports{Tests: []string{"*.xml"}}, same); r.Tests != nil {
		t.Error("read a report outside the workspace")
	}
}

func TestReportsHideSecretsAndStaySmall(t *testing.T) {
	var b strings.Builder
	b.WriteString("<testsuite name='s'>")
	for range 200 {
		b.WriteString("<testcase name='n'><failure>hunter2hunter2 " + strings.Repeat("é", 5000) + "</failure></testcase>")
	}
	b.WriteString("</testsuite>")
	dir := t.TempDir()
	os.WriteFile(dir+"/a.xml", []byte(b.String()), 0o644)
	r := ReadReports(dir, Reports{Tests: []string{"a.xml"}}, NewMasker(nil, []string{"hunter2hunter2"}).Hide)
	if r.Tests.Failed != 200 || len(r.Tests.Failures) != maxFailed || r.check() != nil {
		t.Fatalf("%d failed, %d named, %v", r.Tests.Failed, len(r.Tests.Failures), r.check())
	}
	if m := r.Tests.Failures[0].Message; !strings.HasPrefix(m, "*** é") {
		t.Errorf("message %.40q", m)
	}
}

func TestTooLowIsNotRoundedUp(t *testing.T) {
	r := &ReportResult{Coverage: &Coverage{Covered: 7996, Total: 10000}}
	if got := r.TooLow(80); !strings.Contains(got, "79.9%") {
		t.Errorf("%q", got)
	}
	if r.TooLow(79.96) != "" || r.TooLow(0) != "" {
		t.Error("enough coverage failed the build")
	}
}
