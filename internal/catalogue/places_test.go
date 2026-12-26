package catalogue

import (
	"reflect"
	"strings"
	"testing"
)

const downloader = `{"id":"demo","name":"Demo","description":"d","group":"Apps","image":"docker.io/acme/demo","tag":"1.2.3",
"digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000",
"ports":[{"name":"web","container":8080,"host":8090,"same":true},{"name":"ssh","container":22,"host":2222,"protocol":"tcp"}],
"volumes":[{"name":"config","path":"/config","kind":"config"},{"name":"files","path":"/files","kind":"data"},
{"name":"thumbs","path":"/cache","kind":"cache"},{"name":"music","path":"/music","kind":"media"},{"name":"data","path":"/data","kind":"media"}],
"env":[{"name":"WEBUI_PORT","value":"{{port:web}}"},{"name":"SSH_PORT","value":"{{port:ssh}}"}],
"network":"media","minVersion":"0.16.0"}`

var twoDisks = Host{AppsDir: "/srv/apps", MediaRoots: []string{"/mnt/pool", "/srv/media"}, Places: []string{"/mnt/big/apps"}, TZ: "UTC", UID: 990, GID: 990}

func parsed(t *testing.T, def string) App {
	t.Helper()
	a, err := Parse([]byte(def))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// A port that is the same inside follows the owner's choice, and so does an
// address made with {{port:name}}.
func TestPortsInside(t *testing.T) {
	media := map[string]string{"music": "/mnt/pool/Music", "data": "/mnt/pool"}
	p, err := Resolve(parsed(t, downloader), Options{Media: media, Ports: map[string]int{"web": 9000, "ssh": 2200}}, twoDisks)
	if err != nil {
		t.Fatal(err)
	}
	for name, file := range map[string]string{"compose": p.Compose(), "unit": p.Quadlet()} {
		for _, want := range []string{"9000:9000", "2200:22", "WEBUI_PORT", "9000", "SSH_PORT", "cirrusux.media"} {
			if !strings.Contains(file, want) {
				t.Errorf("%s has no %q:\n%s", name, want, file)
			}
		}
		if strings.Contains(file, "8080") || strings.Contains(file, "{{") {
			t.Errorf("%s keeps the old port or a placeholder:\n%s", name, file)
		}
	}
	if !strings.Contains(p.Quadlet(), "HostName=demo") || !strings.Contains(p.Compose(), "hostname:") {
		t.Error("it doesn't know itself by the name others use")
	}
}

func TestNetworkChecked(t *testing.T) {
	for name, edit := range map[string][2]string{
		"no minVersion":      {`,"minVersion":"0.16.0"`, ``},
		"an older one":       {`"minVersion":"0.16.0"`, `"minVersion":"0.15.0"`},
		"a name with a dot":  {`"network":"media"`, `"network":"me.dia"`},
		"a port it lacks":    {`{{port:web}}`, `{{port:nope}}`},
		"unknown word":       {`{{port:web}}`, `{{ports:web}}`},
		"no name of a port":  {`{{port:web}}`, `{{port:}}`},
		"port without a use": {`"network":"media","minVersion":"0.16.0"`, `"group2":""`},
	} {
		if !strings.Contains(downloader, edit[0]) {
			t.Fatalf("%s: the edit doesn't apply", name)
		}
		if _, err := Parse([]byte(strings.Replace(downloader, edit[0], edit[1], 1))); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Data and cache go to the place chosen; settings never leave AppsDir, and
// nothing but a place root named is taken.
func TestPlaces(t *testing.T) {
	a := parsed(t, downloader)
	media := map[string]string{"music": "/mnt/pool/Music", "data": "/mnt/pool"}
	p, err := Resolve(a, Options{Media: media, Places: map[string]string{"files": "/mnt/big/apps", "thumbs": "/srv/apps"}}, twoDisks)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, m := range p.Mounts {
		got[m.Container] = m.Host
	}
	want := map[string]string{"/config": "/srv/apps/demo/config", "/files": "/mnt/big/apps/demo/files", "/cache": "/srv/apps/demo/thumbs", "/music": "/mnt/pool/Music", "/data": "/mnt/pool"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("mounts = %v", got)
	}
	if !strings.Contains(p.Quadlet(), "RequiresMountsFor=") || !strings.Contains(p.Quadlet(), "/mnt/big/apps/demo/files") {
		t.Errorf("the unit doesn't wait for its disks:\n%s", p.Quadlet())
	}
	for name, places := range map[string]map[string]string{
		"settings":       {"config": "/mnt/big/apps"},
		"media":          {"music": "/mnt/big/apps"},
		"not a volume":   {"nope": "/mnt/big/apps"},
		"not a place":    {"files": "/etc"},
		"inside a place": {"files": "/mnt/big/apps/x"},
		"a way around":   {"files": "/mnt/big/apps/../../etc"},
	} {
		if _, err := Resolve(a, Options{Media: media, Places: places}, twoDisks); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDefaults(t *testing.T) {
	a := parsed(t, downloader)
	have := []string{"Films", "Music", "My Pictures"}
	o := Defaults{}.Fill(a, Options{}, twoDisks, have)
	if want := (Options{Media: map[string]string{"music": "/mnt/pool/Music", "data": "/mnt/pool"}}); !reflect.DeepEqual(o, want) {
		t.Errorf("suggested: %+v", o)
	}
	d := Defaults{Folders: map[string]string{"music": "/srv/media/songs"}, Data: "/mnt/big/apps", Cache: "/srv/apps"}
	o = d.Fill(a, Options{Media: map[string]string{"data": "/srv/media/dl"}}, twoDisks, have)
	if want := (Options{Media: map[string]string{"music": "/srv/media/songs", "data": "/srv/media/dl"}, Places: map[string]string{"files": "/mnt/big/apps"}}); !reflect.DeepEqual(o, want) {
		t.Errorf("filled: %+v", o)
	}
	if _, err := Resolve(a, o, twoDisks); err != nil {
		t.Errorf("what the defaults fill in is refused: %v", err)
	}
	if o := (Defaults{Data: "/mnt/big/apps"}).Fill(a, Options{Places: map[string]string{"files": "/srv/apps"}}, twoDisks, nil); o.Places["files"] != "/srv/apps" {
		t.Errorf("the choice made at the install lost: %v", o.Places)
	}

	// The server changed since: a folder or a place that's gone is left out.
	now := twoDisks
	now.MediaRoots, now.Places = []string{"/mnt/pool"}, nil
	if o := d.Fill(a, Options{}, now, nil); o.Media["music"] != "/mnt/pool/music" || o.Places != nil {
		t.Errorf("after a change of host.env: %+v", o)
	}
	if o := (Defaults{}).Fill(a, Options{}, Host{AppsDir: "/srv/apps"}, nil); o.Media != nil {
		t.Errorf("no media folders: %+v", o)
	}
}

func TestDefaultsChecked(t *testing.T) {
	if err := (Defaults{Folders: map[string]string{"music": "/mnt/pool", "sync": "/srv/media/a/b"}, Data: "/mnt/big/apps", Cache: "/srv/apps"}).Check(twoDisks); err != nil {
		t.Error(err)
	}
	for name, d := range map[string]Defaults{
		"unknown kind":     {Folders: map[string]string{"games": "/mnt/pool/games"}},
		"outside":          {Folders: map[string]string{"music": "/etc"}},
		"beside a root":    {Folders: map[string]string{"music": "/mnt/pool2"}},
		"a way out":        {Folders: map[string]string{"music": "/mnt/pool/../../etc"}},
		"with a space":     {Folders: map[string]string{"music": "/mnt/pool/My Music"}},
		"data in no place": {Data: "/mnt/other"},
		"cache in media":   {Cache: "/mnt/pool"},
	} {
		if d.Check(twoDisks) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
