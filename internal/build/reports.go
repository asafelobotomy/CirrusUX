package build

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Reports are files a build's tools leave in the workspace that say how
// its tests went: results (JUnit XML, or what `go test -json` prints) and
// coverage (coverage.go). The helper reads them when the steps are over
// and puts a summary in the build's status. The files come from the
// build, so nothing in them is trusted: everything read has a limit.

// Reports is reports: in the pipeline file.
type Reports struct {
	Tests    []string `json:"tests,omitempty"`
	Coverage []string `json:"coverage,omitempty"`
	// MinCoverage fails a build that covers less, in percent; 0 is none.
	MinCoverage float64 `json:"minCoverage,omitempty"`
}

const (
	maxReportFiles = 500
	maxReportFile  = 16 << 20
	maxReportBytes = 64 << 20
	// maxFailed is how many failed tests a summary names; it counts all.
	maxFailed = 50
	maxSlow   = 5
	// Lengths of a test's name and of what it said.
	maxTestName    = 200
	maxTestMessage = 1000
)

// ReportResult is the summary.
type ReportResult struct {
	Tests    *TestSummary `json:"tests,omitempty"`
	Coverage *Coverage    `json:"coverage,omitempty"`
	// Problem says what couldn't be read, such as a file that isn't there.
	Problem string `json:"problem,omitempty"`
}

// TestSummary counts a build's tests and names the ones worth reading about.
type TestSummary struct {
	Total   int     `json:"total"`
	Failed  int     `json:"failed"`
	Skipped int     `json:"skipped"`
	Seconds float64 `json:"seconds"`
	// Failures are the failed tests, up to maxFailed; Slowest the few that
	// took longest.
	Failures []TestCase `json:"failures,omitempty"`
	Slowest  []TestCase `json:"slowest,omitempty"`
}

// TestCase is one test.
type TestCase struct {
	Suite   string  `json:"suite,omitempty"`
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds,omitempty"`
	Message string  `json:"message,omitempty"`
}

type testState int

const (
	testPassed testState = iota
	testFailed
	testSkipped
)

func (t *TestSummary) add(c TestCase, st testState) {
	t.Total++
	if !(c.Seconds >= 0 && c.Seconds < 1e7) { // not a number, or not a time
		c.Seconds = 0
	}
	t.Seconds += c.Seconds
	c.Suite, c.Name = clip(c.Suite, maxTestName), clip(cmp.Or(c.Name, "(no name)"), maxTestName)
	c.Message = clip(ansi.ReplaceAllString(c.Message, ""), maxTestMessage)
	switch st {
	case testFailed:
		t.Failed++
		if len(t.Failures) < maxFailed {
			t.Failures = append(t.Failures, c)
		}
	case testSkipped:
		t.Skipped++
		return
	}
	c.Message = ""
	if c.Seconds < 0.1 || len(t.Slowest) == maxSlow && c.Seconds <= t.Slowest[maxSlow-1].Seconds {
		return
	}
	t.Slowest = append(t.Slowest, c)
	slices.SortStableFunc(t.Slowest, func(a, b TestCase) int { return cmp.Compare(b.Seconds, a.Seconds) })
	t.Slowest = t.Slowest[:min(len(t.Slowest), maxSlow)]
}

// ansi matches the colour codes test tools print.
var ansi = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")

// clip is s as valid text of at most n bytes.
func clip(s string, n int) string {
	s = strings.TrimSpace(strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "�"))
	if len(s) <= n {
		return s
	}
	n -= len("…")
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

func readReports(v any) (*Reports, error) {
	if v == nil {
		return nil, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("reports: write tests: and coverage:, each with a list of files")
	}
	if err := onlyKeys(m, "reports", "tests", "coverage", "min_coverage"); err != nil {
		return nil, err
	}
	r := &Reports{}
	for _, f := range []struct {
		key string
		to  *[]string
	}{{"tests", &r.Tests}, {"coverage", &r.Coverage}} {
		if s, ok := m[f.key].(string); ok {
			*f.to = []string{s}
			continue
		}
		var err error
		if *f.to, err = textList(m[f.key], "reports: "+f.key+": write a list of files, one per line"); err != nil {
			return nil, err
		}
	}
	if x, ok := m["min_coverage"]; ok {
		s, _ := x.(string)
		n, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil {
			return nil, errors.New("reports: min_coverage: a percentage, such as 80")
		}
		r.MinCoverage = n
	}
	return r, nil
}

