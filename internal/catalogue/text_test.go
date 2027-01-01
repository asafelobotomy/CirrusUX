package catalogue

import (
	"encoding/json"
	"strings"
	"testing"
)

const everyField = `{"id":"demo","name":"Demo","description":"d","group":"Apps","icon":"Package","notes":"n",
"website":"https://example.org","color":"#aabbcc","image":"docker.io/acme/demo","tag":"1.2.3",
"digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000",
"ports":[{"name":"web","container":80,"host":8000,"protocol":"tcp"}],
"volumes":[{"name":"data","path":"/data","kind":"data"},{"name":"media","path":"/media","kind":"media","label":"Films"}],
"devices":[{"path":"/dev/dri","why":"Video","hostGroups":["render"],"optional":true}],
"login":{"user":"admin","secret":"web"},"env":[{"name":"P","value":"{{secret:web}}"},{"name":"A","value":"x"},{"name":"B","choices":["one","two"],"default":"one","label":"Pick"}],
"check":{"port":"web","path":"/health"},"needsHTTPS":true,"files":[{"volume":"data","path":"conf/app.ini","lines":["[main]","zone={{tz}}"]}],"minVersion":"0.17.0","stopSeconds":60,"network":"media",
	"services":[{"name":"db","image":"docker.io/library/db","tag":"1.0.0","digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000",
		"command":["serve"],"env":[{"name":"A","value":"b"}],"volumes":[{"name":"db","path":"/var/db","kind":"data","label":"Database"}]}]}`

// inject returns one copy of v per string in it, each with that string
// changed by f, and the path to it.
func inject(v any, f func(string) string) map[string]any {
	out := map[string]any{}
	var walk func(node any, path string, set func(any))
	walk = func(node any, path string, set func(any)) {
		switch n := node.(type) {
		case string:
			set(f(n))
			b, _ := json.Marshal(v)
			var copyOf any
			_ = json.Unmarshal(b, &copyOf)
			out[path] = copyOf
			set(n)
		case map[string]any:
			for k, c := range n {
				walk(c, path+"."+k, func(x any) { n[k] = x })
			}
		case []any:
			for i, c := range n {
				walk(c, path+"[]", func(x any) { n[i] = x })
			}
		}
	}
	walk(v, "", func(any) {})
	return out
}

// No string of a definition may bring a line of its own into the compose
// file or the unit: a line break anywhere is refused, and so is a ':' in a
// path, which would start a mount's options.
func TestNoFieldCanAddALine(t *testing.T) {
	if _, err := Parse([]byte(everyField)); err != nil {
		t.Fatalf("the full definition is refused: %v", err)
	}
	for _, bad := range []string{"\nPodmanArgs=--privileged", "\r\nx", "\x00", "\u2028x", "\u0085x"} {
		var v any
		_ = json.Unmarshal([]byte(everyField), &v)
		cases := inject(v, func(s string) string { return s + bad })
		if len(cases) < 25 {
			t.Fatalf("only %d strings found", len(cases))
		}
		for path, c := range cases {
			b, _ := json.Marshal(c)
			if _, err := Parse(b); err == nil {
				t.Errorf("%s + %q: accepted", path, bad)
			}
		}
	}
	for name, edit := range map[string][2]string{
		"mount options":  {`"path":"/media"`, `"path":"/media:rw,z"`},
		"space in path":  {`"path":"/data"`, `"path":"/da ta"`},
		"device pair":    {`"path":"/dev/dri"`, `"path":"/dev/dri:/dev/sda"`},
		"device prefix":  {`"path":"/dev/dri"`, `"path":"/dev/drive"`},
		"device serial":  {`"path":"/dev/dri"`, `"path":"/dev/ttyUSBx"`},
		"check with gap": {`"path":"/health"`, `"path":"/health x"`},
	} {
		if !strings.Contains(everyField, edit[0]) {
			t.Fatalf("%s: test edit doesn't apply", name)
		}
		if _, err := Parse([]byte(strings.Replace(everyField, edit[0], edit[1], 1))); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The renderers don't rely on Validate alone: text that reached them
// another way still can't start a line.
func TestRenderersKeepToOneLine(t *testing.T) {
	a, err := Parse([]byte(everyField))
	if err != nil {
		t.Fatal(err)
	}
	a.Name = "Demo\n[Service]\nExecStartPre=/bin/true"
	a.Env[1].Choices = []string{"one\nPodmanArgs=--privileged"}
	a.Env[1].Default = a.Env[1].Choices[0]
	a.Services[0].Command = []string{"x\nExecStartPre=/bin/true"}
	a.Services[0].Env[0].Value = "x\nPodmanArgs=--privileged"
	p, err := Resolve(a, Options{Media: map[string]string{"media": "/srv/media/films"}}, host)
	if err != nil {
		t.Fatal(err)
	}
	for name, out := range map[string]string{"unit": p.Quadlet(), "compose": p.Compose()} {
		services := 0
		for _, line := range strings.Split(out, "\n") {
			l := strings.TrimSpace(line)
			if strings.HasPrefix(l, "PodmanArgs") && !strings.HasPrefix(l, "PodmanArgs=--network-alias=") && l != "PodmanArgs=--stop-timeout=60" || strings.HasPrefix(l, "ExecStartPre") && l != mediaCheck(p.Mounts) {
				t.Errorf("%s: a definition added the line %q", name, l)
			}
			if l == "[Service]" {
				services++
			}
		}
		if name == "unit" && services != len(a.Services)+1 {
			t.Errorf("unit has %d [Service] sections", services)
		}
	}
}
