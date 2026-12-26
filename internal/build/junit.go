package build

import (
	"bytes"
	"cmp"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// maxXMLDepth is how deep a report's elements may nest. Real ones reach
// about ten; the reader keeps every open element in memory.
const maxXMLDepth = 100

// walkXML calls start, text and end for each part of an XML file.
func walkXML(b []byte, start func(xml.StartElement), text func([]byte), end func(string)) error {
	// Test output pasted into a report often holds colour codes and other
	// control characters, which XML doesn't allow.
	b = ansi.ReplaceAll(b, nil)
	b = bytes.Map(func(r rune) rune {
		if r < ' ' && r != '\t' && r != '\n' && r != '\r' {
			return -1
		}
		return r
	}, b)
	d := xml.NewDecoder(bytes.NewReader(b))
	d.CharsetReader = func(charset string, in io.Reader) (io.Reader, error) {
		switch strings.ToLower(charset) {
		case "us-ascii", "ascii", "utf8":
			return in, nil
		}
		return nil, fmt.Errorf("is in %q; write it as UTF-8", clip(charset, 40))
	}
	for depth := 0; ; {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("isn't well-formed XML: %s", clip(err.Error(), 200))
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth++; depth > maxXMLDepth {
				return errors.New("is nested too deeply")
			}
			start(t)
		case xml.CharData:
			text(t)
		case xml.EndElement:
			depth--
			end(t.Name.Local)
		}
	}
}

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// readJUnit adds a JUnit XML file, the format nearly every test tool can
// write. The counts come from the tests themselves, not from the totals
// a file claims.
func (t *TestSummary) readJUnit(b []byte) error {
	var suites []string // names of the open suites
	var c *TestCase     // the open test
	var state testState
	var body *strings.Builder // text of the open failure
	known := false
	err := walkXML(b, func(e xml.StartElement) {
		switch e.Name.Local {
		case "testsuites":
			known = true
		case "testsuite":
			known = true
			suites = append(suites, attr(e, "name"))
		case "testcase":
			suite := attr(e, "classname")
			if suite == "" && len(suites) > 0 {
				suite = suites[len(suites)-1]
			}
			// Some tools write 1,234.5 for thousands.
			secs, _ := strconv.ParseFloat(strings.ReplaceAll(attr(e, "time"), ",", ""), 64)
			c, state = &TestCase{Suite: suite, Name: attr(e, "name"), Seconds: secs}, testPassed
		case "failure", "error":
			if c != nil {
				if state != testFailed {
					c.Message = cmp.Or(attr(e, "message"), attr(e, "type"))
					body = &strings.Builder{}
				}
				state = testFailed
			}
		case "skipped":
			if c != nil && state == testPassed {
				state = testSkipped
			}
		}
	}, func(s []byte) {
		if body != nil && body.Len() < 2*maxTestMessage {
			body.Write(s[:min(len(s), 2*maxTestMessage)])
		}
	}, func(name string) {
		switch name {
		case "testsuite":
			if len(suites) > 0 {
				suites = suites[:len(suites)-1]
			}
		case "failure", "error":
			if c != nil && body != nil {
				// The text usually starts with the message; say it once.
				if s := strings.TrimSpace(body.String()); s != "" && strings.HasPrefix(s, c.Message) {
					c.Message = s
				} else if s != "" {
					c.Message += "\n" + s
				}
			}
			body = nil
		case "testcase":
			if c != nil {
				t.add(*c, state)
			}
			c = nil
		}
	})
	if err == nil && !known {
		return errors.New("is XML, but not a JUnit report")
	}
	return err
}

// readGoTest adds what `go test -json` printed.
func (t *TestSummary) readGoTest(b []byte) error {
	type event struct {
		Action, Package, ImportPath, Test, Output string
		Elapsed                                   float64
	}
	type key struct{ pkg, test string }
	said := map[key]string{} // the end of what each unfinished test printed
	failed := map[string]bool{}
	seen := false
	for line := range bytes.Lines(b) {
		var e event
		if json.Unmarshal(line, &e) != nil || e.Action == "" {
			continue // a tool's own words between the events
		}
		seen = true
		// What the compiler said comes under ImportPath: "pkg [pkg.test]".
		pkg, _, _ := strings.Cut(cmp.Or(e.Package, e.ImportPath), " ")
		k := key{pkg, e.Test}
		c := TestCase{Suite: pkg, Name: e.Test, Seconds: e.Elapsed}
		switch e.Action {
		case "output", "build-output":
			s := strings.TrimSpace(e.Output)
			if strings.HasPrefix(s, "=== ") || strings.HasPrefix(s, "--- ") {
				continue
			}
			s = said[k] + e.Output
			if len(s) > 2*maxTestMessage {
				s = s[len(s)-2*maxTestMessage:]
			}
			said[k] = s
		case "pass", "skip", "fail":
			c.Message = said[k]
			if e.Action != "fail" || e.Test != "" {
				delete(said, k)
			}
			switch {
			case e.Action == "fail" && e.Test != "":
				failed[pkg] = true
				t.add(c, testFailed)
			case e.Action == "fail" && !failed[pkg]:
				// It didn't compile, or ended before a test could fail.
				c.Name = "(the package itself)"
				t.add(c, testFailed)
			case e.Test == "":
			case e.Action == "skip":
				t.add(c, testSkipped)
			default:
				t.add(c, testPassed)
			}
		}
	}
	if !seen {
		return errors.New("isn't what go test -json prints")
	}
	return nil
}
