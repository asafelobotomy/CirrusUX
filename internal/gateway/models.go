package gateway

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/assistant"
	"cirrusux/internal/seal"
)

// Model connections (docs/CHAT.md): where the chat's models are, set up by
// an owner on the Models page. They are kept in models.json in the
// gateway's data folder, with the keys of hosted services locked
// (sealed.go). A key is never sent back to a browser.
//
// A model set in gateway.env (ASSISTANT_PROVIDER and the rest) still works:
// it shows as a connection that can't be changed in the panel.

// modelKind is a sort of model server the Models page knows how to set up.
type modelKind struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Base is the usual address, empty when it has to be typed.
	Base string `json:"base"`
	// Local: it normally runs on the owner's own hardware.
	Local bool `json:"local"`
	// Key: it won't answer without one.
	Key bool `json:"key"`
}

var modelKinds = []modelKind{
	{ID: "ollama", Label: "Ollama", Base: "http://127.0.0.1:11434/v1", Local: true},
	{ID: "lmstudio", Label: "LM Studio", Base: "http://127.0.0.1:1234/v1", Local: true},
	{ID: "llamacpp", Label: "llama.cpp server", Base: "http://127.0.0.1:9931/v1", Local: true},
	{ID: "anthropic", Label: "Anthropic (Claude)", Base: "https://api.anthropic.com/v1", Key: true},
	{ID: "openai", Label: "OpenAI", Base: "https://api.openai.com/v1", Key: true},
	{ID: "xai", Label: "xAI (Grok)", Base: "https://api.x.ai/v1", Key: true},
	{ID: "gemini", Label: "Google Gemini", Base: "https://generativelanguage.googleapis.com/v1beta/openai", Key: true},
	{ID: "openrouter", Label: "OpenRouter", Base: "https://openrouter.ai/api/v1", Key: true},
	{ID: "compatible", Label: "Another OpenAI-compatible server"},
}

func kindOf(id string) (modelKind, bool) {
	i := slices.IndexFunc(modelKinds, func(k modelKind) bool { return k.ID == id })
	if i < 0 {
		return modelKind{}, false
	}
	return modelKinds[i], true
}

// ModelConn is one place models are reached.
type ModelConn struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	Base string `json:"base"`
	Key  string `json:"key,omitempty"`
	// Models are the ones offered in the chat.
	Models []string `json:"models"`
	// OwnNetwork: the owner says this server is theirs. Only then, and
	// only at an address inside a private network, is it treated as local.
	OwnNetwork bool      `json:"ownNetwork"`
	Added      time.Time `json:"added"`
	// FromFile: it is the one in gateway.env, not kept in models.json.
	FromFile bool `json:"-"`
}

// Local reports whether what is sent stays on the owner's network: they
// said so, and the address is a private one.
func (c ModelConn) Local() bool { return c.OwnNetwork && privateAddress(c.Base) }

// ModelRef names a model on a connection.
type ModelRef struct {
	Conn  string `json:"conn"`
	Model string `json:"model"`
}

type modelDoc struct {
	Conns   []ModelConn `json:"connections"`
	Default ModelRef    `json:"default"`
}

func (d *modelDoc) each(f eachSecret) {
	for i := range d.Conns {
		f("model/"+d.Conns[i].ID, &d.Conns[i].Key)
	}
}

type modelStore struct {
	path string
	box  *seal.Box
	mu   sync.Mutex
	doc  modelDoc
}

const envConn = "env" // the connection from gateway.env

func openModels(path string, box *seal.Box) *modelStore {
	st := &modelStore{path: path, box: box}
	if err := readSealed(box, path, &st.doc, (*modelDoc).each); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Error("model connections: not readable, starting with none; the file is left as it is", "err", err)
		st.doc = modelDoc{}
	}
	return st
}

func (st *modelStore) read() modelDoc {
	st.mu.Lock()
	defer st.mu.Unlock()
	d := modelDoc{Default: st.doc.Default, Conns: slices.Clone(st.doc.Conns)}
	for i := range d.Conns {
		d.Conns[i].Models = slices.Clone(d.Conns[i].Models)
	}
	return d
}

// change edits the stored connections and saves them.
func (st *modelStore) change(f func(*modelDoc) error) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	next := modelDoc{Default: st.doc.Default, Conns: slices.Clone(st.doc.Conns)}
	if err := f(&next); err != nil {
		return err
	}
	if err := writeSealed(st.box, st.path, next, (*modelDoc).each); err != nil {
		return err
	}
	st.doc = next
	return nil
}

const maxConns, maxModelsPerConn = 20, 60

var modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/:@+-]{0,199}$`)

// clean checks a connection an owner typed and fills in what follows from
// its kind.
func (c *ModelConn) clean() error {
	k, ok := kindOf(c.Kind)
	if !ok {
		return errors.New("pick what kind of model server this is")
	}
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" {
		c.Name = k.Label
	}
	if len(c.Name) > 60 {
		return errors.New("the name is too long (60 characters at most)")
	}
	c.Base = strings.TrimRight(strings.TrimSpace(c.Base), "/")
	if c.Base == "" {
		c.Base = k.Base
	}
	if err := checkModelAddress(c.Base, k); err != nil {
		return err
	}
	c.Key = strings.TrimSpace(c.Key)
	if len(c.Key) > 500 || strings.ContainsAny(c.Key, " \t\r\n") {
		return errors.New("that doesn't look like a key")
	}
	if len(c.Models) > maxModelsPerConn {
		return errors.New("too many models picked: 60 at most")
	}
	for _, m := range c.Models {
		if !modelName.MatchString(m) {
			return errors.New("a model's name has letters, digits and . _ / : @ + - only")
		}
	}
	slices.Sort(c.Models)
	c.Models = slices.Compact(c.Models)
	if !k.Local && k.ID != "compatible" {
		c.OwnNetwork = false
	}
	return nil
}

func checkModelAddress(base string, k modelKind) error {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || len(base) > 300 || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("the address should look like http://192.0.2.10:11434/v1")
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return errors.New("the address starts with http:// or https://")
	}
	if u.Scheme == "http" && !privateAddress(base) {
		return errors.New("an address outside your own network has to start with https://, or a key and your conversations would cross the internet unprotected")
	}
	if k.Key && u.Scheme != "https" {
		return errors.New(k.Label + "'s address starts with https://")
	}
	return nil
}

// privateAddress reports whether an address is inside the owner's own
// network, judged by how it is written: nothing is looked up. A name
// counts when it has no dot or ends in a home network's suffix.
func privateAddress(base string) bool {
	u, err := url.Parse(base)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
	}
	if host == "" {
		return false
	}
	if !strings.Contains(host, ".") {
		return true
	}
	for _, suffix := range []string{".ts.net", ".local", ".lan", ".home.arpa", ".internal", ".localhost"} {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

func newModelID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---- what the rest of the gateway asks ----

// modelConns are every connection: the one from gateway.env first.
func (s *Server) modelConns() []ModelConn {
	var out []ModelConn
	if s.cfg.AssistantEnabled() {
		a := s.cfg.Assistant
		kind := a.Provider
		if _, ok := kindOf(kind); !ok {
			kind = "compatible"
		}
		out = append(out, ModelConn{ID: envConn, Name: a.Name, Kind: kind, Base: strings.TrimRight(a.Base, "/"), Key: a.Key,
			Models: []string{a.Model}, OwnNetwork: a.Provider == "ollama" || a.Provider == "custom", FromFile: true})
	}
	if s.models != nil {
		out = append(out, s.models.read().Conns...)
	}
	return out
}

// defaultModel is the model a new conversation, the side panel and the
// digest use: the owner's pick, or else the first there is.
func (s *Server) defaultModel() (ModelRef, bool) {
	conns := s.modelConns()
	has := func(r ModelRef) bool {
		return slices.ContainsFunc(conns, func(c ModelConn) bool { return c.ID == r.Conn && slices.Contains(c.Models, r.Model) })
	}
	if s.models != nil {
		if d := s.models.read().Default; has(d) {
			return d, true
		}
	}
	for _, c := range conns {
		if len(c.Models) > 0 {
			return ModelRef{Conn: c.ID, Model: c.Models[0]}, true
		}
	}
	return ModelRef{}, false
}

// hasModel reports whether any model is set up.
func (s *Server) hasModel() bool {
	_, ok := s.defaultModel()
	return ok
}

var errNoModel = errors.New("that model isn't set up any more: pick another")

// clientFor makes the client for a model an owner has offered.
func (s *Server) clientFor(r ModelRef) (*assistant.Client, ModelConn, error) {
	for _, c := range s.modelConns() {
		if c.ID == r.Conn && slices.Contains(c.Models, r.Model) {
			return s.clientOf(c, r.Model), c, nil
		}
	}
	return nil, ModelConn{}, errNoModel
}

func (s *Server) clientOf(c ModelConn, model string) *assistant.Client {
	return &assistant.Client{Base: c.Base, Model: model, Key: c.Key, Local: c.Local(), HTTP: s.modelHTTP}
}

// defaultClient is the default model's client, nil when none is set up.
func (s *Server) defaultClient() (*assistant.Client, ModelConn) {
	r, ok := s.defaultModel()
	if !ok {
		return nil, ModelConn{}
	}
	c, conn, err := s.clientFor(r)
	if err != nil {
		return nil, ModelConn{}
	}
	return c, conn
}

// assistantName is what the panel calls it.
func (s *Server) assistantName() string {
	if n := s.cfg.Assistant.Name; n != "" {
		return n
	}
	return "Assistant"
}
