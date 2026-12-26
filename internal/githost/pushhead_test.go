package githost

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
)

func pkt(s string) string { return fmt.Sprintf("%04x%s", len(s)+4, s) }

func TestReadPushHead(t *testing.T) {
	zero, a, b := strings.Repeat("0", 40), strings.Repeat("a", 40), strings.Repeat("b", 40)
	pack := "PACK-and-the-rest"
	cases := []struct {
		name, in string
		ok       bool
		refs     string
		opts     string
	}{
		{"one branch", pkt(a+" "+b+" refs/heads/main\x00report-status side-band-64k\n") + "0000" + pack, true, "refs/heads/main", ""},
		{"several, with options", pkt(a+" "+b+" refs/heads/main\x00report-status push-options") + pkt(zero+" "+a+" refs/tags/v1\n") + pkt(b+" "+zero+" refs/heads/old") + "0000" + pkt("ci.skip\n") + pkt("other=1") + "0000" + pack,
			true, "refs/heads/main refs/tags/v1 refs/heads/old", "ci.skip other=1"},
		{"options not asked for stay unread", pkt(a+" "+b+" refs/heads/main\x00report-status") + "0000" + pkt("ci.skip") + "0000", true, "refs/heads/main", ""},
		{"shallow first", pkt("shallow "+a) + pkt(a+" "+b+" refs/heads/main\x00x") + "0000", true, "refs/heads/main", ""},
		{"nothing to push", "0000", true, "", ""},
		{"a signed push", pkt("push-cert\x00report-status") + pkt("certificate version 0.1\n") + "0000", false, "", ""},
		{"a NUL in a later name", pkt(a+" "+b+" refs/heads/x\x00caps") + pkt(a+" "+b+" refs/heads/main\x00hidden") + "0000", false, "", ""},
		{"a space in a name", pkt(a+" "+b+" refs/heads/ma in\x00caps") + "0000", false, "", ""},
		{"not an object", pkt("zz "+b+" refs/heads/main") + "0000", false, "", ""},
		{"mixed lengths", pkt(a+" "+b+b[:24]+" refs/heads/main") + "0000", false, "", ""},
		{"cut short", pkt(a + " " + b + " refs/heads/main\x00caps"), false, "", ""},
		{"bad length", "zzzz", false, "", ""},
		{"a delimiter", pkt(a+" "+b+" refs/heads/main") + "0001", false, "", ""},
	}
	for _, c := range cases {
		rest := strings.NewReader(c.in)
		head, took := ReadPushHead(rest, 1<<20)
		var refs []string
		for _, cmd := range head.Commands {
			refs = append(refs, cmd.Ref)
		}
		if head.OK != c.ok || strings.Join(refs, " ") != c.refs || strings.Join(head.Options, " ") != c.opts {
			t.Errorf("%s: ok=%v refs=%q opts=%q", c.name, head.OK, refs, head.Options)
		}
		// Nothing of the request is lost to the reading.
		left, _ := io.ReadAll(rest)
		if string(took)+string(left) != c.in {
			t.Errorf("%s: the request came back changed", c.name)
		}
	}
	head, _ := ReadPushHead(strings.NewReader(pkt(zero+" "+a+" refs/heads/new\x00c")+pkt(a+" "+zero+" refs/heads/gone")+"0000"), 1<<20)
	if !head.Commands[0].Creates() || head.Commands[0].Deletes() || !head.Commands[1].Deletes() || head.HasOption("ci.skip") {
		t.Errorf("creates and deletes: %+v", head)
	}
}

// A list of changes longer than the limit isn't read: the caller treats
// the push as touching everything.
func TestReadPushHeadLimit(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	var in bytes.Buffer
	for i := range 100 {
		in.WriteString(pkt(fmt.Sprintf("%s %s refs/heads/b%d", a, b, i)))
	}
	in.WriteString("0000")
	whole := in.String()
	head, took := ReadPushHead(&in, 512)
	if head.OK || len(took) != 512 || string(took)+in.String() != whole {
		t.Errorf("ok=%v took=%d", head.OK, len(took))
	}
}
