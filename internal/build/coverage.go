package build

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Coverage is how many of a project's lines (statements, for Go) its
// tests ran.
type Coverage struct {
	Covered int `json:"covered"`
	Total   int `json:"total"`
	// Min is the least the pipeline accepts, in percent; 0 is none.
	Min float64 `json:"min,omitempty"`
}

// Percent is the share covered.
func (c Coverage) Percent() float64 {
	if c.Total == 0 {
		return 0
	}
	return 100 * float64(c.Covered) / float64(c.Total)
}

// TooLow says why the coverage fails the build, or "".
func (r *ReportResult) TooLow(min float64) string {
	switch {
	case min <= 0:
		return ""
	case r.Coverage == nil || r.Coverage.Total == 0:
		return fmt.Sprintf("The pipeline asks for %g%% coverage, and no coverage could be read", min)
	case r.Coverage.Percent() < min:
		// Cut, not rounded: 79.96 must not read as 80.0.
		return fmt.Sprintf("Coverage is %.1f%%, under the %g%% the pipeline asks for", float64(int(r.Coverage.Percent()*10))/10, min)
	}
	return ""
}

// lines says which of a file's lines ran; a line two reports name counts once.
type lines map[string]bool

func (l lines) hit(key string, ran bool) { l[key] = l[key] || ran }

func (c *Coverage) add(l lines) {
	c.Total += len(l)
	for _, ran := range l {
		if ran {
			c.Covered++
		}
	}
}

// read adds one coverage file: Cobertura or JaCoCo XML, LCOV, or a Go
// cover profile.
func (c *Coverage) read(b []byte) error {
	b = bytes.TrimSpace(b)
	switch {
	case len(b) == 0:
		return errors.New("is empty")
	case b[0] == '<':
		return c.readXML(b)
	case bytes.HasPrefix(b, []byte("mode: ")):
		return c.readGo(b)
	case bytes.HasPrefix(b, []byte("TN:")) || bytes.HasPrefix(b, []byte("SF:")):
		return c.readLCOV(b)
	}
	return errors.New("isn't Cobertura, JaCoCo, LCOV or a Go cover profile")
}

func (c *Coverage) readGo(b []byte) error {
	type block struct {
		statements int
		ran        bool
	}
	blocks := map[string]block{}
	for line := range strings.Lines(string(b)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "mode: ") {
			continue
		}
		f := strings.Fields(line) // file.go:1.2,3.4 statements count
		if len(f) < 3 {
			return errors.New("isn't a whole Go cover profile")
		}
		n, err := strconv.Atoi(f[len(f)-2])
		if err != nil || n < 0 || n > 1<<20 {
			return errors.New("isn't a whole Go cover profile")
		}
		key := strings.Join(f[:len(f)-2], " ")
		blocks[key] = block{n, blocks[key].ran || f[len(f)-1] != "0"}
	}
	for _, x := range blocks {
		c.Total += x.statements
		if x.ran {
			c.Covered += x.statements
		}
	}
	return nil
}

func (c *Coverage) readLCOV(b []byte) error {
	l := lines{}
	file := ""
	for line := range strings.Lines(string(b)) {
		kind, rest, _ := strings.Cut(strings.TrimSpace(line), ":")
		switch kind {
		case "SF":
			file = rest
		case "DA": // line,times[,checksum]
			f := strings.Split(rest, ",")
			if len(f) < 2 {
				return errors.New("isn't a whole LCOV file")
			}
			l.hit(file+":"+f[0], strings.Trim(f[1], "0") != "")
		}
	}
	c.add(l)
	return nil
}

func (c *Coverage) readXML(b []byte) error {
	l := lines{}
	root, file, pkg := "", "", ""
	err := walkXML(b, func(e xml.StartElement) {
		name := e.Name.Local
		if root == "" {
			root = name
		}
		switch {
		case root == "coverage" && name == "class":
			file = attr(e, "filename")
		case root == "coverage" && name == "line":
			l.hit(file+":"+attr(e, "number"), strings.Trim(attr(e, "hits"), "0") != "")
		case root == "report" && name == "package":
			pkg = attr(e, "name")
		case root == "report" && name == "sourcefile":
			file = pkg + "/" + attr(e, "name")
		case root == "report" && name == "line": // ci: instructions of the line that ran
			l.hit(file+":"+attr(e, "nr"), strings.Trim(attr(e, "ci"), "0") != "")
		}
	}, func([]byte) {}, func(string) {})
	if err != nil {
		return err
	}
	if root != "coverage" && root != "report" {
		return errors.New("is XML, but neither Cobertura nor JaCoCo")
	}
	c.add(l)
	return nil
}
