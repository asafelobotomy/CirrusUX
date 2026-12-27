package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fakeModel is an OpenAI-style server that streams "Hello there." and
// keeps what it was sent.
type fakeModel struct {
	*httptest.Server
	mu     sync.Mutex
	bodies []string
	auth   []string
}

func newFakeModel(t *testing.T) *fakeModel {
	f := &fakeModel{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.bodies, f.auth = append(f.bodies, string(b)), append(f.auth, r.Header.Get("Authorization"))
		f.mu.Unlock()
		switch r.URL.Path {
		case "/v1/models":
			io.WriteString(w, `{"data":[{"id":"small"},{"id":"big"}]}`)
		case "/v1/chat/completions":
			if r.Header.Get("Authorization") == "Bearer wrong" {
				http.Error(w, "no", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Hello \"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"there.\"}}]}\n\n")
			fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":30,\"completion_tokens\":5}}\n\ndata: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeModel) sent() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.bodies, "\n")
}

// addConn adds a connection through the API and returns its id.
func addConn(t *testing.T, h http.Handler, body string) string {
	t.Helper()
	w := do(h, "POST", "/api/models", body, ownerPost)
	if w.Code != http.StatusCreated {
		t.Fatalf("add a connection: %d %s", w.Code, w.Body)
	}
	var c connView
	_ = json.Unmarshal(w.Body.Bytes(), &c)
	return c.ID
}

func TestModelConnections(t *testing.T) {
	f := newFakeModel(t)
	s, h := newTestServer(t)
	if s.hasModel() || s.assistantLevel() != "off" {
		t.Fatal("a model before any was set up")
	}
	// Only an owner sets models up.
	if w := do(h, "GET", "/api/models", "", map[string]string{"Tailscale-User-Login": "stranger@example.com"}); w.Code == http.StatusOK {
		t.Errorf("a stranger read the models: %d", w.Code)
	}
	for name, body := range map[string]string{
		"no kind":            `{"base":"http://127.0.0.1:1/v1"}`,
		"plain http outside": `{"kind":"compatible","base":"http://models.example.com/v1"}`,
		"hosted without key": `{"kind":"openai"}`,
		"hosted over http":   `{"kind":"openai","base":"http://127.0.0.1:1/v1","key":"sk-test-0123456789"}`,
		"a login in it":      `{"kind":"compatible","base":"https://u:p@models.example.com/v1"}`,
		"a bad model name":   `{"kind":"ollama","models":["a b"]}`,
	} {
		if w := do(h, "POST", "/api/models", body, ownerPost); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}

	key := "sk-test-0123456789abcd"
	id := addConn(t, h, `{"kind":"compatible","name":"Lab","base":"`+f.URL+`/v1","key":"`+key+`","models":["small"],"ownNetwork":true}`)
	if s.assistantLevel() != "summaries" {
		t.Errorf("the first model starts at %s, want summaries", s.assistantLevel())
	}
	w := do(h, "GET", "/api/models", "", owner)
	if strings.Contains(w.Body.String(), key) || !strings.Contains(w.Body.String(), `"keyHint":"abcd"`) || !strings.Contains(w.Body.String(), `"local":true`) {
		t.Errorf("the list: %s", w.Body)
	}
	if st, err := os.Stat(filepath.Join(s.cfg.DataDir, "models.json")); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("models.json: %v %v", st, err)
	}
	// An empty key keeps the one there is, but not for another address.
	if w := do(h, "PUT", "/api/models/"+id, `{"kind":"compatible","name":"Lab","base":"`+f.URL+`/v1","models":["small","big"],"ownNetwork":true}`, ownerPost); w.Code != http.StatusOK {
		t.Fatalf("change: %d %s", w.Code, w.Body)
	}
	if c := s.models.read().Conns[0]; c.Key != key || len(c.Models) != 2 {
		t.Errorf("after the change: %+v", c)
	}
	_ = do(h, "PUT", "/api/models/"+id, `{"kind":"compatible","name":"Lab","base":"https://elsewhere.example.com/v1","models":["small"]}`, ownerPost)
	if c := s.models.read().Conns[0]; c.Key != "" || c.Local() {
		t.Errorf("the key went to a new address, or it still counts as local: %+v", c)
	}
	_ = do(h, "PUT", "/api/models/"+id, `{"kind":"compatible","name":"Lab","base":"`+f.URL+`/v1","key":"`+key+`","models":["small","big"],"ownNetwork":true}`, ownerPost)

	// Trying it lists its models and asks one a question, with the saved key.
	w = do(h, "POST", "/api/models/test", `{"id":"`+id+`","kind":"compatible","base":"`+f.URL+`/v1","model":"small","ownNetwork":true}`, ownerPost)
	var res testResult
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	if !res.Listed || len(res.Models) != 2 || !res.Answered || res.Tools || res.Error != "" {
		t.Errorf("test: %s", w.Body)
	}
	w = do(h, "POST", "/api/models/test", `{"kind":"compatible","base":"`+f.URL+`/v1","key":"wrong","model":"small"}`, ownerPost)
	if !strings.Contains(w.Body.String(), "refused the key") || strings.Contains(w.Body.String(), `"error":"no`) {
		t.Errorf("a refused key: %s", w.Body)
	}

	if w := do(h, "PUT", "/api/models/default", `{"conn":"`+id+`","model":"big"}`, ownerPost); w.Code != http.StatusNoContent {
		t.Errorf("default: %d %s", w.Code, w.Body)
	}
	if d, _ := s.defaultModel(); d.Model != "big" {
		t.Errorf("default is %+v", d)
	}
	if w := do(h, "DELETE", "/api/models/"+id, "", ownerPost); w.Code != http.StatusNoContent || s.hasModel() {
		t.Errorf("remove: %d", w.Code)
	}
}

// The model in gateway.env still works and can't be changed in the panel.
func TestModelFromFile(t *testing.T) {
	cfg := testConfig()
	cfg.Assistant = AssistantConfig{Provider: "xai", Name: "Grok", Key: "xai-0123456789abcdefghij", Model: "grok", Base: "https://api.x.ai/v1"}
	s, h := newTestServerWith(t, cfg)
	if d, ok := s.defaultModel(); !ok || d.Conn != envConn || s.assistantLevel() != "logs" {
		t.Errorf("default %+v, level %s", d, s.assistantLevel())
	}
	w := do(h, "GET", "/api/models", "", owner)
	if !strings.Contains(w.Body.String(), `"fromFile":true`) || strings.Contains(w.Body.String(), "xai-0123") {
		t.Errorf("list: %s", w.Body)
	}
	for _, m := range []string{"PUT", "DELETE"} {
		if w := do(h, m, "/api/models/env", `{"kind":"xai","key":"xai-0123456789abcdefghij"}`, ownerPost); w.Code != http.StatusConflict {
			t.Errorf("%s the one from the file: %d", m, w.Code)
		}
	}
}

func TestPrivateAddress(t *testing.T) {
	for addr, want := range map[string]bool{
		"http://127.0.0.1:11434/v1": true, "http://192.168.1.20:1234/v1": true, "http://100.101.102.103:11434/v1": true,
		"http://desktop:11434/v1": true, "https://desktop.tail1234.ts.net/v1": true, "http://[::1]:8080/v1": true,
		"https://api.openai.com/v1": false, "http://8.8.8.8/v1": false, "https://ollama.com/v1": false, "": false,
	} {
		if privateAddress(addr) != want {
			t.Errorf("%s: private %v, want %v", addr, !want, want)
		}
	}
}

// events splits a recorded event stream into "name data" lines.
func events(body string) []string {
	var out []string
	for _, block := range strings.Split(strings.TrimSpace(body), "\n\n") {
		name, data, _ := strings.Cut(block, "\n")
		out = append(out, strings.TrimPrefix(name, "event: ")+" "+strings.TrimPrefix(data, "data: "))
	}
	return out
}

func TestChat(t *testing.T) {
	f := newFakeModel(t)
	s, h := newTestServer(t)
	s.cfg.AssistantDailyTokens = 100000
	_ = s.store.SaveSnapshot(awakeSnap())
	if w := do(h, "POST", "/api/chat", `{}`, ownerPost); w.Code != http.StatusCreated {
		t.Fatalf("a conversation with no model: %d", w.Code)
	}
	hosted := addConn(t, h, `{"kind":"compatible","name":"Far","base":"`+f.URL+`/v1","models":["small"]}`)
	local := addConn(t, h, `{"kind":"compatible","name":"Near","base":"`+f.URL+`/v1","models":["small"],"ownNetwork":true}`)

	w := do(h, "POST", "/api/chat", `{"model":{"conn":"`+hosted+`","model":"small"}}`, ownerPost)
	var c Chat
	_ = json.Unmarshal(w.Body.Bytes(), &c)
	if w.Code != http.StatusCreated || c.ID == "" {
		t.Fatalf("new: %d %s", w.Code, w.Body)
	}
	w = do(h, "POST", "/api/chat/"+c.ID+"/messages", `{"text":"Why is /srv/media on 192.0.2.7 full? api_key=hunter2"}`, ownerPost)
	ev := events(w.Body.String())
	if w.Header().Get("Content-Type") != "text/event-stream" || len(ev) != 4 || !strings.HasPrefix(ev[0], "start ") || ev[1] != `text {"type":"text","text":"Hello "}` || !strings.HasPrefix(ev[3], "done ") {
		t.Fatalf("events: %q", ev)
	}
	// What was typed goes as typed but for the secret; the system prompt,
	// which names the server, is masked for a model that isn't local.
	sent := f.sent()
	if !strings.Contains(sent, "Why is /srv/media on 192.0.2.7 full?") || strings.Contains(sent, "hunter2") {
		t.Errorf("sent: %s", sent)
	}
	if s.store.AssistantUsage(0) != 35 {
		t.Errorf("a hosted model used %d of the budget, want 35", s.store.AssistantUsage(0))
	}
	got, _ := s.chats.get("owner@example.com", c.ID)
	if len(got.Messages) != 2 || got.Messages[1].Text != "Hello there." || got.Title != "Why is /srv/media on 192.0.2.7 full? api_key=hunter2" || got.Messages[1].Tokens != 35 {
		t.Errorf("saved: %+v", got)
	}

	// A local model has no budget, and the answer is asked for again from
	// the first message.
	if w := do(h, "PATCH", "/api/chat/"+c.ID, `{"title":"Disk","model":{"conn":"`+local+`","model":"small"}}`, ownerPost); w.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", w.Code, w.Body)
	}
	s.cfg.AssistantDailyTokens = 1
	w = do(h, "POST", "/api/chat/"+c.ID+"/messages", `{"text":"Again","from":0}`, ownerPost)
	got, _ = s.chats.get("owner@example.com", c.ID)
	if w.Code != http.StatusOK || len(got.Messages) != 2 || got.Messages[0].Text != "Again" || !got.Messages[1].Local || got.Title != "Disk" || s.store.AssistantUsage(0) != 35 {
		t.Errorf("again: %d %+v, budget %d", w.Code, got, s.store.AssistantUsage(0))
	}
	_ = do(h, "PATCH", "/api/chat/"+c.ID, `{"model":{"conn":"`+hosted+`","model":"small"}}`, ownerPost)
	if w := do(h, "POST", "/api/chat/"+c.ID+"/messages", `{"text":"More"}`, ownerPost); w.Code != http.StatusTooManyRequests {
		t.Errorf("over budget: %d", w.Code)
	}
	for name, body := range map[string]string{"empty": `{"text":"  "}`, "from an answer": `{"text":"x","from":1}`, "from nowhere": `{"text":"x","from":9}`} {
		if w := do(h, "POST", "/api/chat/"+c.ID+"/messages", body, ownerPost); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", name, w.Code)
		}
	}

	// Conversations are a person's own.
	if _, err := s.chats.get("someone@example.com", c.ID); err == nil {
		t.Error("another person read the conversation")
	}
	if w := do(h, "GET", "/api/chat/..%2f..%2fmodels", "", owner); w.Code != http.StatusNotFound {
		t.Errorf("a path as an id: %d", w.Code)
	}
	w = do(h, "GET", "/api/chat", "", owner)
	if !strings.Contains(w.Body.String(), `"title":"Disk"`) || !strings.Contains(w.Body.String(), `"from":"Near"`) {
		t.Errorf("list: %s", w.Body)
	}
	if w := do(h, "DELETE", "/api/chat", "", ownerPost); w.Code != http.StatusNoContent || len(s.chats.list("owner@example.com")) != 0 {
		t.Errorf("delete all: %d", w.Code)
	}
}

