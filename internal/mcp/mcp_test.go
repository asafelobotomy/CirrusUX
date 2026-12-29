package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testServer() *Server {
	return &Server{Name: "t", Title: "T", Version: "1", Instructions: "hello", Tools: []Tool{
		{Name: "say", Title: "Say", ReadOnly: true, Run: func(_ context.Context, a json.RawMessage) (string, error) { return "said " + string(a), nil }},
		{Name: "break", Title: "Break", Destructive: true, Run: func(context.Context, json.RawMessage) (string, error) { return "part", errors.New("broke") }},
	}}
}

func post(body string, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	testServer().ServeHTTP(w, r)
	return w
}

const meta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`

func modern(method, name string) map[string]string {
	h := map[string]string{"MCP-Protocol-Version": Modern, "Mcp-Method": method}
	if name != "" {
		h["Mcp-Name"] = name
	}
	return h
}

func TestAnswers(t *testing.T) {
	old := map[string]string{"MCP-Protocol-Version": "2025-06-18"}
	for _, x := range []struct {
		what, body string
		hdr        map[string]string
		code       int
		want       string
	}{
		{"initialize", `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`, nil, 200, `"protocolVersion":"2025-06-18"`},
		{"initialize with a version not known", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2031-01-01"}}`, nil, 200, `"protocolVersion":"2025-11-25"`},
		{"initialized", `{"jsonrpc":"2.0","method":"notifications/initialized"}`, old, 202, ""},
		{"ping", `{"jsonrpc":"2.0","id":"a","method":"ping"}`, old, 200, `"id":"a","jsonrpc":"2.0","result":{}`},
		{"list", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, old, 200, `"readOnlyHint":true`},
		{"list without a header", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, nil, 200, `"name":"break"`},
		{"call", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"say","arguments":{"a":1}}}`, old, 200, `said {\"a\":1}`},
		{"call that fails", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"break"}}`, old, 200, `"text":"part\nbroke"`},
		{"unknown tool", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x"}}`, old, 200, `-32602`},
		{"unknown method", `{"jsonrpc":"2.0","id":1,"method":"resources/list"}`, old, 200, `-32601`},
		{"unknown version", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, map[string]string{"MCP-Protocol-Version": "1900-01-01"}, 400, `"supported":["2026-07-28"`},

		{"modern discover", `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{` + meta + `}}`, modern("server/discover", ""), 200, `"supportedVersions"`},
		{"modern list", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{` + meta + `}}`, modern("tools/list", ""), 200, `"resultType":"complete"`},
		{"modern call", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"say",` + meta + `}}`, modern("tools/call", "say"), 200, `said {}`},
		{"modern call, encoded name", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"say",` + meta + `}}`, modern("tools/call", "=?base64?c2F5?="), 200, `said {}`},
		{"modern call, another name in the header", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"say",` + meta + `}}`, modern("tools/call", "break"), 400, `-32020`},
		{"modern, another method in the header", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{` + meta + `}}`, modern("tools/call", ""), 400, `-32020`},
		{"modern, no header", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{` + meta + `}}`, nil, 400, `-32020`},
		{"modern, no meta", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, modern("tools/list", ""), 400, `-32602`},
		{"modern, no capabilities", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`, modern("tools/list", ""), 400, `-32602`},
		{"modern, unknown method", `{"jsonrpc":"2.0","id":1,"method":"ping","params":{` + meta + `}}`, modern("ping", ""), 404, `-32601`},
		{"a later version", strings.ReplaceAll(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{`+meta+`}}`, Modern, "2030-01-01"), map[string]string{"MCP-Protocol-Version": "2030-01-01", "Mcp-Method": "tools/list"}, 400, `-32022`},

		{"not JSON", `{`, nil, 400, `-32700`},
		{"a batch", `[{"jsonrpc":"2.0","id":1,"method":"ping"}]`, nil, 400, `-32600`},
		{"a null id", `{"jsonrpc":"2.0","id":null,"method":"ping"}`, nil, 400, `-32600`},
		{"not 2.0", `{"id":1,"method":"ping"}`, nil, 400, `-32600`},
		{"too large", `{"a":"` + strings.Repeat("x", maxBody) + `"}`, nil, 413, `too large`},
	} {
		w := post(x.body, x.hdr)
		if w.Code != x.code || !strings.Contains(w.Body.String(), x.want) {
			t.Errorf("%s: %d %.300s", x.what, w.Code, w.Body)
		}
	}
	w := httptest.NewRecorder()
	testServer().ServeHTTP(w, httptest.NewRequest("GET", "/mcp", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", w.Code)
	}
}

// A wrong or missing argument is named, with the ones the tool takes.
func TestFitsNamesTheArgument(t *testing.T) {
	logs := Tool{Name: "read_logs", Params: map[string]any{"type": "object", "additionalProperties": false, "required": []string{"source"},
		"properties": map[string]any{"source": map[string]any{"type": "string"}, "lines": map[string]any{"type": "integer"}}}}
	for args, want := range map[string]string{
		`{"container":"kavita"}`:         `read_logs has no argument "container". It takes: lines, source.`,
		`{"lines":5}`:                    `read_logs needs the argument "source". It takes: lines, source.`,
		`{"source":"container:kavita"}`:  "",
		`{"source":"unit:x","lines":20}`: "",
	} {
		got := ""
		if err := fits(logs, json.RawMessage(args)); err != nil {
			got = err.Error()
		}
		if got != want {
			t.Errorf("%s: %q, want %q", args, got, want)
		}
	}
	// A tool that says nothing of its arguments, or lets any in, isn't judged.
	open := Tool{Name: "x", Params: map[string]any{"type": "object", "properties": map[string]any{"a": 1}}}
	if fits(Tool{Name: "x"}, json.RawMessage(`{"a":1}`)) != nil || fits(open, json.RawMessage(`{"b":1}`)) != nil {
		t.Error("an open tool was refused")
	}
}
