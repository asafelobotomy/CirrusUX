// Package mcp answers the Model Context Protocol over HTTP: the way a
// desktop app gives its language model tools that live on another machine.
// It speaks the stateless revision (2026-07-28) and the ones before it that
// open with `initialize`, and keeps nothing between requests in either.
// Who may ask, and what the tools do, is the caller's business
// (internal/gateway/mcp.go).
package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
)

// Modern is the revision without a handshake: every request says which
// version it speaks.
const Modern = "2026-07-28"

// legacy are the revisions that open with initialize, newest first.
var legacy = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

// Versions are all the revisions spoken, newest first.
var Versions = append([]string{Modern}, legacy...)

const maxBody = 1 << 20

// Tool is something the model can call.
type Tool struct {
	Name, Title, Description string
	Params                   map[string]any // JSON schema; nil means no parameters
	// ReadOnly tools change nothing; Destructive ones may break or delete
	// something. Apps use both to decide when to ask the person.
	ReadOnly, Destructive bool
	// Run returns the text the model gets. An error is told to the model
	// too, so it can try again another way.
	Run func(ctx context.Context, args json.RawMessage) (string, error)
}

// Server is one answerer. It is built for each request, since the tools
// depend on who is asking.
type Server struct {
	Name, Title, Version, Instructions string
	Tools                              []Tool
}