// A model that fails says why in the conversation, without the API's words.
func TestChatModelFails(t *testing.T) {
	f := newFakeModel(t)
	s, h := newTestServer(t)
	s.cfg.AssistantDailyTokens = 100000
	id := addConn(t, h, `{"kind":"compatible","name":"Far","base":"`+f.URL+`/v1","key":"wrong","models":["small"]}`)
	w := do(h, "POST", "/api/chat", `{"model":{"conn":"`+id+`","model":"small"}}`, ownerPost)
	var c Chat
	_ = json.Unmarshal(w.Body.Bytes(), &c)
	w = do(h, "POST", "/api/chat/"+c.ID+"/messages", `{"text":"hi"}`, ownerPost)
	got, _ := s.chats.get("owner@example.com", c.ID)
	if len(got.Messages) != 2 || !got.Messages[1].Error || got.Messages[1].Text != "Far could not answer: it refused the key." {
		t.Errorf("saved: %+v\n%s", got.Messages, w.Body)
	}
}

func TestTitleFrom(t *testing.T) {
	if got := titleFrom("  What's\nusing   space? "); got != "What's using space?" {
		t.Errorf("%q", got)
	}
	long := titleFrom(strings.Repeat("word ", 40))
	if len([]rune(long)) > 61 || !strings.HasSuffix(long, "…") {
		t.Errorf("%q", long)
	}
}

