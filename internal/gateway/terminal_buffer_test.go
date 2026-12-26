//go:build linux

package gateway

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTermBufferCarriesOn(t *testing.T) {
	b, done, ctx := newTermBuffer(), make(chan struct{}), context.Background()
	b.write([]byte("one\ntwo\n"), done)
	r, start, end := b.attach("a", 0, false)
	if start != 0 || end != 8 || string(b.next(ctx, r)) != "one\ntwo\n" {
		t.Fatalf("first read: %d to %d", start, end)
	}
	b.detach(r)
	b.write([]byte("three\n"), done)
	r, start, _ = b.attach("a", 4, false)
	if got := string(b.next(ctx, r)); start != 4 || got != "two\nthree\n" {
		t.Errorf("carrying on at 4: %d %q", start, got)
	}
	// Another page is refused, unless it takes over; then this one stops.
	if x, _, _ := b.attach("b", 0, false); x != nil {
		t.Error("a second page read along")
	}
	if x, _, _ := b.attach("b", 0, true); x == nil || b.next(ctx, r) != nil {
		t.Error("taking over left the first page reading")
	}
	// A page's own lost connection doesn't stand in its way.
	if x, _, _ := b.attach("b", 0, false); x == nil {
		t.Error("the same page was refused")
	}
	b.close()
}

func TestTermBufferWithoutAPage(t *testing.T) {
	b, done := newTermBuffer(), make(chan struct{})
	line := []byte(strings.Repeat("x", 1023) + "\n")
	for range 2 * termKeep / len(line) { // never waits: no page is open
		b.write(line, done)
	}
	b.write([]byte("half"), done)
	r, start, end := b.attach("a", 0, false)
	got := b.next(context.Background(), r)
	if len(b.b) != termKeep || int64(len(got)) != end-start || !bytes.HasPrefix(got, []byte("xxx")) || len(got)%len(line) != 4 {
		t.Errorf("kept %d, read %d from %d to %d", len(b.b), len(got), start, end)
	}
}

func TestTermBufferWaitsForAPage(t *testing.T) {
	b, done := newTermBuffer(), make(chan struct{})
	r, _, _ := b.attach("a", 0, false)
	wrote := make(chan struct{})
	go func() {
		b.write(make([]byte, termUnread+1), done)
		close(wrote)
	}()
	select {
	case <-wrote:
		t.Fatal("the program ran ahead of the page")
	case <-time.After(50 * time.Millisecond):
	}
	if n := len(b.next(context.Background(), r)); n != termUnread+1 {
		t.Fatalf("read %d", n)
	}
	select {
	case <-wrote:
	case <-time.After(5 * time.Second):
		t.Fatal("the program never went on")
	}
}

// A page that goes away and comes back finds its session, with what came
// out meanwhile.
func TestTerminalComesBack(t *testing.T) {
	s, ts := terminalServer(t)
	var opened struct{ ID string }
	json.NewDecoder(call(t, ts, "POST", "/api/terminal", `{"user":"alice"}`, actor).Body).Decode(&opened)
	path := "/api/terminal/" + opened.ID
	out := call(t, ts, "GET", path+"/output?view=a", "", actor)
	readUntil(t, bufio.NewReader(out.Body), "ready ssh alice")
	out.Body.Close()

	call(t, ts, "POST", path+"/input", "while away\n", actor)
	var info struct {
		Max      int
		Sessions []openTerminal
	}
	json.NewDecoder(call(t, ts, "GET", "/api/terminal", "", actor).Body).Decode(&info)
	if info.Max != terminalSessions || len(info.Sessions) != 1 || info.Sessions[0].ID != opened.ID || info.Sessions[0].User != "alice" {
		t.Fatalf("sessions: %+v", info)
	}
	if n := len(s.ownTerminals("someone@example.com")); n != 0 {
		t.Errorf("another person sees %d", n)
	}
	out = call(t, ts, "GET", path+"/output?view=b&take=1", "", actor)
	if out.Header.Get("X-Cirrus-From") != "0" || out.Header.Get("X-Cirrus-End") == "" {
		t.Errorf("headers: %v", out.Header)
	}
	r := bufio.NewReader(out.Body)
	readUntil(t, r, "while away")
	call(t, ts, "DELETE", path, "", actor)
	io.Copy(io.Discard, r)
	if res := call(t, ts, "GET", path+"/output?view=b", "", actor); res.StatusCode != http.StatusNotFound {
		t.Errorf("an ended session: %d", res.StatusCode)
	}
}
