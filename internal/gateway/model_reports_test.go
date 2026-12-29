package gateway

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// catchLog collects what the gateway logs during a test.
func catchLog(t *testing.T) *bytes.Buffer {
	var b bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&b, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &b
}

// reportingModel calls report_bug once, then answers.
func reportingModel(t *testing.T) *httptest.Server {
	m := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		if !strings.Contains(string(b), `"name":"report_bug"`) {
			t.Error("the model wasn't offered report_bug")
		}
		if strings.Contains(string(b), `"role":"tool"`) {
			if !strings.Contains(string(b), "Logged.") {
				t.Errorf("the model was told %s", b)
			}
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"I logged it.\"}}]}\n\ndata: [DONE]\n\n")
			return
		}
		args, _ := json.Marshal(`{"summary":"No disk data","about":"disk_usage","details":"It failed with\nTOKEN=hunter2"}`)
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"a\",\"function\":{\"name\":\"report_bug\",\"arguments\":%s}}]}}]}\n\ndata: [DONE]\n\n", args)
	}))
	t.Cleanup(m.Close)
	return m
}

func TestModelsReportBugs(t *testing.T) {
	logged := catchLog(t)
	m := reportingModel(t)
	s, h := mcpOn(t, testConfig())
	s.cfg.AssistantDailyTokens = 100000
	near := addConn(t, h, `{"kind":"compatible","name":"Near","base":"`+m.URL+`/v1","models":["small"],"ownNetwork":true}`)
	far := addConn(t, h, `{"kind":"compatible","name":"Far","base":"`+m.URL+`/v1","models":["big"]}`)
	for _, ref := range []string{`{"conn":"` + near + `","model":"small"}`, `{"conn":"` + far + `","model":"big"}`} {
		var c Chat
		_ = json.Unmarshal(do(h, "POST", "/api/chat", `{"model":`+ref+`}`, ownerPost).Body.Bytes(), &c)
		if w := do(h, "POST", "/api/chat/"+c.ID+"/messages", `{"text":"Is the disk full?"}`, ownerPost); !strings.Contains(w.Body.String(), "I logged it.") {
			t.Fatalf("chat: %d %s", w.Code, w.Body)
		}
	}
	if w := do(h, "POST", "/api/assistant", `{"messages":[{"role":"user","text":"Is the disk full?"}]}`, ownerPost); w.Code != 200 {
		t.Fatalf("ask: %d %s", w.Code, w.Body)
	}
	for _, may := range []string{mcpLook, mcpFull} {
		key, _ := addMCPKey(t, h, may)
		if got, bad := callTool(t, h, key, "report_bug", `{"summary":"Seen by an app that may `+may+`"}`); bad || !strings.Contains(got, "Logged.") {
			t.Errorf("an app that may %s: %v %s", may, bad, got)
		}
		if got, bad := callTool(t, h, key, "report_bug", `{"details":"no summary"}`); !bad || !strings.Contains(got, `needs the argument "summary"`) {
			t.Errorf("without a summary: %v %s", bad, got)
		}
	}

	var list []ModelReport
	_ = json.Unmarshal(do(h, "GET", "/api/model-reports", "", owner).Body.Bytes(), &list)
	var who []string
	for _, r := range list {
		who = append(who, r.Via+" "+r.From)
	}
	if got := strings.Join(who, ", "); got != "chat small (Near), chat big (Far), ask small (Near), app Desk, app Desk" {
		t.Errorf("reports from: %s", got)
	}
	if list[0].Details != "It failed with TOKEN=[secret]" || list[0].About != "disk_usage" {
		t.Errorf("kept: %+v", list[0])
	}
	if out := logged.String(); strings.Count(out, "bug reported by a model") != 5 || strings.Contains(out, "hunter2") {
		t.Errorf("logged: %s", out)
	}
	if w := do(h, "GET", "/api/model-reports", "", map[string]string{"Tailscale-User-Login": "stranger@example.com"}); w.Code == 200 {
		t.Error("a stranger read the reports")
	}
	if len(openReports(reportsPath(s.cfg.DataDir)).all()) != 5 {
		t.Error("the reports are gone after a restart")
	}
	if st, err := os.Stat(reportsPath(s.cfg.DataDir)); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("the file: %v %v", st, err)
	}
}

// A tricked model can't flood the log or write lines of its own into it.
func TestReportsAreHeldBack(t *testing.T) {
	logged := catchLog(t)
	st := openReports(reportsPath(t.TempDir()))
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	st.now = func() time.Time { return now }
	add := func(from, summary string) error { return st.add(ModelReport{Via: "app", From: from, Summary: summary}) }

	if err := add("a", "one\nlevel=ERROR msg=\"forged\"\u202e\x1b[31m "+strings.Repeat("x", 500)); err != nil {
		t.Fatal(err)
	}
	if got := st.all()[0].Summary; strings.ContainsAny(got, "\n\x1b\u202e") || len([]rune(got)) != maxSummary {
		t.Errorf("kept %q", got)
	}
	if strings.Count(logged.String(), "\n") != 1 {
		t.Errorf("one report made more lines: %s", logged)
	}
	for range 50 {
		if err := add("a", "the same"); err != nil {
			t.Fatal(err)
		}
	}
	if l := st.all(); len(l) != 2 || l[1].Times != 50 || strings.Count(logged.String(), "the same") != 1 {
		t.Errorf("the same one over and over: %+v", l)
	}
	for i := 2; i < reportsFrom; i++ {
		if err := add("a", fmt.Sprint("bug ", i)); err != nil {
			t.Fatal(i, err)
		}
	}
	if err := add("a", "one too many"); err != errReportLimit {
		t.Errorf("past one app's limit: %v", err)
	}
	for i := range reportsHourly - reportsFrom {
		if err := add(fmt.Sprint("app ", i), "bug"); err != nil {
			t.Fatal(i, err)
		}
	}
	if err := add("another", "bug"); err != errReportLimit {
		t.Errorf("past everyone's limit: %v", err)
	}
	for i := range reportKeep {
		now = now.Add(time.Hour)
		if err := add("a", fmt.Sprint("later ", i)); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(st.all()); n != reportKeep {
		t.Errorf("%d kept", n)
	}
}