// Stopping an answer keeps what was written so far.
func TestChatStopped(t *testing.T) {
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Half an\"}}]}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer model.Close()
	s, h := newTestServer(t)
	id := addConn(t, h, `{"kind":"compatible","name":"Near","base":"`+model.URL+`/v1","models":["m"],"ownNetwork":true}`)
	w := do(h, "POST", "/api/chat", `{"model":{"conn":"`+id+`","model":"m"}}`, ownerPost)
	var c Chat
	_ = json.Unmarshal(w.Body.Bytes(), &c)

	ctx, stop := context.WithCancel(context.Background())
	r := httptest.NewRequest("POST", "/api/chat/"+c.ID+"/messages", strings.NewReader(`{"text":"go on"}`)).WithContext(ctx)
	for k, v := range ownerPost {
		r.Header.Set(k, v)
	}
	done := make(chan struct{})
	page := &watched{ResponseRecorder: httptest.NewRecorder(), want: "Half an", seen: make(chan struct{})}
	go func() {
		h.ServeHTTP(page, r)
		close(done)
	}()
	<-page.seen // the page has the first words; now the person presses Stop
	stop()
	<-done
	got, _ := s.chats.get("owner@example.com", c.ID)
	if len(got.Messages) != 2 || got.Messages[1].Text != "Half an" || !got.Messages[1].Stopped {
		t.Errorf("saved: %+v", got.Messages)
	}
	// It can be written in again afterwards.
	if !s.chats.begin("owner@example.com", c.ID) {
		t.Error("the conversation is still marked as being answered")
	}
}

