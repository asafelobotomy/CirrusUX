// Package assistant talks to an OpenAI-compatible chat API (xAI, OpenAI,
// Anthropic's compatibility endpoint, Ollama and other local servers) with a
// fixed set of tools, either all at once (Ask) or as it is written (Stream). Read tools answer from the gateway's cached data; the one
// action tool only proposes, and the user confirms in the UI (PLAN §3.6).
package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"cirrusux/internal/redact"
)

type Client struct {
	Base, Model, Key string
	HTTP             *http.Client
	// Local: the model runs on the owner's own network, so server data is
	// sent with only its secrets masked.
	Local bool
	// PlainUser: what the person typed is sent with only its secrets
	// masked (the chat page); otherwise it is masked like server data.
	PlainUser bool
	// FirstWait and Idle bound a streamed answer: how long the first piece
	// may take (a local model loads first) and the longest silence after.
	FirstWait, Idle time.Duration
}

// APIError is an answer from the model's API that was not a success. The
// body may echo the request, so only the status is kept.
type APIError struct{ Status int }

func (e *APIError) Error() string {
	return fmt.Sprintf("assistant API: %d %s", e.Status, http.StatusText(e.Status))
}

// data masks what the gateway itself sends: the system prompt and tool results.
func (c *Client) data(s string) string {
	if c.Local {
		return redact.Secrets(s)
	}
	return redact.String(s)
}

// typed masks what the person wrote.
func (c *Client) typed(s string) string {
	if c.PlainUser {
		return redact.Secrets(s)
	}
	return c.data(s)
}

// Tool is one function the model may call. Run returns plain data; it is JSON
// encoded and redacted before it leaves the gateway.
type Tool struct {
	Name        string
	Description string
	Params      map[string]any // JSON schema; nil means no parameters
	Run         func(args json.RawMessage) (any, error)
	// Proposal tools don't run anything: their call becomes a proposal for
	// the UI to confirm. Action names it (defaults to Name).
	Proposal bool
	Action   string
}

type Turn struct {
	Role string `json:"role"` // user, assistant
	Text string `json:"text"`
}

type Proposal struct {
	Action string            `json:"action"`
	Label  string            `json:"label"`
	Args   map[string]string `json:"args,omitempty"`
}

type Reply struct {
	Text      string    `json:"text"`
	Tools     []string  `json:"tools"`
	Proposal  *Proposal `json:"proposal,omitempty"`
	TokensIn  int       `json:"-"`
	TokensOut int       `json:"-"`
	// NoTools: the model refused the tools, so it answered without them.
	NoTools bool `json:"-"`
}

type message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

const maxRounds = 4

// prepare builds the opening messages and the tool list. Everything sent
// is masked: see data and typed.
func (c *Client) prepare(system string, turns []Turn, tools []Tool) ([]message, map[string]Tool, []map[string]any) {
	msgs := []message{{Role: "system", Content: c.data(system)}}
	for _, t := range turns {
		switch t.Role {
		case "user":
			msgs = append(msgs, message{Role: t.Role, Content: c.typed(t.Text)})
		case "assistant":
			msgs = append(msgs, message{Role: t.Role, Content: c.data(t.Text)})
		}
	}
	byName := map[string]Tool{}
	var specs []map[string]any
	for _, t := range tools {
		byName[t.Name] = t
		params := t.Params
		if params == nil {
			params = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		specs = append(specs, map[string]any{
			"type":     "function",
			"function": map[string]any{"name": t.Name, "description": t.Description, "parameters": params},
		})
	}
	return msgs, byName, specs
}

// Ask runs the conversation, letting the model call tools for up to
// maxRounds, and returns the whole answer at once.
func (c *Client) Ask(ctx context.Context, system string, turns []Turn, tools []Tool) (Reply, error) {
	var reply Reply
	msgs, byName, specs := c.prepare(system, turns, tools)
	for round := 0; round < maxRounds; round++ {
		res, err := c.complete(ctx, msgs, specs)
		if err != nil {
			return reply, err
		}
		reply.TokensIn += res.Usage.PromptTokens
		reply.TokensOut += res.Usage.CompletionTokens
		if len(res.Choices) == 0 {
			return reply, fmt.Errorf("empty response")
		}
		m := res.Choices[0].Message
		if len(m.ToolCalls) == 0 {
			reply.Text = strings.TrimSpace(m.Content)
			return reply, nil
		}
		msgs = append(msgs, message{Role: "assistant", Content: m.Content, ToolCalls: m.ToolCalls})
		for _, call := range m.ToolCalls {
			out := c.runTool(byName, call, &reply)
			msgs = append(msgs, message{Role: "tool", ToolCallID: call.ID, Content: c.data(out)})
		}
	}
	return reply, errTooManyTools
}

var errTooManyTools = fmt.Errorf("the assistant used too many tool calls without answering")

// runTool runs one call and returns what the model is told. A call that
// worked is added to the reply's tools; one that failed looked at nothing
// and logged nothing, so the answer isn't said to rest on it.
func (c *Client) runTool(byName map[string]Tool, call toolCall, reply *Reply) string {
	t, ok := byName[call.Function.Name]
	if !ok {
		return `{"error":"unknown tool"}`
	}
	if t.Proposal {
		var raw map[string]any
		_ = json.Unmarshal([]byte(call.Function.Arguments), &raw)
		p := Proposal{Action: t.Action, Args: map[string]string{}}
		if p.Action == "" {
			p.Action = t.Name
		}
		for k, v := range raw {
			if k == "label" {
				p.Label, _ = v.(string)
			} else if s, ok := v.(string); ok {
				p.Args[k] = s
			}
		}
		if p.Label == "" {
			p.Label = t.Description
		}
		reply.Proposal = &p
		reply.Tools = append(reply.Tools, t.Name)
		return `{"status":"proposed; the user will be asked to confirm in the panel"}`
	}
	v, err := t.Run(json.RawMessage(call.Function.Arguments))
	if err != nil {
		return fmt.Sprintf(`{"error":%q}`, err.Error())
	}
	reply.Tools = append(reply.Tools, t.Name)
	b, _ := json.Marshal(v)
	return string(b)
}

type completion struct {
	Choices []struct {
		Message message `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

// request builds a chat request. No temperature is sent: some hosted
// models refuse any but their default.
func (c *Client) request(ctx context.Context, msgs []message, tools []map[string]any, stream bool) (*http.Request, error) {
	body := map[string]any{"model": c.Model, "messages": msgs}
	if len(tools) > 0 {
		body["tools"] = tools
	}
	if stream {
		body["stream"] = true
		body["stream_options"] = map[string]any{"include_usage": true}
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.Base, "/")+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	c.sign(req)
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func (c *Client) sign(req *http.Request) {
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
}

// client never follows a redirect: the address is the one the owner gave.
func (c *Client) client(timeout time.Duration) *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (c *Client) complete(ctx context.Context, msgs []message, tools []map[string]any) (completion, error) {
	var out completion
	req, err := c.request(ctx, msgs, tools, false)
	if err != nil {
		return out, err
	}
	resp, err := c.client(60 * time.Second).Do(req)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode/100 != 2 {
		return out, &APIError{Status: resp.StatusCode}
	}
	return out, json.Unmarshal(b, &out)
}
