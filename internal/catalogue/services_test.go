package catalogue

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func immich(t *testing.T) App {
	t.Helper()
	b, err := os.ReadFile("../../docs/examples/immich.json")
	if err != nil {
		t.Fatal(err)
	}
	a, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestServicesRender(t *testing.T) {
	h := Host{AppsDir: "/srv/apps", TZ: "UTC", UID: 990, GID: 991, MediaRoots: []string{"/srv/media"}, Secrets: map[string]string{"db": strings.Repeat("s3cret", 6)}}
	p, err := Resolve(immich(t), Options{Media: map[string]string{"photos": "/srv/media/photos"}}, h)
	if err != nil {
		t.Fatal(err)
	}
	c := p.Compose()
	for _, want := range []string{
		"  database:\n", `container_name: "immich.database"`, "shm_size: 128m", `"/srv/apps/immich/database:/var/lib/postgresql/pgdata"`,
		"  immich:\n", "depends_on:\n      - database\n      - redis\n", `POSTGRES_PASSWORD: "s3crets3`, `DB_PASSWORD: "s3crets3`,
	} {
		if !strings.Contains(c, want) {
			t.Errorf("compose lacks %q:\n%s", want, c)
		}
	}
	if n := strings.Count(c, `io.cirrusux.app: "immich"`); n != 4 {
		t.Errorf("%d of 4 containers carry the app's label", n)
	}
	if strings.Count(c, "ports:") != 1 {
		t.Error("a service publishes a port")
	}

	units := map[string]string{}
	var names []string
	for _, u := range p.Units() {
		units[u.Name] = u.Text
		names = append(names, u.Name)
	}
	if names[0] != "cirrusux-immich.net.network" || names[len(names)-1] != "cirrusux-immich.container" || len(names) != 5 {
		t.Fatalf("units: %v", names)
	}
	if n := units[names[0]]; !strings.HasSuffix(n, "\nNetworkName=cirrusux-immich\nOptions=isolate=true\n") {
		t.Errorf("apps on other networks reach its database by address:\n%s", n)
	}
	db := units["cirrusux-immich.database.container"]
	for _, want := range []string{"PartOf=cirrusux-immich.service", "Network=cirrusux-immich.net.network", "PodmanArgs=--network-alias=database", "PodmanArgs=--shm-size=128m"} {
		if !strings.Contains(db, want) {
			t.Errorf("database unit lacks %q:\n%s", want, db)
		}
	}
	if strings.Contains(db, "[Install]") {
		t.Error("a service starts by itself at boot, without its app")
	}
	if m := units["cirrusux-immich.container"]; !strings.Contains(m, "Wants=cirrusux-immich.database.service\nAfter=cirrusux-immich.database.service") {
		t.Errorf("main unit doesn't start its database first:\n%s", m)
	}
}

// A dollar sign is an ordinary character in a value, though compose would
// fill it in, and so would systemd in the command line Quadlet writes.
func TestDollarInCompose(t *testing.T) {
	a := immich(t)
	a.Services[0].Env[4].Value = "a$HOME"
	p, err := Resolve(a, Options{Media: map[string]string{"photos": "/srv/media/p"}}, Host{AppsDir: "/a", MediaRoots: []string{"/srv/media"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Compose(), `"a$$HOME"`) || !strings.Contains(p.Quadlet(), "=a$$HOME\n") {
		t.Error("$ isn't kept as it is")
	}
}

func TestServicesChecked(t *testing.T) {
	good, _ := json.Marshal(immich(t))
	for name, edit := range map[string]func(a *App, s *Service){
		"the app's id":     func(_ *App, s *Service) { s.Name = "immich" },
		"name twice":       func(_ *App, s *Service) { s.Name = "redis" },
		"dot in a name":    func(_ *App, s *Service) { s.Name = "a.b" },
		"latest":           func(_ *App, s *Service) { s.Tag = "latest" },
		"no digest":        func(_ *App, s *Service) { s.Digest = "" },
		"media":            func(_ *App, s *Service) { s.Volumes[0].Kind = KindMedia },
		"volume twice":     func(_ *App, s *Service) { s.Volumes[0].Name = "photos" },
		"path up":          func(_ *App, s *Service) { s.Volumes[0].Path = "/a/../etc" },
		"line break":       func(_ *App, s *Service) { s.Env[1].Value = "a\nprivileged: true" },
		"choices":          func(_ *App, s *Service) { s.Env[1] = Env{Name: "A", Choices: []string{"b"}, Default: "b"} },
		"placeholder":      func(_ *App, s *Service) { s.Env[1].Value = "{{home}}" },
		"command newline":  func(_ *App, s *Service) { s.Command = []string{"a\nb"} },
		"command variable": func(_ *App, s *Service) { s.Command = []string{"$HOME"} },
		"shm":              func(_ *App, s *Service) { s.ShmMB = 1 << 20 },
	} {
		var a App
		json.Unmarshal(good, &a)
		edit(&a, &a.Services[0])
		if a.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for _, bad := range []string{`"privileged":true`, `"ports":[]`, `"devices":[]`} {
		b := strings.Replace(string(good), `"services":[{`, `"services":[{`+bad+`,`, 1)
		if _, err := Parse([]byte(b)); err == nil {
			t.Errorf("a service with %s: accepted", bad)
		}
	}
}
