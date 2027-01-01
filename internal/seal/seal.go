// Package seal keeps secrets locked where they are stored: tokens, keys and
// passwords the server has to use by itself, so can't just keep a hash of.
//
// Each part of CirrusUX (root's helper, the gateway, the agent) has one key
// of its own, which only root and that part can read (keys.go). A secret is
// encrypted with it (AES-256-GCM) together with the secret's name, so one
// can't be put in another's place. A locked secret is one word of text,
//
//	sealed:1:<name>:<base64>
//
// which goes wherever the secret itself would have gone: a JSON field, a
// line of an env file, or a file of its own.
//
// What this is for: a copied data folder, a backup made by another tool, a
// file read or shown by mistake. It is no wall against somebody who is root
// on the running server, since the server itself has to open what it uses.
package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"

	"cirrusux/internal/fsutil"
)

const prefix = "sealed:1:"

// KeySize is the size of a part's key.
const KeySize = 32

var (
	// ErrNoKey: this part has no key, so nothing new may be stored.
	ErrNoKey = errors.New("there is no key to lock secrets with on this machine: run sudo cirrusux-setup apply")
	// ErrLocked: a secret is there, but this key doesn't open it.
	ErrLocked = errors.New("a stored secret can't be opened with this machine's key")
	// ErrPlain: what is there isn't locked, so CirrusUX didn't put it there.
	ErrPlain = errors.New("a stored secret isn't locked, so it isn't used")

	sealedRe = regexp.MustCompile(`sealed:1:([A-Za-z0-9._/@+%-]*):([A-Za-z0-9+/]+=*)`)
	b64      = base64.StdEncoding
)

// Box locks and opens secrets with one part's key. The zero Box has no key:
// it opens nothing and stores nothing.
type Box struct {
	aead cipher.AEAD

	mu sync.Mutex
	// lost are the locked secrets that couldn't be opened, by name.
	lost map[string]string
}

// New is a box with a key.
func New(key []byte) (*Box, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("a key has %d bytes, not %d", KeySize, len(key))
	}
	c, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(c)
	if err != nil {
		return nil, err
	}
	return &Box{aead: g}, nil
}

// Ready reports whether the box has a key.
func (b *Box) Ready() bool { return b != nil && b.aead != nil }

// Sealed reports whether text is a locked secret.
func Sealed(text string) bool { return strings.HasPrefix(text, prefix) }

// Names are the names of the locked secrets in a file's text.
func Names(text string) []string {
	var out []string
	for _, m := range sealedRe.FindAllStringSubmatch(text, -1) {
		name, err := url.PathUnescape(m[1]) // as cleanName wrote it
		if err != nil {
			name = m[1]
		}
		out = append(out, name)
	}
	return out
}

func cleanName(name string) string {
	var out strings.Builder
	for _, c := range []byte(name) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', strings.IndexByte("._/@+-", c) >= 0:
			out.WriteByte(c)
		default:
			fmt.Fprintf(&out, "%%%02X", c)
		}
	}
	return out.String()
}

func bound(name string) []byte { return []byte("cirrusux secret\x00" + name) }

// Seal locks a secret under its name. Nothing ("") stays nothing, except
// where Open failed: then it is the locked text again, so a file written
// while the key is missing still has the secret when the key is back.
func (b *Box) Seal(name, secret string) (string, error) {
	if secret == "" {
		if b == nil {
			return "", nil
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.lost[cleanName(name)], nil
	}
	if !b.Ready() {
		return "", ErrNoKey
	}
	name = cleanName(name)
	b.mu.Lock()
	delete(b.lost, name)
	b.mu.Unlock()
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return prefix + name + ":" + b64.EncodeToString(b.aead.Seal(nonce, nonce, []byte(secret), bound(name))), nil
}

// Lost are the names of the secrets that couldn't be opened, sorted.
func (b *Box) Lost() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Sorted(maps.Keys(b.lost))
}

// Open is the secret in text, which must be locked. Nothing ("") is nothing.
func (b *Box) Open(name, text string) (string, error) {
	s, err := b.openText(name, text)
	if err != nil && b != nil && Sealed(text) {
		b.mu.Lock()
		if b.lost == nil {
			b.lost = map[string]string{}
		}
		b.lost[cleanName(name)] = text
		b.mu.Unlock()
	}
	return s, err
}

func (b *Box) openText(name, text string) (string, error) {
	if text == "" {
		return "", nil
	}
	if !Sealed(text) {
		return "", fmt.Errorf("%s: %w", name, ErrPlain)
	}
	m := sealedRe.FindStringSubmatch(text)
	if m == nil || m[0] != text {
		return "", fmt.Errorf("%s: it is damaged", name)
	}
	if m[1] != cleanName(name) {
		return "", fmt.Errorf("%s: another secret is in its place", name)
	}
	return b.open(m)
}

func (b *Box) open(m []string) (string, error) {
	if !b.Ready() {
		return "", fmt.Errorf("%s: %w", m[1], ErrNoKey)
	}
	raw, err := b64.DecodeString(m[2])
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", fmt.Errorf("%s: it is damaged", m[1])
	}
	n := b.aead.NonceSize()
	out, err := b.aead.Open(nil, raw[:n], raw[n:], bound(m[1]))
	if err != nil {
		return "", fmt.Errorf("%s: %w", m[1], ErrLocked)
	}
	return string(out), nil
}

// WriteFile stores a secret locked in a file of its own, mode 0600.
func (b *Box) WriteFile(path, name string, secret []byte) error {
	if len(secret) == 0 {
		return fmt.Errorf("%s: there is nothing to store", name)
	}
	text, err := b.Seal(name, string(secret))
	if err != nil {
		return err
	}
	return fsutil.WriteFile(path, []byte(text), 0o600)
}

// ReadFile opens a secret that has a file of its own.
func (b *Box) ReadFile(path, name string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s, err := b.Open(name, strings.TrimSpace(string(raw)))
	return []byte(s), err
}
