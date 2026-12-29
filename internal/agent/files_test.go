package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// The gateway answers before it has all of a file when the browser went
// away. The helper mustn't be left behind, still trying to write.
func TestAStoppedDownloadEndsTheHelper(t *testing.T) {
	helper, _ := fileHelper(t, `echo 100000000000; exec cat /dev/zero`)
	gateway := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }
	ended := make(chan struct{})
	go func() {
		transferAgent(t, helper, gateway).transferFile(t.Context(), command{ID: fileJob, Action: "files_get", Args: map[string]string{"file": "/srv/a"}})
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(20 * time.Second):
		t.Fatal("the transfer goes on")
	}
}

func TestPartsAndThumbnails(t *testing.T) {
	var got []byte
	var whole, said string
	gateway := func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/done") {
			said = r.PostFormValue("error")
			return
		}
		got, _ = io.ReadAll(r.Body)
		whole = r.Header.Get(files.WholeHeader)
		w.WriteHeader(http.StatusNoContent)
	}
	helper, dir := fileHelper(t, `printf '3 10\n456'`)
	transferAgent(t, helper, gateway).transferFile(t.Context(), command{ID: fileJob, Action: "files_part", Args: map[string]string{"file": "/srv/a", "from": "4", "length": "3"}})
	q, err := files.ParseRequest([]byte(read(t, dir+"/request")), fileJob)
	if err != nil || q.Op != files.OpPart || q.From != 4 || q.Length != 3 {
		t.Errorf("%+v %v", q, err)
	}
	if string(got) != "456" || whole != "10" || said != "" {
		t.Errorf("part: %q of %s, %q", got, whole, said)
	}

	pic := filepath.Join(t.TempDir(), "a.png")
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 900, 600))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pic, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	helper, _ = fileHelper(t, fmt.Sprintf("echo %d %d; cat %s", b.Len(), b.Len(), pic))
	transferAgent(t, helper, gateway).transferFile(t.Context(), command{ID: fileJob, Action: "files_thumb", Args: map[string]string{"file": "/srv/a.png"}})
	if m, kind, err := image.DecodeConfig(bytes.NewReader(got)); err != nil || kind != "jpeg" || m.Width != 360 || m.Height != 240 {
		t.Errorf("thumbnail: %+v %s %v", m, kind, err)
	}

	got = nil
	helper, _ = fileHelper(t, `printf '5 5\nhello'`)
	transferAgent(t, helper, gateway).transferFile(t.Context(), command{ID: fileJob, Action: "files_thumb", Args: map[string]string{"file": "/srv/a.png"}})
	if got != nil || said == "" {
		t.Errorf("a thumbnail of text: %q %q", got, said)
	}
}

func TestCopies(t *testing.T) {
	var got, said string
	var size int64
	gateway := func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/done") {
			said = "done:" + r.PostFormValue("error")
			return
		}
		b, _ := io.ReadAll(r.Body)
		got, size = string(b), r.ContentLength
		w.WriteHeader(http.StatusNoContent)
	}
	c := command{ID: fileJob, Action: "files_copy", Args: map[string]string{"file": "/srv/a", "to": "/srv/b", "move": "1"}}
	helper, dir := fileHelper(t, `echo '{"done":1}'; echo '{"done":2,"ended":true}'`)
	transferAgent(t, helper, gateway).transferFile(t.Context(), c)
	if got != "{\"done\":1}\n{\"done\":2,\"ended\":true}\n" || size != -1 || said != "done:" {
		t.Errorf("%q (%d) %q", got, size, said)
	}
	q, err := files.ParseRequest([]byte(read(t, dir+"/request")), fileJob)
	if err != nil || q.Op != files.OpCopy || q.Path != "/srv/a" || q.To != "/srv/b" || !q.Move {
		t.Errorf("%+v %v", q, err)
	}
	helper, _ = fileHelper(t, `echo '{"done":1}'; echo "cirrusux-helper: files-get: /srv/b is locked." >&2; exit 1`)
	transferAgent(t, helper, gateway).transferFile(t.Context(), c)
	if said != "done:/srv/b is locked." {
		t.Errorf("a refusal reads %q", said)
	}
}

// What the helper refuses is shown as its own sentence, on every page.
func TestHelperSaid(t *testing.T) {
	exit := errors.New("exit status 1")
	for _, c := range []struct{ stderr, sub, want string }{
		{"cirrusux-helper: files-do: /srv/backups isn't there\n", "files-do", "/srv/backups isn't there"},
		{"a warning\ncirrusux-helper: account-lock: debian is the only admin\n", "account-lock", "debian is the only admin"},
		{"cirrusux-helper: unknown subcommand \"x\"\n", "x", `unknown subcommand "x"`},
		{"sudo: a password is required\n", "files-do", "exit status 1 sudo: a password is required"},
		{"", "files-do", "exit status 1"},
	} {
		if got := helperSaid(exit, c.stderr, c.sub).Error(); got != c.want {
			t.Errorf("%q reads %q, want %q", c.stderr, got, c.want)
		}
	}
	col := &Collector{Helper: []string{"/bin/sh", "-c", `echo "cirrusux-helper: files-do: there is already something called x. Nothing was changed" >&2; exit 1`}}
	var out any
	if err := col.helper(t.Context(), "files-do", &out); err == nil || err.Error() != "there is already something called x. Nothing was changed" {
		t.Errorf("the helper's refusal reads %v", err)
	}
}