// TestChatFreeWhenDone: by the time the page hears the answer is done, the
// conversation takes the next message.
func TestChatFreeWhenDone(t *testing.T) {
	f := newFakeModel(t)
	s, h := newTestServer(t)
	id := addConn(t, h, `{"kind":"compatible","name":"Near","base":"`+f.URL+`/v1","models":["small"],"ownNetwork":true}`)
	w := do(h, "POST", "/api/chat", `{"model":{"conn":"`+id+`","model":"small"}}`, ownerPost)
	var c Chat
	_ = json.Unmarshal(w.Body.Bytes(), &c)
	r := httptest.NewRequest("POST", "/api/chat/"+c.ID+"/messages", strings.NewReader(`{"text":"hi"}`))
	for k, v := range ownerPost {
		r.Header.Set(k, v)
	}
	heard, free := false, false
	h.ServeHTTP(&onWrite{httptest.NewRecorder(), func(b []byte) {
		if !heard && strings.Contains(string(b), `"messages"`) {
			heard, free = true, s.chats.begin("owner@example.com", c.ID)
		}
	}}, r)
	if !heard || !free {
		t.Errorf("done heard: %v, free by then: %v", heard, free)
	}
	// The end of that answer must not clear the next one's mark.
	if s.chats.begin("owner@example.com", c.ID) {
		t.Error("the next answer lost its mark")
	}
}

// onWrite is a response that shows what is written to it.
type onWrite struct {
	*httptest.ResponseRecorder
	do func([]byte)
}

func (w *onWrite) Write(b []byte) (int, error) {
	w.do(b)
	return w.ResponseRecorder.Write(b)
}

// watched is a response that says when some words have been written to it.
type watched struct {
	*httptest.ResponseRecorder
	want string
	seen chan struct{}
	once sync.Once
}

func (w *watched) Write(b []byte) (int, error) {
	if strings.Contains(string(b), w.want) {
		w.once.Do(func() { close(w.seen) })
	}
	return w.ResponseRecorder.Write(b)
}
