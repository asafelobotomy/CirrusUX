package gateway

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"cirrusux/internal/files"
	"cirrusux/internal/helperapi"
)

func TestByteRange(t *testing.T) {
	for h, want := range map[string][3]int64{
		"bytes=0-": {0, 0, 1}, "bytes=5-9": {5, 5, 1}, "bytes=7-7": {7, 1, 1}, "bytes=-500": {-500, 0, 1},
		"": {}, "bytes=": {}, "bytes=-": {}, "bytes=-0": {}, "bytes=9-5": {}, "bytes=0-1,5-6": {}, "items=0-1": {}, "bytes=a-b": {}, "bytes=--5": {},
		"bytes=99999999999999999999-": {},
	} {
		from, length, ok := byteRange(h)
		if ok != (want[2] == 1) || ok && (from != want[0] || length != want[1]) {
			t.Errorf("%q: %d %d %v", h, from, length, ok)
		}
	}
}

// The page and the gateway must agree on what can be shown.
func TestViewTypesMatchThePage(t *testing.T) {
	src, err := os.ReadFile("../../web/src/lib/files/media.ts")
	if err != nil {
		t.Fatal(err)
	}
	for kind, prefix := range map[string]string{"picture": "image/", "video": "video/", "audio": "audio/"} {
		m := regexp.MustCompile(kind + `: '([^']+)'`).FindSubmatch(src)
		if m == nil {
			t.Fatalf("no list for %s", kind)
		}
		page := strings.Fields(string(m[1]))
		for ext, typ := range viewTypes {
			if strings.HasPrefix(typ, prefix) != slices.Contains(page, ext) {
				t.Errorf("%s: %s here, page's %s list: %v", ext, typ, kind, page)
			}
		}
		for _, ext := range page {
			if viewTypes[ext] == "" {
				t.Errorf("the page shows %s, the gateway doesn't", ext)
			}
		}
	}
}

// viewed asks the panel for something, answers as the agent would with body
// (a part of whole), and returns what the browser gets.
func viewed(t *testing.T, srv *httptest.Server, path, rng, body string, whole int) (*http.Response, string, command) {
	t.Helper()
	type reply struct {
		r    *http.Response
		body string
	}
	got := make(chan reply, 1)
	go func() {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		for k, v := range actor {
			req.Header.Set(k, v)
		}
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Error(err)
			got <- reply{&http.Response{}, ""}
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		got <- reply{resp, string(b)}
	}()
	c := agentSide(t, srv)
	req, _ := http.NewRequest("POST", srv.URL+"/agent/files/"+c.ID, bytes.NewReader([]byte(body)))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(files.WholeHeader, strconv.Itoa(whole))
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	x := <-got
	return x.r, x.body, c
}

func TestViewInParts(t *testing.T) {
	s, srv := filesServer(t, helperapi.ModFiles)
	r, body, c := viewed(t, srv, "/api/files/view?path=/srv/media/a.mp4", "bytes=100-", "part", 1000)
	if c.Action != "files_part" || c.Args["from"] != "100" || c.Args["length"] != strconv.Itoa(videoPart) || c.Args["file"] != "/srv/media/a.mp4" {
		t.Errorf("asked for %+v", c)
	}
	if r.StatusCode != http.StatusPartialContent || body != "part" || r.Header.Get("Content-Range") != "bytes 100-103/1000" || r.Header.Get("Content-Type") != "video/mp4" {
		t.Errorf("%d %q %v", r.StatusCode, body, r.Header)
	}
	if !strings.Contains(r.Header.Get("Content-Security-Policy"), "sandbox") || r.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("a file could act as a page: %v", r.Header)
	}
	if r, _, _ := viewed(t, srv, "/api/files/view?path=/srv/media/a.mp4", "bytes=-4", "tail", 1000); r.Header.Get("Content-Range") != "bytes 996-999/1000" {
		t.Errorf("the end: %v", r.Header)
	}
	if r, _, _ := viewed(t, srv, "/api/files/view?path=/srv/media/a.mp4", "bytes=2000-", "", 1000); r.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		t.Errorf("past the end: %d", r.StatusCode)
	}
	if r, body, c := viewed(t, srv, "/api/files/view?path=/srv/media/b.JPG", "", "photo", 5); r.StatusCode != http.StatusOK || body != "photo" || c.Args["length"] != "" {
		t.Errorf("a whole one: %d %q %+v", r.StatusCode, body, c)
	}
	var said []string
	for _, e := range s.store.RecentAudit(10) {
		said = append(said, e.What)
	}
	if want := []string{"Viewed /srv/media/b.JPG", "Viewed /srv/media/a.mp4"}; !slices.Equal(said, want) {
		t.Errorf("in Activity: %q", said)
	}
	for _, p := range []string{"/srv/media/a.html", "/srv/media/a.js", "/srv/media/a", "/srv/media/.jpg/x"} {
		if code, _ := panelDo(t, srv, "GET", "/api/files/view?path="+p, nil); code != http.StatusUnsupportedMediaType {
			t.Errorf("%s: %d", p, code)
		}
	}
}

func TestThumbnailsAndSizes(t *testing.T) {
	s, srv := filesServer(t, helperapi.ModFiles)
	pic := "\xff\xd8\xff\xe0 a picture"
	r, body, c := viewed(t, srv, "/api/files/thumb?path=/srv/media/a.jpg&v=1", "", pic, len(pic))
	if c.Action != "files_thumb" || r.StatusCode != http.StatusOK || body != pic || r.Header.Get("Content-Type") != "image/jpeg" || !strings.HasPrefix(r.Header.Get("Cache-Control"), "private, max-age=") {
		t.Errorf("%+v %d %v", c, r.StatusCode, r.Header)
	}
	if r, _, _ := viewed(t, srv, "/api/files/thumb?path=/srv/media/b.jpg", "", "<html>", 6); r.StatusCode != http.StatusBadGateway {
		t.Errorf("not a picture: %d", r.StatusCode)
	}
	viewed(t, srv, "/api/files/view?path=/srv/media/c.webp&for=thumb", "", "x", 1)
	if a := s.store.RecentAudit(5); len(a) != 1 || a[0].What != "Showed thumbnails of /srv/media" {
		t.Errorf("in Activity: %+v", a)
	}
	sizes := `{"path":"/srv/media","total":{"size":1,"files":1},"folders":{}}`
	if r, body, c := viewed(t, srv, "/api/files/sizes?path=/srv/media", "", sizes, len(sizes)); c.Action != "files_sizes" || r.StatusCode != http.StatusOK || strings.TrimSpace(body) != sizes {
		t.Errorf("%+v %d %q", c, r.StatusCode, body)
	}
	if r, _, _ := viewed(t, srv, "/api/files/sizes?path=/srv/media", "", "{", 1); r.StatusCode != http.StatusBadGateway {
		t.Errorf("broken sizes: %d", r.StatusCode)
	}
}
