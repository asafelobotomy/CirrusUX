package agent

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func framed(lines int) []byte {
	var b bytes.Buffer
	for i := range lines {
		l := fmt.Sprintf("line %04d %s\n", i, strings.Repeat("x", 600))
		h := [8]byte{1}
		binary.BigEndian.PutUint32(h[4:], uint32(len(l)))
		b.Write(h[:])
		b.WriteString(l)
	}
	return b.Bytes()
}

// A busy app's log loses its oldest lines, never its newest.
func TestLongLogsKeepTheNewest(t *testing.T) {
	out := tail{max: logBytes}
	raw := framed(500)
	if err := demux(&out, bytes.NewReader(raw[:len(raw)-5])); err != nil {
		t.Fatal(err)
	}
	got := out.lines()
	if !strings.HasPrefix(got[len(got)-1], "line 0499 ") || !strings.HasPrefix(got[0], "line ") || len(got) < 300 {
		t.Errorf("%d lines, from %.12q to %.12q", len(got), got[0], got[len(got)-1])
	}
	if l := cutLines([]string{"aaa", "bb", "c"}, 5); len(l) != 2 || l[0] != "bb" {
		t.Errorf("cut to %q", l)
	}
}

// A result the gateway won't take is sent again without its output.
func TestRefusedResultLosesItsOutput(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b bytes.Buffer
		_, _ = b.ReadFrom(r.Body)
		got = append(got, b.String())
		if strings.Contains(b.String(), "too much") {
			http.Error(w, "bad body", http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	a := New(Config{GatewayURL: srv.URL + "/agent/snapshot", Token: "t"}, &Collector{})
	a.report(context.Background(), result{ID: "x", OK: true, Output: []string{"too much"}})
	if len(got) != 2 || !strings.Contains(got[1], `"ok":true`) || !strings.Contains(got[1], "couldn't be sent") {
		t.Errorf("sent: %q", got)
	}
}

// Apps colour their output; the Logs page shows text, so the codes go.
func TestLogLinesLoseColourCodes(t *testing.T) {
	in := []string{
		"\x1b[36m2026-12-28T10:00:00Z\x1b[0m [\x1b[32mSERVER\x1b[0m] \x1b[36mINFO:\x1b[0m Listening on 3001",
		"\x1b[1;31mfailed\x1b[m to read [config]\r",
		"\x1b]0;title\x07plain \x1b[2Kline",
		"no codes [36m here",
	}
	want := []string{
		"2026-12-28T10:00:00Z [SERVER] INFO: Listening on 3001",
		"failed to read [config]",
		"plain line",
		"no codes [36m here",
	}
	if got := plainLines(in); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}
