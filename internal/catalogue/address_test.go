package catalogue

import (
	"strings"
	"testing"
)

func TestAddressChoices(t *testing.T) {
	a, err := Parse([]byte(strings.Replace(everyField, `"env":[`, `"env":[{"name":"PUBLIC_URL","value":"{{url:web}}"},`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	main := a.MainPort()
	h := host
	h.TailnetName = "homeserver.example.ts.net"
	media := map[string]string{"media": "/srv/media/films"}
	urlOf := func(p Plan) string {
		for _, e := range p.Env {
			if e[0] == "PUBLIC_URL" {
				return e[1]
			}
		}
		return "none"
	}
	p, err := Resolve(a, Options{Media: media}, h)
	if err != nil || urlOf(p) != "" {
		t.Errorf("not published: %v, %q", err, urlOf(p))
	}
	p, err = Resolve(a, Options{Media: media, Tailnet: 8443, Local: true}, h)
	if err != nil || urlOf(p) != "https://homeserver.example.ts.net:8443" {
		t.Fatalf("published: %v, %q", err, urlOf(p))
	}
	for _, pm := range p.Ports {
		if (pm.Bind == "127.0.0.1") != (pm.Name == main.Name) {
			t.Errorf("port %s is on %q", pm.Name, pm.Bind)
		}
	}
	for _, text := range []string{p.Compose(), p.Quadlet()} {
		if !strings.Contains(text, "127.0.0.1:"+strings.TrimPrefix(p.Ports[0].publish(), "127.0.0.1:")) {
			t.Error("the file opens the port to the network")
		}
	}
	for _, port := range []int{443, 70000, main.Host} {
		if _, err := Resolve(a, Options{Media: media, Tailnet: port}, h); err == nil {
			t.Errorf("HTTPS port %d accepted", port)
		}
	}
	old := strings.Replace(strings.Replace(everyField, `"env":[`, `"env":[{"name":"PUBLIC_URL","value":"{{url:web}}"},`, 1), `"minVersion":"0.17.0","stopSeconds":60`, `"minVersion":"0.16.0"`, 1)
	if _, err := Parse([]byte(old)); err == nil || !strings.Contains(err.Error(), "0.17.0") {
		t.Errorf("without minVersion: %v", err)
	}
	if _, err := Parse([]byte(strings.Replace(everyField, `"env":[`, `"env":[{"name":"PUBLIC_URL","value":"{{url:nothing}}"},`, 1))); err == nil {
		t.Error("the address of a port it doesn't have")
	}
}
