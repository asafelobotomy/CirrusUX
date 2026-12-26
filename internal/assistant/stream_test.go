package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// sseLines writes OpenAI-style stream pieces.
func sseLines(w http.ResponseWriter, pieces ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, p := range pieces {
		fmt.Fprintf(w, "data: %s\n\n", p)
		w.(http.Flusher).Flush()
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}

// A streamed answer with a tool call that arrives in pieces: the pieces
// are put back together, the tool runs, and the text reaches emit in order.
func TestStreamToolLoop(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		if len(bodies) == 1 {
			sseLines(w,
				`{"choices":[{"delta":{"reasoning_content":"let me look"}}]}`,
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"disk_","arguments":"{\"a\""}}]}}]}`,
				`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"usage","arguments":":1}"}}]}}]}`,
				`{"choices":[],"usage":{"prompt_tokens":40,"completion_tokens":4}}`)
			return
		}
		sseLines(w, `{"choices":[{"delta":{"content":"554 GB "}}]}`, `{"choices":[{"delta":{"content":"free."}}]}`,
			`{"choices":[],"usage":{"prompt_tokens":60,"completion_tokens":6}}`)
	}))
	defer srv.Close()

	var gotArgs string
	tools := []Tool{{Name: "disk_usage", Description: "disk", Run: func(a json.RawMessage) (any, error) {
		gotArgs = string(a)
		return map[string]string{"mount": "/mnt/media", "host": "192.0.2.23"}, nil
	}}}
	var events []string
	c := &Client{Base: srv.URL, Model: "m", Key: "k", PlainUser: true}
	reply, err := c.Stream(context.Background(), "system", []Turn{{Role: "user", Text: "how full is /mnt/media? token=hunter2"}}, tools,
		func(e Event) { events = append(events, e.Type+":"+e.Text+e.Tool) })
	if err != nil {
		t.Fatal(err)
	}
	if reply.Text != "554 GB free." || gotArgs != `{"a":1}` || reply.TokensIn != 100 || reply.TokensOut != 10 {
		t.Errorf("reply %+v, args %q", reply, gotArgs)
	}
	if got := strings.Join(events, "|"); got != "thinking:let me look|tool:disk_usage|text:554 GB |text:free." {
		t.Errorf("events: %s", got)
	}
	all := strings.Join(bodies, "\n")
	// The person's own path goes as typed, their secret doesn't; the
	// tool's path and address are masked for a hosted model.
	if !strings.Contains(bodies[0], "how full is /mnt/media?") || strings.Contains(all, "hunter2") || strings.Contains(all, "192.0.2.23") || strings.Contains(bodies[1], `"mount\":\"/mnt/media`) {
		t.Errorf("masking is wrong:\n%s", all)
	}
	if strings.Contains(all, "temperature") {
		t.Error("a temperature was sent: some hosted models refuse it")
	}
}

// A model on the owner's network sees server data as it is, but for secrets.
func TestStreamLocalKeepsAddresses(t *testing.T) {
	var second string
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if n++; n == 1 {
			sseLines(w, `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","function":{"name":"t","arguments":"{}"}}]}}]}`)
			return
		}
		second = string(b)
		sseLines(w, `{"choices":[{"delta":{"content":"ok"}}]}`)
	}))
	defer srv.Close()
	tools := []Tool{{Name: "t", Description: "t", Run: func(json.RawMessage) (any, error) {
		return map[string]string{"addr": "192.0.2.23", "env": "DB_PASSWORD=hunter2"}, nil
	}}}
	c := &Client{Base: srv.URL, Model: "m", Local: true}
	if _, err := c.Stream(context.Background(), "s", []Turn{{Role: "user", Text: "hi"}}, tools, func(Event) {}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(second, "192.0.2.23") || strings.Contains(second, "hunter2") {
		t.Errorf("local masking is wrong: %s", second)
	}
}

// A model that refuses tools still answers, without them.
func TestStreamWithoutTools(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), `"tools"`) {
			http.Error(w, `{"error":"does not support tools"}`, http.StatusBadRequest)
			return
		}
		sseLines(w, `{"choices":[{"delta":{"content":"Hello."}}]}`)
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL, Model: "m"}
	reply, err := c.Stream(context.Background(), "s", []Turn{{Role: "user", Text: "hi"}}, []Tool{{Name: "t", Description: "t"}}, func(Event) {})
	if err != nil || reply.Text != "Hello." || !reply.NoTools {
		t.Errorf("reply %+v, err %v", reply, err)
	}
}

// A model that goes quiet is given up on, and what it wrote is kept.
func TestStreamSilence(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Half\"}}]}\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL, Model: "m", FirstWait: time.Second, Idle: 50 * time.Millisecond}
	reply, err := c.Stream(context.Background(), "s", []Turn{{Role: "user", Text: "hi"}}, nil, func(Event) {})
	if !errors.Is(err, ErrSilent) || reply.Text != "Half" {
		t.Errorf("reply %+v, err %v", reply, err)
	}
}

func TestModelsAndPull(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			io.WriteString(w, `{"data":[{"id":"b"},{"id":"models/a"}]}`)
		case "/api/tags":
			io.WriteString(w, `{"models":[{"name":"qwen3:4b","size":2500000000}]}`)
		case "/api/pull":
			io.WriteString(w, `{"status":"pulling manifest"}`+"\n"+`{"status":"pulling abc","total":10,"completed":4}`+"\n"+`{"status":"success"}`+"\n")
		case "/redirect/models":
			http.Redirect(w, r, "/v1/models", http.StatusFound)
		}
	}))
	defer srv.Close()
	c := &Client{Base: srv.URL + "/v1"}
	if ids, err := c.Models(context.Background()); err != nil || strings.Join(ids, ",") != "a,b" {
		t.Errorf("models %v %v", ids, err)
	}
	if list, err := c.OllamaModels(context.Background()); err != nil || len(list) != 1 || list[0].Bytes != 2500000000 {
		t.Errorf("ollama models %v %v", list, err)
	}
	var steps []string
	if err := c.OllamaPull(context.Background(), "qwen3:4b", func(p PullProgress) { steps = append(steps, p.Status) }); err != nil || len(steps) != 3 {
		t.Errorf("pull %v %v", steps, err)
	}
	// The address is the one the owner gave: a redirect isn't followed.
	if _, err := (&Client{Base: srv.URL + "/redirect"}).Models(context.Background()); err == nil {
		t.Error("a redirect was followed")
	}
}
