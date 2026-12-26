package agent

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/files"
)

const fileJob = "0123456789abcdef"

// fileHelper is a stand-in for the root helper: it keeps its request and
// its input, and prints out.
func fileHelper(t *testing.T, out string) (helper []string, dir string) {
	t.Helper()
	dir = t.TempDir()
	old := requestsDir
	requestsDir = filepath.Join(dir, "requests")
	t.Cleanup(func() { requestsDir = old })
	p := filepath.Join(dir, "helper")
	script := "#!/bin/sh\necho \"$*\" >>" + dir + "/calls\ncat " + requestsDir + "/$2.json >" + dir + "/request 2>/dev/null\n" + out + "\n"
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return []string{p}, dir
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestFilePathsStayOffTheCommandLine(t *testing.T) {
	helper, dir := fileHelper(t, `echo '{"output":["ok"]}'`)
	a := New(Config{Token: "t"}, &Collector{Helper: helper})
	res := a.run(context.Background(), command{ID: fileJob, Action: "files_move", Args: map[string]string{"file": "/srv/a b;rm", "to": "/srv/c", "by": "alice"}})
	if !res.OK {
		t.Fatal(res.Error)
	}
	if got := read(t, dir+"/calls"); got != "files-do "+fileJob+"\n" {
		t.Errorf("the helper was run as %q", got)
	}
	q, err := files.ParseRequest([]byte(read(t, dir+"/request")), fileJob)
	if err != nil || q.Op != files.OpMove || q.Path != "/srv/a b;rm" || q.To != "/srv/c" || q.By != "alice" {
		t.Errorf("%+v %v", q, err)
	}
	if left, _ := os.ReadDir(requestsDir); len(left) != 0 {
		t.Errorf("the request stayed: %v", left)
	}
	if res := a.run(context.Background(), command{ID: "../x", Action: "files_list"}); res.OK {
		t.Error("a bad job was accepted")
	}
}

func transferAgent(t *testing.T, helper []string, h http.HandlerFunc) *Agent {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return New(Config{Token: "t", GatewayURL: srv.URL + "/agent/snapshot"}, &Collector{Helper: helper})
}

func TestFileTransfers(t *testing.T) {
	var got, said string
	var size int64
	gateway := func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/done"):
			said = "done:" + r.PostFormValue("error")
		case r.Method == http.MethodPost:
			b, _ := io.ReadAll(r.Body)
			got, size = string(b), r.ContentLength
			w.WriteHeader(http.StatusNoContent)
		default:
			io.WriteString(w, "from the browser")
		}
	}
	helper, _ := fileHelper(t, `printf '5\nhello'`)
	transferAgent(t, helper, gateway).transferFile(t.Context(), command{ID: fileJob, Action: "files_get", Args: map[string]string{"file": "/srv/a"}})
	if got != "hello" || size != 5 || said != "done:" {
		t.Errorf("download: %q (%d) %q", got, size, said)
	}

	helper, _ = fileHelper(t, `echo "cirrusux-helper: files-get: /srv/a is locked." >&2; exit 1`)
	transferAgent(t, helper, gateway).transferFile(t.Context(), command{ID: fileJob, Action: "files_get", Args: map[string]string{"file": "/srv/a"}})
	if said != "done:/srv/a is locked." {
		t.Errorf("a refusal reads %q", said)
	}

	helper, dir := fileHelper(t, `cat >"$(dirname "$0")/in"; echo '{"output":[]}'`)
	transferAgent(t, helper, gateway).transferFile(t.Context(), command{ID: fileJob, Action: "files_put", Args: map[string]string{"file": "/srv/a", "size": "16"}})
	if in := read(t, dir+"/in"); in != "from the browser" || said != "done:" {
		t.Errorf("upload: %q %q", in, said)
	}
}
