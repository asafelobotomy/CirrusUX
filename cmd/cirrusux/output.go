package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"
	"unicode/utf8"
)

// What comes from the server can hold names and logs that somebody else
// wrote. On its way to a terminal it loses the characters that could move
// the cursor or change what is already on the screen.

// clean drops control characters but tabs and new lines.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return -1
		}
		return r
	}, s)
}

// cleaner is clean for a stream. Bytes that aren't text are shown as such.
type cleaner struct{ w io.Writer }

func (c cleaner) Write(p []byte) (int, error) {
	var b strings.Builder
	for i := 0; i < len(p); {
		r, n := utf8.DecodeRune(p[i:])
		if r == utf8.RuneError && n == 1 {
			// The rest of a character that a write cut in two is passed on.
			if p[i] >= 0xa0 {
				b.WriteByte(p[i])
			}
		} else {
			b.WriteString(clean(string(r)))
		}
		i += n
	}
	if _, err := io.WriteString(c.w, b.String()); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (t *tool) print(s string) { fmt.Fprint(t.out, clean(s)) }

func (t *tool) printJSON(v any) error {
	e := json.NewEncoder(t.out)
	e.SetIndent("", "  ")
	e.SetEscapeHTML(false)
	return e.Encode(v)
}

func (t *tool) table(head []string, rows [][]string) {
	if len(rows) == 0 {
		fmt.Fprintln(t.err, "None.")
		return
	}
	w := tabwriter.NewWriter(t.out, 0, 0, 2, ' ', 0)
	for _, row := range append([][]string{head}, rows...) {
		cells := make([]string, len(row))
		for i, c := range row {
			cells[i] = strings.Join(strings.Fields(clean(c)), " ")
		}
		fmt.Fprintln(w, strings.TrimRight(strings.Join(cells, "\t"), "\t"))
	}
	_ = w.Flush()
}

// quote is an argument as a shell takes it.
func quote(s string) string {
	if s != "" && !strings.ContainsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_=./:@,+", r))
	}) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// ago is a time as people say it.
func ago(at, now time.Time) string {
	d := now.Sub(at)
	future := d < 0
	d = d.Abs()
	n, unit := int(d.Minutes()), "minute"
	switch {
	case d < time.Minute:
		return "just now"
	case d >= 48*time.Hour:
		n, unit = int(d.Hours()/24), "day"
	case d >= time.Hour:
		n, unit = int(d.Hours()), "hour"
	}
	if n != 1 {
		unit += "s"
	}
	if future {
		return fmt.Sprintf("in %d %s", n, unit)
	}
	return fmt.Sprintf("%d %s ago", n, unit)
}

func size(n uint64) string {
	f, units := float64(n), []string{"B", "kB", "MB", "GB", "TB"}
	i := 0
	for f >= 1000 && i < len(units)-1 {
		f, i = f/1000, i+1
	}
	if f < 10 && i > 0 {
		return fmt.Sprintf("%.1f %s", f, units[i])
	}
	return fmt.Sprintf("%.0f %s", f, units[i])
}

// data opens what --data names, or nil.
func (t *tool) data() (io.ReadCloser, error) {
	switch name := t.flags["data"]; name {
	case "":
		return nil, nil
	case "-":
		return io.NopCloser(t.in), nil
	default:
		return os.Open(name)
	}
}
