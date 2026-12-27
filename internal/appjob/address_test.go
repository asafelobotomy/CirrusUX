package appjob

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/tailnet"
)

type fakeTailnet struct {
	info  tailnet.Info
	now   tailnet.Served // what is published
	taken int
	fail  error
}

func (f *fakeTailnet) Info(context.Context) tailnet.Info { return f.info }
func (f *fakeTailnet) Free(_ context.Context, port int) error {
	if port == f.taken {
		return errors.New("taken")
	}
	return nil
}
func (f *fakeTailnet) Change(_ context.Context, had, want tailnet.Served) error {
	if f.fail != nil && want.Port != 0 {
		return f.fail
	}
	if f.now != had && f.now != want {
		return errors.New("that isn't what is published")
	}
	f.now = want
	return nil
}

func TestTailnetAddress(t *testing.T) {
	e, rt, media := testEnv(t)
	tn := &fakeTailnet{info: tailnet.Info{Name: "homeserver.example.ts.net"}, taken: 9000}
	e.Tailnet = tn
	var asked []string
	e.Healthy = func(_ context.Context, url string) error { asked = append(asked, url); return nil }
	e.Host.BindAddress = "192.0.2.10"
	ctx := t.Context()
	music := map[string]string{"music": filepath.Join(media, "music")}
	inst := navidrome(media)
	inst.Options.Tailnet, inst.Options.Local = 8443, true
	if err := e.Run(ctx, inst); err != nil {
		t.Fatal(err)
	}
	rec := func() Record { return Records(e.RecordsDir)[0] }
	if tn.now != (tailnet.Served{Port: 8443, Target: "http://127.0.0.1:4533"}) || rec().URL != "https://homeserver.example.ts.net:8443" {
		t.Fatalf("published %+v, record %+v", tn.now, rec())
	}
	if len(asked) == 0 || !strings.HasPrefix(asked[0], "http://127.0.0.1:4533/") {
		t.Errorf("a port for the server only was checked at %v", asked)
	}

	set := func(o catalogue.Options) error {
		o.Media = music
		return e.Run(ctx, Request{Job: "aaaa0002", Action: "configure", App: "navidrome", Options: o})
	}
	if err := set(catalogue.Options{Tailnet: 8443, Local: true}); err == nil || !strings.Contains(err.Error(), "already has") {
		t.Errorf("nothing changed: %v", err)
	}
	if err := set(catalogue.Options{Tailnet: 9000}); err == nil || err.Error() != "taken" {
		t.Errorf("a taken port: %v", err)
	}
	// Another port, open to the network again: Tailscale goes where it is.
	if err := set(catalogue.Options{Tailnet: 8444, Ports: map[string]int{"web": 4600}}); err != nil {
		t.Fatal(err)
	}
	want := tailnet.Served{Port: 8444, Target: "http://192.0.2.10:4600"}
	if tn.now != want {
		t.Errorf("published %+v", tn.now)
	}
	// An update keeps it.
	if err := e.Run(ctx, Request{Job: "aaaa0003", Action: "update", App: "navidrome", Tag: "0.65.0", Digest: newDigest}); err != nil || tn.now != want || rec().Options.Tailnet != 8444 {
		t.Errorf("after an update: %v, %+v, %+v", err, tn.now, rec())
	}
	// One that can't be published goes back to what it had.
	tn.fail = errors.New("no")
	if err := set(catalogue.Options{Tailnet: 8445}); err == nil || tn.now != want || rec().Options.Tailnet != 8444 || !slices.ContainsFunc(rt.last.Ports, func(p catalogue.PortMap) bool { return p.Host == 4600 }) {
		t.Errorf("failed: %v, %+v, runs %+v", err, tn.now, rt.last.Ports)
	}
	tn.fail = nil
	// Off while Tailscale can't say its name.
	tn.info = tailnet.Info{Problem: "isn't connected"}
	if e.tailnetName("navidrome") != "homeserver.example.ts.net" {
		t.Error("the name it had is forgotten")
	}
	if err := set(catalogue.Options{Tailnet: 8446}); err == nil || !strings.Contains(err.Error(), "isn't connected") {
		t.Errorf("without Tailscale: %v", err)
	}
	if err := e.Run(ctx, Request{Job: "aaaa0004", Action: "remove", App: "navidrome"}); err != nil || tn.now != (tailnet.Served{}) {
		t.Errorf("removed: %v, still %+v", err, tn.now)
	}
}

func TestInstallThatCantBePublishedStops(t *testing.T) {
	e, rt, media := testEnv(t)
	e.Tailnet = &fakeTailnet{info: tailnet.Info{Name: "homeserver.example.ts.net"}, fail: errors.New("no")}
	e.HealthTimeout = time.Second
	inst := navidrome(media)
	inst.Options.Tailnet = 8443
	if err := e.Run(t.Context(), inst); err == nil || rt.calls[len(rt.calls)-1] != "down navidrome" || len(Records(e.RecordsDir)) != 0 {
		t.Errorf("%v, %v", err, rt.calls)
	}
}
