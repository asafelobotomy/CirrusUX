package tailnet

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// fake is a tailscale that keeps a serve config for homeserver.
type fake struct {
	proxies map[string]string // port → target
	extra   string            // more of the config, as JSON fields
	status  string
	calls   []string
	broken  bool // takes "serve" but does nothing
}

func (f *fake) run(_ context.Context, a ...string) ([]byte, error) {
	line := strings.Join(a, " ")
	switch {
	case a[0] == "status":
		return []byte(f.status), nil
	case line == "serve status --json":
		var tcp, web []string
		for p, t := range f.proxies {
			tcp = append(tcp, fmt.Sprintf(`"%s":{"HTTPS":true}`, p))
			web = append(web, fmt.Sprintf(`"homeserver.example.ts.net:%s":{"Handlers":{"/":{"Proxy":"%s"}}}`, p, t))
		}
		return []byte(`{"TCP":{` + strings.Join(tcp, ",") + `},"Web":{` + strings.Join(web, ",") + `}` + f.extra + `}`), nil
	}
	f.calls = append(f.calls, line)
	if f.broken {
		return nil, nil
	}
	if a[len(a)-1] == "off" {
		delete(f.proxies, strings.TrimPrefix(a[1], "--https="))
	} else {
		f.proxies[strings.TrimPrefix(a[3], "--https=")] = a[4]
	}
	return nil, nil
}

func TestChange(t *testing.T) {
	app, moved := Served{8443, "http://127.0.0.1:8086"}, Served{8444, "http://127.0.0.1:8087"}
	on := func(s Served) string { return fmt.Sprintf("serve --bg --yes --https=%d %s", s.Port, s.Target) }
	for name, c := range map[string]struct {
		has       map[string]string
		had, want Served
		calls     string
		fails     bool
	}{
		"on":                    {map[string]string{"443": "unix:/x"}, Served{}, app, on(app), false},
		"nothing to do":         {nil, app, app, "", false},
		"off":                   {map[string]string{"8443": app.Target}, app, Served{}, "serve --https=8443 off", false},
		"off, already gone":     {map[string]string{}, app, Served{}, "", false},
		"off, now another's":    {map[string]string{"8443": "http://127.0.0.1:1"}, app, Served{}, "", false},
		"another port":          {map[string]string{"8443": app.Target}, app, moved, "serve --https=8443 off," + on(moved), false},
		"same port, new target": {map[string]string{"8443": app.Target}, app, Served{8443, moved.Target}, on(Served{8443, moved.Target}), false},
		"taken":                 {map[string]string{"8443": "http://127.0.0.1:1"}, Served{}, app, "", true},
		"moved to one taken":    {map[string]string{"8443": app.Target, "8444": "http://127.0.0.1:1"}, app, moved, "", true},
	} {
		f := &fake{proxies: c.has}
		err := Client{f.run}.Change(t.Context(), c.had, c.want)
		if (err != nil) != c.fails || strings.Join(f.calls, ",") != c.calls {
			t.Errorf("%s: %v, ran %q", name, err, f.calls)
		}
	}
	f := &fake{proxies: map[string]string{}, broken: true}
	if err := (Client{f.run}).Change(t.Context(), Served{}, app); err == nil {
		t.Error("nothing was published, and nobody said so")
	}
	gone := Client{func(context.Context, ...string) ([]byte, error) {
		return nil, &exec.Error{Name: "tailscale", Err: exec.ErrNotFound}
	}}
	if err := gone.Change(t.Context(), app, Served{}); err != nil {
		t.Errorf("Tailscale was removed: %v", err)
	}
	if err := gone.Change(t.Context(), Served{}, app); err == nil {
		t.Error("published without Tailscale")
	}
}

func TestFree(t *testing.T) {
	for extra, free := range map[string]bool{
		"":                                      true,
		`,"AllowFunnel":{"h.ts.net:8443":true}`: false,
		`,"AllowFunnel":{"h.ts.net:443":true}`:  true,
		`,"Foreground":{"s1":{"TCP":{"8443":{"HTTPS":true}}}}`: false,
	} {
		f := &fake{extra: extra}
		if err := (Client{f.run}).Free(t.Context(), 8443); (err == nil) != free {
			t.Errorf("%s: %v", extra, err)
		}
	}
}

func TestInfo(t *testing.T) {
	for status, want := range map[string]Info{
		`{"BackendState":"Running","CertDomains":["homeserver.example.ts.net"],"Self":{"DNSName":"homeserver.example.ts.net."}}`: {Name: "homeserver.example.ts.net"},
		`{"BackendState":"Running","CertDomains":null,"Self":{"DNSName":"homeserver.example.ts.net."}}`:                          {Name: "homeserver.example.ts.net", Problem: "certificates"},
		`{"BackendState":"Running","Self":{"DNSName":""}}`:                                                                       {Problem: "MagicDNS"},
		`{"BackendState":"Stopped"}`: {Problem: "isn't connected"},
		`not json`:                   {Problem: "isn't connected"},
	} {
		f := &fake{status: status}
		got := Client{f.run}.Info(t.Context())
		if got.Name != want.Name || (want.Problem == "") != (got.Problem == "") || !strings.Contains(got.Problem, want.Problem) {
			t.Errorf("%s: %+v", status, got)
		}
	}
	if got := (Info{Name: "a.ts.net"}).URL(8443); got != "https://a.ts.net:8443" {
		t.Error(got)
	}
}
