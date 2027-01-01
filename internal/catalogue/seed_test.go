package catalogue

import (
	"errors"
	"strings"
	"testing"
)

const seedOf = `"files":[{"volume":"data","path":"conf/app.ini","lines":["[main]","zone={{tz}}"]}]`

func TestStartingFiles(t *testing.T) {
	a, err := Parse([]byte(strings.Replace(everyField, `"zone={{tz}}"`, `"zone={{tz}} port={{port:web}}","names = demo, {{hosts}}"`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if !a.WantsHosts() {
		t.Error("it names the server")
	}
	h := host
	h.Names = []string{"HomeServer", "homeserver", "bad name\n", "homeserver.example.ts.net"}
	p, err := Resolve(a, Options{Media: map[string]string{"media": "/srv/media/films"}}, h)
	if err != nil {
		t.Fatal(err)
	}
	want := SeedFile{Dir: "/srv/cirrusux/apps/demo/data", Path: "conf/app.ini",
		Text: "[main]\nzone=Europe/London port=8000\nnames = demo, homeserver, homeserver.example.ts.net\n"}
	if len(p.Files) != 1 || p.Files[0] != want {
		t.Errorf("files = %+v", p.Files)
	}
	if s := p.Starting(); !strings.Contains(s, "/srv/cirrusux/apps/demo/data/conf/app.ini") || !strings.Contains(s, "[main]") {
		t.Errorf("shown as %q", s)
	}
	if strings.Contains(p.Compose()+p.Quadlet(), "[main]") {
		t.Error("a starting file got into what runs")
	}
}

func TestStartingFilesRefused(t *testing.T) {
	for name, files := range map[string]string{
		"media volume":   `"files":[{"volume":"media","path":"a","lines":["x"]}]`,
		"no such volume": `"files":[{"volume":"nope","path":"a","lines":["x"]}]`,
		"a service's":    `"files":[{"volume":"db","path":"a","lines":["x"]}]`,
		"way out":        `"files":[{"volume":"data","path":"../a","lines":["x"]}]`,
		"way out inside": `"files":[{"volume":"data","path":"a/../../b","lines":["x"]}]`,
		"just up":        `"files":[{"volume":"data","path":"..","lines":["x"]}]`,
		"absolute":       `"files":[{"volume":"data","path":"/etc/passwd","lines":["x"]}]`,
		"space":          `"files":[{"volume":"data","path":"a b","lines":["x"]}]`,
		"twice":          `"files":[{"volume":"data","path":"a","lines":["x"]},{"volume":"data","path":"a","lines":["y"]}]`,
		"empty":          `"files":[{"volume":"data","path":"a","lines":[]}]`,
		"a secret":       `"files":[{"volume":"data","path":"a","lines":["{{secret:db}}"]}]`,
		"short random":   `"files":[{"volume":"data","path":"a","lines":["{{random:8}}"]}]`,
		"long random":    `"files":[{"volume":"data","path":"a","lines":["{{random:129}}"]}]`,
		"unknown place":  `"files":[{"volume":"data","path":"a","lines":["{{nope}}"]}]`,
	} {
		text := strings.Replace(everyField, seedOf, files, 1)
		if text == everyField {
			t.Fatal("the test edit doesn't apply")
		}
		if _, err := Parse([]byte(text)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// The server's names are for files: a variable has no use for a list.
	if _, err := Parse([]byte(strings.Replace(everyField, `"value":"x"`, `"value":"{{hosts}}"`, 1))); err == nil {
		t.Error("{{hosts}} in a variable: accepted")
	}
}

// A random value is made only as the file is written: the plan and the
// preview don't have it.
func TestRandomInFiles(t *testing.T) {
	a, err := Parse([]byte(strings.Replace(everyField, seedOf, `"files":[{"volume":"data","path":"a","lines":["z={{tz}} k=qbt_{{random:28}}{{tz}}"]}]`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	f := a.seeds(Options{}, Host{}, map[string]string{"tz": "UTC"})[0]
	if got := (Plan{Files: []SeedFile{f}}).Starting(); !strings.Contains(got, "z=UTC k=qbt_"+MaskedSecret+"UTC") {
		t.Error(got)
	}
	got, err := f.Fill(func(n int) (string, error) { return strings.Repeat("x", n), nil })
	if err != nil || got != "z=UTC k=qbt_"+strings.Repeat("x", 28)+"UTC\n" {
		t.Errorf("%q %v", got, err)
	}
	if _, err := f.Fill(func(int) (string, error) { return "", errors.New("no") }); err == nil {
		t.Error("an error is lost")
	}
}
