package assistant

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Event is one piece of a streamed answer, as it happens.
type Event struct {
	// Type: text (more of the answer), thinking (the model's reasoning,
	// where it sends any) or tool (it looked something up).
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	Tool string `json:"tool,omitempty"`
}

const (
	defaultFirstWait = 5 * time.Minute
	defaultIdle      = 90 * time.Second
	maxAnswer        = 1 << 20 // bytes of text in one answer
)

// ErrSilent means the model stopped sending before it finished.
var ErrSilent = errors.New("the model stopped answering")

// Stream runs the conversation like Ask, calling emit with each piece as it
// arrives. The reply holds everything that was emitted as text. A model
// that refuses tools is asked again without them.
func (c *Client) Stream(ctx context.Context, system string, turns []Turn, tools []Tool, emit func(Event)) (Reply, error) {
	var reply Reply
	msgs, byName, specs := c.prepare(system, turns, tools)
	var text strings.Builder
	say := func(s string) {
		if s == "" || text.Len() >= maxAnswer {
			return
		}
		text.WriteString(s)
		emit(Event{Type: "text", Text: s})
	}
	for round := 0; round < maxRounds; round++ {
		m, usage, err := c.streamOnce(ctx, msgs, specs, say, emit)
		var api *APIError
		if round == 0 && len(specs) > 0 && errors.As(err, &api) && api.Status == http.StatusBadRequest {
			// Most often a model that can't call tools: it can still talk.
			specs, reply.NoTools = nil, true
			m, usage, err = c.streamOnce(ctx, msgs, nil, say, emit)
		}
		reply.TokensIn += usage.PromptTokens
		reply.TokensOut += usage.CompletionTokens
		reply.Text = strings.TrimSpace(text.String())
		if err != nil {
			return reply, err
		}
		if len(m.ToolCalls) == 0 {
			if reply.Text == "" {
				return reply, fmt.Errorf("empty response")
			}
			return reply, nil
		}
		if text.Len() > 0 {
			say("\n\n")
		}
		msgs = append(msgs, m)
		for _, call := range m.ToolCalls {
			reply.Tools = append(reply.Tools, call.Function.Name)
			emit(Event{Type: "tool", Tool: call.Function.Name})
			msgs = append(msgs, message{Role: "tool", ToolCallID: call.ID, Content: c.data(c.runTool(byName, call, &reply))})
		}
	}
	return reply, errTooManyTools
}

type usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

type chunk struct {
	Choices []struct {
		Delta struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
			Reasoning        string `json:"reasoning"`
			ToolCalls        []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
	Usage *usage `json:"usage"`
}

// streamOnce sends one request and reads its answer piece by piece. It
// returns the assistant's message, with any tool calls put back together.
func (c *Client) streamOnce(ctx context.Context, msgs []message, tools []map[string]any, say func(string), emit func(Event)) (message, usage, error) {
	out := message{Role: "assistant"}
	var used usage
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	first, idle := c.FirstWait, c.Idle
	if first <= 0 {
		first = defaultFirstWait
	}
	if idle <= 0 {
		idle = defaultIdle
	}
	// The watchdog ends a call that has gone quiet; every line resets it.
	dog := time.AfterFunc(first, func() { cancel(ErrSilent) })
	defer dog.Stop()

	req, err := c.request(ctx, msgs, tools, true)
	if err != nil {
		return out, used, err
	}
	resp, err := c.client(0).Do(req)
	if err != nil {
		return out, used, causeOr(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return out, used, &APIError{Status: resp.StatusCode}
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		// A server that doesn't stream answers whole.
		var whole completion
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err := json.Unmarshal(b, &whole); err != nil || len(whole.Choices) == 0 {
			return out, used, fmt.Errorf("empty response")
		}
		say(whole.Choices[0].Message.Content)
		out = whole.Choices[0].Message
		return out, usage(whole.Usage), nil
	}

	var content strings.Builder
	r := bufio.NewReaderSize(io.LimitReader(resp.Body, 16<<20), 64<<10)
	for {
		line, err := r.ReadString('\n')
		dog.Reset(idle)
		if data, ok := strings.CutPrefix(strings.TrimSpace(line), "data:"); ok {
			data = strings.TrimSpace(data)
			if data == "[DONE]" {
				break
			}
			var ch chunk
			if json.Unmarshal([]byte(data), &ch) == nil {
				if ch.Usage != nil {
					used = *ch.Usage
				}
				for _, choice := range ch.Choices {
					d := choice.Delta
					if think := d.ReasoningContent + d.Reasoning; think != "" {
						emit(Event{Type: "thinking", Text: think})
					}
					content.WriteString(d.Content)
					say(d.Content)
					for _, tc := range d.ToolCalls {
						if tc.Index < 0 || tc.Index > 16 {
							continue
						}
						for len(out.ToolCalls) <= tc.Index {
							out.ToolCalls = append(out.ToolCalls, toolCall{Type: "function"})
						}
						call := &out.ToolCalls[tc.Index]
						if tc.ID != "" {
							call.ID = tc.ID
						}
						call.Function.Name += tc.Function.Name
						call.Function.Arguments += tc.Function.Arguments
					}
				}
			}
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			return out, used, causeOr(ctx, err)
		}
	}
	out.Content = content.String()
	for i := range out.ToolCalls {
		if out.ToolCalls[i].ID == "" {
			out.ToolCalls[i].ID = fmt.Sprintf("call_%d", i)
		}
	}
	return out, used, nil
}

// causeOr prefers why the context ended (the watchdog) to the bare error.
func causeOr(ctx context.Context, err error) error {
	if cause := context.Cause(ctx); cause != nil && ctx.Err() != nil {
		return cause
	}
	return err
}
