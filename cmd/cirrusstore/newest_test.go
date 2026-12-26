package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/registry"
)

func TestNewest(t *testing.T) {
	const digest = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/tags/list"):
			fmt.Fprint(w, `{"tags":["1.2.0","1.3.1","2.0.0","2.1.0","3.0.0-rc1","latest"]}`)
		case strings.HasSuffix(r.URL.Path, "/manifests/2.1.0"), strings.HasSuffix(r.URL.Path, "/manifests/1.3.1"):
			w.Header().Set("Docker-Content-Digest", digest)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	c := &registry.Client{Base: func(string) string { return ts.URL }}
	path := filepath.Join(t.TempDir(), "app.json")
	def := "{\n  \"id\": \"app\",\n  \"image\": \"docker.io/some/app\",\n  \"tag\": \"1.2.0\",\n  \"digest\": \"sha256:old\"\n}\n"
	os.WriteFile(path, []byte(def), 0o644)

	line, err := newestOf(c, path, false, false)
	if err != nil || line != "1.2.0 -> 1.3.1 -> 2.1.0 "+digest {
		t.Fatalf("%q %v", line, err)
	}
	if b, _ := os.ReadFile(path); string(b) != def {
		t.Error("it wrote without -write")
	}
	if line, _ = newestOf(c, path, false, true); !strings.HasPrefix(line, "1.2.0 -> 1.3.1 sha256") {
		t.Errorf("-next: %q", line)
	}
	if _, err = newestOf(c, path, true, false); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(strings.Replace(def, "1.2.0", "2.1.0", 1), "sha256:old", digest, 1)
	if b, _ := os.ReadFile(path); string(b) != want {
		t.Errorf("written:\n%s", b)
	}
	if line, _ = newestOf(c, path, true, false); line != "2.1.0 is the newest" {
		t.Errorf("again: %q", line)
	}
}
