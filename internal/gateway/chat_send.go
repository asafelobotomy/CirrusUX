package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/assistant"
)

// chatTurns is how much of a conversation is sent with a new message.
const chatTurns = 40

// postChatMessage adds a message to a conversation and sends the answer as
// events while the model writes it: text, thinking, tool, then done with
// the saved answer. "from" cuts the conversation back to that message
// first, which is how a message is edited or an answer asked for again.
func (s *Server) postChatMessage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text string `json:"text"`
		From *int   `json:"from"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxChatText+4<<10)).Decode(&body); err != nil {
		http.Error(w, "that message is too long", http.StatusBadRequest)
		return
	}
	body.Text = strings.TrimSpace(body.Text)
	if body.Text == "" || len(body.Text) > maxChatText {
		http.Error(w, "a message has something in it, and at most 64,000 characters", http.StatusBadRequest)
		return
	}
	if s.assistantLevel() == "off" {
		if s.hasModel() {
			http.Error(w, s.assistantName()+" is switched off for this panel (Settings)", http.StatusForbidden)
		} else {
			http.Error(w, "No model is set up yet. Add one on the Models page", http.StatusServiceUnavailable)
		}
		return
	}
	a := accessOf(r)
	user, id := a.ID, r.PathValue("id")
	if !s.chats.begin(user, id) {
		http.Error(w, "this conversation is still being answered", http.StatusConflict)
		return
	}
	// Once only: a second end could clear the mark of the next message.
	end := sync.OnceFunc(func() { s.chats.end(user, id) })
	defer end()
	chat, err := s.chats.get(user, id)
	if err != nil {
		chatError(w, err)
		return
	}
	client, conn, err := s.clientFor(chat.Model)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	snap := viewFor(a, s.store.Snapshot())
	view := s.power.View(time.Now(), snap)
	if s.onSleepingServer(conn, view) {
		http.Error(w, conn.Name+" runs on "+s.serverName()+", which is asleep. Wake it to chat, or pick another model", http.StatusConflict)
		return
	}
	if body.From != nil {
		if *body.From < 0 || *body.From >= len(chat.Messages) || chat.Messages[*body.From].Role != "user" {
			http.Error(w, "that message isn't in the conversation", http.StatusBadRequest)
			return
		}
		chat.Messages = chat.Messages[:*body.From]
	}
	if len(chat.Messages)+2 > maxChatMessages {
		http.Error(w, "this conversation is as long as the panel keeps: start a new one", http.StatusConflict)
		return
	}

	chat.Messages = append(chat.Messages, ChatMsg{Role: "user", Text: body.Text, At: time.Now()})
	var turns []assistant.Turn
	sent := 0
	for _, m := range chat.Messages[max(0, len(chat.Messages)-chatTurns):] {
		if !m.Error && m.Text != "" {
			turns = append(turns, assistant.Turn{Role: m.Role, Text: m.Text})
			sent += len(m.Text)
		}
	}
	// A hosted model costs money, so it has a daily budget; the owner's
	// own hardware doesn't.
	reserved := 0
	if !conn.Local() {
		reserved = sent/charsPerToken + replyAllowance
		if !s.store.ReserveAssistant(reserved, s.cfg.AssistantDailyTokens) {
			http.Error(w, "Today's budget for hosted models is used up. It starts again tomorrow; a model on your own hardware has none", http.StatusTooManyRequests)
			return
		}
	}
	if chat.Title == "" {
		chat.Title = titleFrom(body.Text)
	}
	if err := s.chats.save(user, &chat); err != nil {
		s.store.AssistantUsage(-reserved)
		chatError(w, err)
		return
	}

	system := s.systemPrompt(true) + "\n- " + reportHint + "\n\nNow: " + s.stamp(time.Now()) + ". Server state: " + view.State + "."
	if snap != nil {
		system += " Last snapshot: " + s.stamp(snap.TakenAt) + "."
	}
	client.PlainUser = true
	out := startSSE(w)
	out.send("start", map[string]any{"title": chat.Title, "model": chat.Model.Model, "local": conn.Local()})
	began := time.Now()
	reply, err := client.Stream(r.Context(), system, turns, append(s.assistantTools(a, snap, view), s.reportTool("chat", client.Model, conn)), func(e assistant.Event) { out.send(e.Type, e) })
	s.noteModelUse("chat", client.Model, conn, began, reply, err)
	if !conn.Local() {
		s.store.AssistantUsage(settleDelta(reserved, reply, len(system)+sent))
	}

	msg := ChatMsg{Role: "assistant", Text: reply.Text, At: time.Now(), Tools: reply.Tools, Cached: view.State != "awake" && len(reply.Tools) > 0,
		NoTools: reply.NoTools, Model: chat.Model.Model, Local: conn.Local(), Tokens: reply.TokensIn + reply.TokensOut, Ms: time.Since(began).Milliseconds()}
	switch {
	case err == nil:
		msg.Proposal = s.checkProposal(a, reply.Proposal, view, snap)
	case errors.Is(err, context.Canceled):
		msg.Stopped = true // the person stopped it, or left: keep what was written
	default:
		slog.Warn("chat", "err", err)
		if msg.Text != "" {
			// Something was written before it failed: keep it, and say so after.
			msg.Stopped = true
			chat.Messages = append(chat.Messages, msg)
		}
		msg = ChatMsg{Role: "assistant", Error: true, At: time.Now(), Model: chat.Model.Model, Text: conn.Name + " could not answer: " + why(err) + "."}
	}
	if msg.Text != "" || msg.Proposal != nil {
		chat.Messages = append(chat.Messages, msg)
	}
	if err := s.chats.save(user, &chat); err != nil {
		slog.Error("chat: save", "err", err)
	}
	end() // before "done": the next message can follow it at once
	out.send("done", map[string]any{"messages": chat.Messages, "budget": map[string]int{"used": s.store.AssistantUsage(0), "limit": s.cfg.AssistantDailyTokens}})
}

// onSleepingServer reports whether a model is on the server while it
// sleeps. Chatting never wakes the server by itself.
func (s *Server) onSleepingServer(c ModelConn, view PowerView) bool {
	if !s.cfg.Split() || view.State == "awake" || s.cfg.ServerHost == "" {
		return false
	}
	u, err := url.Parse(c.Base)
	return err == nil && strings.EqualFold(u.Hostname(), s.cfg.ServerHost)
}
