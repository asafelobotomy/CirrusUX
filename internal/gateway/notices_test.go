package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"cirrusux/internal/build"
)

func TestNotices(t *testing.T) {
	p := newPushRepo(t)
	var mu sync.Mutex
	var got []string
	there := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, r.Header.Get("Title")+"|"+string(body))
		mu.Unlock()
	}))
	defer there.Close()
	posted := func() []string { mu.Lock(); defer mu.Unlock(); return append([]string{}, got...) }

	for _, bad := range []string{`{"url":"ftp://x/y","format":"ntfy"}`, `{"url":"https://me:pw@x/y","format":"ntfy"}`, `{"url":"https://x/y","format":"mail"}`} {
		if w := do(p.h, "PUT", "/api/git/notices/address", bad, actor); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "CG-531") {
			t.Errorf("%s: %d %s", bad, w.Code, w.Body)
		}
	}
	if w := do(p.h, "POST", "/api/git/notices/test", "", actor); w.Code != http.StatusBadRequest {
		t.Errorf("a test with no address: %d", w.Code)
	}
	w := do(p.h, "PUT", "/api/git/notices/address", `{"url":"`+there.URL+`/secret-topic","format":"ntfy"}`, actor)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "secret-topic") || !strings.Contains(w.Body.String(), `"host":"127.0.0.1`) {
		t.Fatalf("address: %d %s", w.Code, w.Body)
	}
	if w := do(p.h, "POST", "/api/git/notices/test", "", actor); w.Code != http.StatusOK || len(posted()) != 1 || !strings.HasPrefix(posted()[0], "A test from CirrusUX|") {
		t.Fatalf("test: %d %s %v", w.Code, w.Body, posted())
	}

	// A build that fails is told once; one that passes or is cancelled, never.
	p.setBuildSettings("yes", "no")
	p.push("main", map[string]string{build.File: testPipeline})
	waitFor(t, "the build", func() bool { return len(p.builds()) == 1 })
	id := p.builds()[0].ID
	p.s.noticeBuilds()
	now := time.Now()
	if _, err := p.s.builds.update(id, func(b *BuildRun) error {
		b.State, b.Error, b.Finished = build.Failed, "step test: exit 1", &now
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p.s.noticeBuilds()
	p.s.noticeBuilds()
	waitFor(t, "the post", func() bool { return len(posted()) == 2 })
	if posted()[1] != "A build of notes failed on main|step test: exit 1" {
		t.Errorf("posted %q", posted()[1])
	}
	var v NoticesView
	getJSON(t, p.h, "/api/git/notices", &v)
	if len(v.List) != 1 || v.Unread != 1 || v.List[0].Kind != NoticeBuild || v.List[0].Link != "#/git/notes/build/"+id || v.SendError != "" {
		t.Fatalf("%+v", v)
	}
	do(p.h, "POST", "/api/git/notices/read", "", actor)
	getJSON(t, p.h, "/api/git/notices", &v)
	if v.Unread != 0 || len(v.List) != 1 {
		t.Errorf("after reading: %+v", v)
	}

	// An address that stops answering is said on the page, and the notice is kept.
	there.Close()
	p.s.notice(NoticeHealth, "notes", "The health check of notes found damage", "missing blob", repoLink("notes", "settings"))
	waitFor(t, "the error", func() bool { getJSON(t, p.h, "/api/git/notices", &v); return v.SendError != "" })
	if len(v.List) != 2 || !strings.Contains(v.SendError, "CG-532") {
		t.Errorf("%+v", v)
	}
	if w := do(p.h, "DELETE", "/api/git/notices/address", "", actor); w.Code != http.StatusOK || strings.Contains(w.Body.String(), `"host"`) {
		t.Errorf("delete: %d %s", w.Code, w.Body)
	}
}
