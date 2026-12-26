package gateway

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"cirrusux/internal/assistant"
	"cirrusux/internal/fsutil"
)

// Saved conversations (docs/CHAT.md). Each person's are in a folder of
// their own under chat/ in the gateway's data folder: one JSON file per
// conversation and an index of their titles. Nobody is shown another
// person's, and the assistant's tools can't read them.

// ChatMsg is one message of a conversation.
type ChatMsg struct {
	Role string    `json:"role"` // user, assistant
	Text string    `json:"text"`
	At   time.Time `json:"at"`
	// What follows is for an answer.
	Tools    []string            `json:"tools,omitempty"`
	Proposal *assistant.Proposal `json:"proposal,omitempty"`
	// Cached: answered from the last report, the server asleep.
	Cached bool `json:"cached,omitempty"`
	// Error: Text says what went wrong; it is not sent back to the model.
	Error bool `json:"error,omitempty"`
	// Stopped: the person stopped it, or the connection dropped, part way.
	Stopped bool `json:"stopped,omitempty"`
	// NoTools: the model can't look at the server, so it answered without.
	NoTools bool   `json:"noTools,omitempty"`
	Model   string `json:"model,omitempty"`
	Local   bool   `json:"local,omitempty"`
	Tokens  int    `json:"tokens,omitempty"`
	Ms      int64  `json:"ms,omitempty"`
}

// Chat is a conversation.
type Chat struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
	Model    ModelRef  `json:"model"`
	Messages []ChatMsg `json:"messages"`
}

// ChatInfo is a conversation in the list.
type ChatInfo struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Updated time.Time `json:"updated"`
	Count   int       `json:"count"`
}

const (
	maxChats        = 300
	maxChatMessages = 400
	maxChatText     = 64 << 10 // bytes in one message
	maxChatTitle    = 80
)

var (
	chatID      = regexp.MustCompile(`^[a-f0-9]{16}$`)
	errNoChat   = errors.New("that conversation isn't there any more")
	errChatFull = errors.New("that is as many conversations as the panel keeps: delete some first")
)

type chatStore struct {
	dir string
	mu  sync.Mutex
	// busy are the conversations being answered right now.
	busy map[string]bool
}

func openChats(dir string) *chatStore { return &chatStore{dir: dir, busy: map[string]bool{}} }

// folder is a person's own, named by a hash so a login can't be a path.
func (st *chatStore) folder(user string) string {
	sum := sha256.Sum256([]byte(user))
	return filepath.Join(st.dir, hex.EncodeToString(sum[:10]))
}

func (st *chatStore) index(user string) []ChatInfo {
	var list []ChatInfo
	_ = readFileJSON(filepath.Join(st.folder(user), "index.json"), &list)
	return list
}

// list is a person's conversations, the latest first.
func (st *chatStore) list(user string) []ChatInfo {
	st.mu.Lock()
	defer st.mu.Unlock()
	list := st.index(user)
	slices.SortFunc(list, func(a, b ChatInfo) int { return b.Updated.Compare(a.Updated) })
	if list == nil {
		list = []ChatInfo{}
	}
	return list
}

func (st *chatStore) get(user, id string) (Chat, error) {
	var c Chat
	if !chatID.MatchString(id) {
		return c, errNoChat
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if err := readFileJSON(filepath.Join(st.folder(user), id+".json"), &c); err != nil {
		return c, errNoChat
	}
	return c, nil
}

// save writes a conversation and its line in the index. A new one has no ID.
func (st *chatStore) save(user string, c *Chat) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	dir := st.folder(user)
	list := st.index(user)
	if c.ID == "" {
		if len(list) >= maxChats {
			return errChatFull
		}
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		c.ID, c.Created = hex.EncodeToString(b), time.Now()
	}
	c.Updated = time.Now()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := fsutil.WriteJSON(filepath.Join(dir, c.ID+".json"), c, 0o600); err != nil {
		return err
	}
	info := ChatInfo{ID: c.ID, Title: c.Title, Updated: c.Updated, Count: len(c.Messages)}
	if i := slices.IndexFunc(list, func(x ChatInfo) bool { return x.ID == c.ID }); i >= 0 {
		list[i] = info
	} else {
		list = append(list, info)
	}
	return fsutil.WriteJSON(filepath.Join(dir, "index.json"), list, 0o600)
}

func (st *chatStore) remove(user, id string) error {
	if !chatID.MatchString(id) {
		return errNoChat
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	dir := st.folder(user)
	if err := os.Remove(filepath.Join(dir, id+".json")); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return errNoChat
		}
		return err
	}
	list := slices.DeleteFunc(st.index(user), func(x ChatInfo) bool { return x.ID == id })
	return fsutil.WriteJSON(filepath.Join(dir, "index.json"), list, 0o600)
}

// removeAll deletes every conversation a person has and says how many.
func (st *chatStore) removeAll(user string) (int, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	n := len(st.index(user))
	return n, os.RemoveAll(st.folder(user))
}

// begin marks a conversation as being answered; false when it already is.
func (st *chatStore) begin(user, id string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.busy[user+"/"+id] {
		return false
	}
	st.busy[user+"/"+id] = true
	return true
}

func (st *chatStore) end(user, id string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.busy, user+"/"+id)
}

// titleFrom makes a conversation's title from its first message.
func titleFrom(text string) string {
	t := strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(t) <= 60 {
		return t
	}
	r := []rune(t)[:60]
	if i := strings.LastIndex(string(r), " "); i > 30 {
		return string(r)[:i] + "…"
	}
	return string(r) + "…"
}