func checkReports(r *Reports) error {
	if r == nil {
		return nil
	}
	if len(r.Tests)+len(r.Coverage) == 0 {
		return errors.New("reports: name files under tests: or coverage:")
	}
	if err := checkPaths("reports: tests", r.Tests); err != nil {
		return err
	}
	if err := checkPaths("reports: coverage", r.Coverage); err != nil {
		return err
	}
	if !(r.MinCoverage >= 0 && r.MinCoverage <= 100) {
		return errors.New("reports: min_coverage: a percentage from 0 to 100")
	}
	if r.MinCoverage > 0 && len(r.Coverage) == 0 {
		return errors.New("reports: min_coverage: needs files under coverage:")
	}
	return nil
}

// ReadReports reads the reports r names in the workspace dir. hide takes a
// build's secrets out of text. Like Collect it follows no link and reads
// nothing outside dir.
func ReadReports(dir string, r Reports, hide func(string) string) *ReportResult {
	out := &ReportResult{}
	var problems []string
	root, err := os.OpenRoot(dir)
	if err != nil {
		out.Problem = "the workspace couldn't be read"
		return out
	}
	defer root.Close()
	left := int64(maxReportBytes)
	each := func(what string, patterns []string, read func([]byte) error) (any bool) {
		if len(patterns) == 0 {
			return false
		}
		names, err := matchFiles(root, patterns)
		if err != nil || len(names) == 0 {
			problems = append(problems, "no file matched reports: "+what+":")
			return false
		}
		if len(names) > maxReportFiles {
			problems = append(problems, fmt.Sprintf("%s: only the first %d files were read", what, maxReportFiles))
			names = names[:maxReportFiles]
		}
		for _, n := range names {
			b, err := readReportFile(root, n, min(left, maxReportFile))
			if err == nil {
				left -= int64(len(b))
				err = read(b)
			}
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", n, err))
				continue
			}
			any = true
		}
		return any
	}
	tests := &TestSummary{}
	if each("tests", r.Tests, tests.read) {
		out.Tests = tests
	}
	cov := &Coverage{Min: r.MinCoverage}
	if each("coverage", r.Coverage, cov.read) {
		out.Coverage = cov
	}
	for _, list := range [][]TestCase{tests.Failures, tests.Slowest} {
		for i, c := range list {
			// Hiding can make text longer (*** for a short secret), so it is cut again.
			list[i].Suite, list[i].Name = clip(hide(c.Suite), maxTestName), clip(hide(c.Name), maxTestName)
			list[i].Message = clip(hide(c.Message), maxTestMessage)
		}
	}
	out.Problem = clip(hide(strings.Join(problems, "; ")), maxTestMessage)
	return out
}

func readReportFile(root *os.Root, name string, limit int64) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, errors.New("couldn't be opened")
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return nil, errors.New("isn't a file")
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	switch {
	case err != nil:
		return nil, errors.New("couldn't be read")
	case int64(len(b)) > limit:
		return nil, errors.New("is too large")
	}
	return bytes.TrimPrefix(b, []byte("\ufeff")), nil
}

// read adds one file of results, whichever kind it is.
func (t *TestSummary) read(b []byte) error {
	switch b = bytes.TrimSpace(b); {
	case len(b) == 0:
		return errors.New("is empty")
	case b[0] == '<':
		return t.readJUnit(b)
	case b[0] == '{':
		return t.readGoTest(b)
	}
	return errors.New("is neither JUnit XML nor what go test -json prints")
}

// check makes sure a summary that came from the server is one the panel
// can keep and show.
func (r *ReportResult) check() error {
	bad := errors.New("bad reports in a build status")
	if r == nil {
		return nil
	}
	if len(r.Problem) > maxTestMessage {
		return bad
	}
	if c := r.Coverage; c != nil && (c.Covered < 0 || c.Total < c.Covered || !(c.Min >= 0 && c.Min <= 100)) {
		return bad
	}
	t := r.Tests
	if t == nil {
		return nil
	}
	if t.Failed < 0 || t.Skipped < 0 || t.Total < t.Failed+t.Skipped || len(t.Failures) > maxFailed || len(t.Slowest) > maxSlow {
		return bad
	}
	for _, c := range append(slices.Clone(t.Failures), t.Slowest...) {
		if len(c.Suite) > maxTestName || len(c.Name) > maxTestName || len(c.Message) > maxTestMessage {
			return bad
		}
	}
	return nil
}
