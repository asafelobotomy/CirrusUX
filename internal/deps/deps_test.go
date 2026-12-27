package deps

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	for _, c := range []struct {
		file, data string
		want       []Package
	}{
		{"go.mod", "module x\n\ngo 1.25\n\nrequire golang.org/x/text v0.3.0 // indirect\n\nrequire (\n\tgithub.com/a/b v1.2.3\n\tgithub.com/c/d v2.0.0+incompatible // indirect\n)\n\nreplace github.com/a/b => ../b\n",
			[]Package{{"Go", "github.com/a/b", "1.2.3"}, {"Go", "github.com/c/d", "2.0.0"}, {"Go", "golang.org/x/text", "0.3.0"}}},
		{"package-lock.json", `{"lockfileVersion":3,"packages":{"":{"version":"1.0.0"},"node_modules/lodash":{"version":"4.17.20"},"node_modules/a/node_modules/@b/c":{"version":"1.0.0"},"node_modules/local":{"link":true},"node_modules/tar":{"version":"https://example.com/x.tgz"}}}`,
			[]Package{{"npm", "@b/c", "1.0.0"}, {"npm", "lodash", "4.17.20"}}},
		{"package-lock.json", `{"lockfileVersion":1,"dependencies":{"a":{"version":"1.0.0","dependencies":{"b":{"version":"2.0.0"}}}}}`,
			[]Package{{"npm", "a", "1.0.0"}, {"npm", "b", "2.0.0"}}},
		{"requirements.txt", "# pinned\nDjango==3.2.1\nrequests[socks] == 2.25.0 ; python_version > '3'\nflask>=2\n-r other.txt\nzope.interface==5.0\n",
			[]Package{{"PyPI", "django", "3.2.1"}, {"PyPI", "requests", "2.25.0"}, {"PyPI", "zope-interface", "5.0"}}},
		{"Cargo.lock", "version = 3\n\n[[package]]\nname = \"mine\"\nversion = \"0.1.0\"\n\n[[package]]\nname = \"serde\"\nversion = \"1.0.100\"\nsource = \"registry+https://github.com/rust-lang/crates.io-index\"\n",
			[]Package{{"crates.io", "serde", "1.0.100"}}},
		{"package-lock.json", "not json", nil},
		{"README.md", "x==1", nil},
	} {
		if got := Parse(c.file, []byte(c.data)); !reflect.DeepEqual(got, c.want) && (len(got) > 0 || len(c.want) > 0) {
			t.Errorf("%s: %v, want %v", c.file, got, c.want)
		}
	}
}

func TestCheck(t *testing.T) {
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Queries []struct {
				Package struct{ Name, Ecosystem string }
				Version string
			}
		}
		json.NewDecoder(r.Body).Decode(&q)
		asked += len(q.Queries)
		type vuln struct {
			ID string `json:"id"`
		}
		res := make([]struct {
			Vulns []vuln `json:"vulns,omitempty"`
		}, len(q.Queries))
		for i, x := range q.Queries {
			if x.Package.Name == "lodash" && x.Package.Ecosystem == "npm" && x.Version == "4.17.20" {
				res[i].Vulns = []vuln{{"GHSA-35jh-r3h4-6jhm"}}
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"results": res})
	}))
	defer srv.Close()
	pkgs := make([]Package, 0, 600)
	for i := range 599 {
		pkgs = append(pkgs, Package{"npm", "p" + string(rune('a'+i%26)), "1.0.0"})
	}
	pkgs = append(pkgs, Package{"npm", "lodash", "4.17.20"})
	got, err := Check(context.Background(), srv.Client(), srv.URL, pkgs)
	if err != nil || asked != 600 || len(got) != 1 || got[0].Name != "lodash" || got[0].IDs[0] != "GHSA-35jh-r3h4-6jhm" {
		t.Fatalf("got %v, %v, asked %d", got, err, asked)
	}
	srv.Close()
	if _, err := Check(context.Background(), srv.Client(), srv.URL, pkgs); err == nil {
		t.Error("no error from a database that is down")
	}
}

// As npm writes it: the project and its packages list what they need, as text.
func TestNpmLockWithRanges(t *testing.T) {
	const lock = `{"name":"x","lockfileVersion":3,"packages":{
		"":{"name":"x","version":"1.0.0","dependencies":{"a":"^1.0.0"}},
		"node_modules/a":{"version":"1.2.0","dependencies":{"b":"~2.0.0"}},
		"node_modules/b":{"version":"2.0.1"}}}`
	want := []Package{{"npm", "a", "1.2.0"}, {"npm", "b", "2.0.1"}}
	if got := Parse("package-lock.json", []byte(lock)); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