// JSON-RPC and MCP error codes.
const (
	codeParse          = -32700
	codeRequest        = -32600
	codeMethod         = -32601
	codeParams         = -32602
	codeHeaderMismatch = -32020
	codeVersion        = -32022
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type params struct {
	Name            string                     `json:"name"`
	Arguments       json.RawMessage            `json:"arguments"`
	ProtocolVersion string                     `json:"protocolVersion"`
	Meta            map[string]json.RawMessage `json:"_meta"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

const (
	metaVersion = "io.modelcontextprotocol/protocolVersion"
	metaCaps    = "io.modelcontextprotocol/clientCapabilities"
	metaServer  = "io.modelcontextprotocol/serverInfo"
)

// ServeHTTP answers one message. The caller has checked who is asking and
// where from.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		// No stream to listen on and no session to end.
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "this address takes MCP requests by POST", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		fail(w, http.StatusRequestEntityTooLarge, nil, rpcError{Code: codeRequest, Message: "the request is too large"})
		return
	}
	var q request
	if err := json.Unmarshal(body, &q); err != nil {
		if b := bytes.TrimSpace(body); len(b) > 0 && b[0] == '[' {
			fail(w, http.StatusBadRequest, nil, rpcError{Code: codeRequest, Message: "send one message at a time, not a batch"})
			return
		}
		fail(w, http.StatusBadRequest, nil, rpcError{Code: codeParse, Message: "that isn't JSON"})
		return
	}
	if q.JSONRPC != "2.0" {
		fail(w, http.StatusBadRequest, nil, rpcError{Code: codeRequest, Message: `jsonrpc must be "2.0"`})
		return
	}
	if len(q.ID) == 0 || q.Method == "" {
		// A notification, or an answer to something never asked: nothing to say.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if !validID(q.ID) {
		fail(w, http.StatusBadRequest, nil, rpcError{Code: codeRequest, Message: "id must be a string or a number"})
		return
	}
	var p params
	if len(q.Params) > 0 {
		if err := json.Unmarshal(q.Params, &p); err != nil {
			fail(w, http.StatusBadRequest, q.ID, rpcError{Code: codeParams, Message: "bad params"})
			return
		}
	}
	modern, e := era(r.Header, q, p)
	if e != nil {
		fail(w, http.StatusBadRequest, q.ID, *e)
		return
	}
	result, e := s.answer(r.Context(), q, p, modern)
	if e != nil {
		code := http.StatusOK
		if modern && e.Code == codeMethod {
			code = http.StatusNotFound
		} else if modern {
			code = http.StatusBadRequest
		}
		fail(w, code, q.ID, *e)
		return
	}
	if modern {
		result["resultType"] = "complete"
		result["_meta"] = map[string]any{metaServer: s.info()}
	}
	write(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": result})
}

func validID(id json.RawMessage) bool {
	var v any
	if json.Unmarshal(id, &v) != nil {
		return false
	}
	switch v.(type) {
	case string, float64:
		return true
	}
	return false
}

// era says whether a request speaks the revision without a handshake, and
// checks what each kind must carry.
func era(h http.Header, q request, p params) (modern bool, e *rpcError) {
	header := h.Get("MCP-Protocol-Version")
	raw, hasMeta := p.Meta[metaVersion]
	if q.Method == "initialize" && !hasMeta {
		return false, nil
	}
	if !hasMeta && header != Modern {
		if header != "" && !slices.Contains(legacy, header) {
			return false, unsupported(header)
		}
		return false, nil // without the header it is 2025-03-26
	}
	var version string
	_ = json.Unmarshal(raw, &version)
	switch {
	case version == "":
		return true, &rpcError{Code: codeParams, Message: "_meta must say the protocol version (" + metaVersion + ")"}
	case header != version:
		return true, mismatch("MCP-Protocol-Version", header, version)
	case version != Modern:
		return true, unsupported(version)
	case h.Get("Mcp-Method") != q.Method:
		return true, mismatch("Mcp-Method", h.Get("Mcp-Method"), q.Method)
	}
	if q.Method == "tools/call" {
		if name := decodeHeader(h.Get("Mcp-Name")); name != p.Name {
			return true, mismatch("Mcp-Name", name, p.Name)
		}
	}
	var caps map[string]any
	if json.Unmarshal(p.Meta[metaCaps], &caps) != nil || caps == nil {
		return true, &rpcError{Code: codeParams, Message: "_meta must say what the client can do (" + metaCaps + ")"}
	}
	return true, nil
}

func unsupported(v string) *rpcError {
	return &rpcError{Code: codeVersion, Message: "Unsupported protocol version", Data: map[string]any{"supported": Versions, "requested": v}}
}

func mismatch(name, header, body string) *rpcError {
	return &rpcError{Code: codeHeaderMismatch, Message: "Header mismatch: " + name + " header value '" + header + "' does not match body value '" + body + "'"}
}

// decodeHeader undoes the encoding of a value that isn't plain ASCII.
func decodeHeader(v string) string {
	if in, ok := strings.CutPrefix(v, "=?base64?"); ok {
		if in, ok = strings.CutSuffix(in, "?="); ok {
			if b, err := base64.StdEncoding.DecodeString(in); err == nil {
				return string(b)
			}
		}
	}
	return v
}

func (s *Server) info() map[string]any {
	return map[string]any{"name": s.Name, "title": s.Title, "version": s.Version}
}

func (s *Server) answer(ctx context.Context, q request, p params, modern bool) (map[string]any, *rpcError) {
	switch {
	case q.Method == "initialize" && !modern:
		v := legacy[0]
		if slices.Contains(legacy, p.ProtocolVersion) {
			v = p.ProtocolVersion
		}
		return map[string]any{"protocolVersion": v, "capabilities": capabilities(), "serverInfo": s.info(), "instructions": s.Instructions}, nil
	case q.Method == "ping" && !modern:
		return map[string]any{}, nil
	case q.Method == "server/discover" && modern:
		return private(map[string]any{"supportedVersions": Versions, "capabilities": capabilities(), "instructions": s.Instructions}), nil
	case q.Method == "tools/list":
		out := map[string]any{"tools": s.list()}
		if modern {
			out = private(out)
		}
		return out, nil
	case q.Method == "tools/call":
		return s.call(ctx, p)
	}
	return nil, &rpcError{Code: codeMethod, Message: "Method not found: " + q.Method}
}

func capabilities() map[string]any { return map[string]any{"tools": map[string]any{}} }

// private marks an answer that depends on who asked, and is soon stale.
func private(m map[string]any) map[string]any {
	m["ttlMs"], m["cacheScope"] = 60_000, "private"
	return m
}

func (s *Server) list() []map[string]any {
	out := []map[string]any{}
	for _, t := range s.Tools {
		schema := t.Params
		if schema == nil {
			schema = map[string]any{"type": "object", "additionalProperties": false}
		}
		out = append(out, map[string]any{
			"name": t.Name, "title": t.Title, "description": t.Description, "inputSchema": schema,
			"annotations": map[string]any{"title": t.Title, "readOnlyHint": t.ReadOnly, "destructiveHint": t.Destructive, "openWorldHint": false},
		})
	}
	return out
}

func (s *Server) call(ctx context.Context, p params) (map[string]any, *rpcError) {
	i := slices.IndexFunc(s.Tools, func(t Tool) bool { return t.Name == p.Name })
	if i < 0 {
		return nil, &rpcError{Code: codeParams, Message: "Unknown tool: " + p.Name}
	}
	args := p.Arguments
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage("{}")
	}
	text, err := "", fits(s.Tools[i], args)
	if err == nil {
		text, err = s.Tools[i].Run(ctx, args)
	}
	if err != nil {
		text = strings.TrimSpace(text + "\n" + err.Error())
	}
	return map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": err != nil}, nil
}

// ErrArgs is for a tool whose arguments don't fit its schema.
var ErrArgs = errors.New("the arguments don't fit this tool: see its schema")

func fail(w http.ResponseWriter, code int, id json.RawMessage, e rpcError) {
	m := map[string]any{"jsonrpc": "2.0", "error": e}
	if id != nil {
		m["id"] = id
	}
	write(w, code, m)
}

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
