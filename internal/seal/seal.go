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
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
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

	sealedRe = regexp.MustCompile(`sealed:1:([A-Za-z0-9._/@+%-]*):([A-Za-z0-9+/]+=*)`)
	b64      = base64.StdEncoding
)

// Box locks and opens secrets with one part's key. The zero Box has no key:
// it still reads secrets that were stored plain, and lets those be written
// back as they were, but locks and stores nothing new.
type Box struct {
	aead cipher.AEAD

	mu sync.Mutex
	// plain are the hashes of secrets read unlocked while there is no key.
	plain map[[32]byte]bool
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
		if b != nil {
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.plain[sha256.Sum256([]byte(secret))] {
				return secret, nil // it was there like this already
			}
		}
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

// Open is the secret in text, which may also be one that was never locked.
func (b *Box) Open(name, text string) (string, error) {
	s, err := b.openText(name, text)
	if err != nil && b != nil {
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
	if !Sealed(text) {
		if !b.Ready() && b != nil && text != "" {
			b.mu.Lock()
			if b.plain == nil {
				b.plain = map[[32]byte]bool{}
			}
			b.plain[sha256.Sum256([]byte(text))] = true
			b.mu.Unlock()
		}
		return text, nil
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

// ReadFile opens a secret that has a file of its own. One that was stored
// plain is locked where it is.
func (b *Box) ReadFile(path, name string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !Sealed(string(raw)) {
		if b.Ready() && len(raw) > 0 {
			if err := b.WriteFile(path, name, raw); err != nil {
				return nil, fmt.Errorf("locking %s: %w", path, err)
			}
			return raw, nil
		}
		_, err := b.Open(name, string(raw))
		return raw, err
	}
	s, err := b.Open(name, strings.TrimSpace(string(raw)))
	return []byte(s), err
}

// OpenAll replaces every locked secret in text by what write makes of it,
// for a release that can't read them (keys.go).
func (b *Box) OpenAll(text string, write func(secret string) string) (string, error) {
	var bad error
	out := sealedRe.ReplaceAllStringFunc(text, func(s string) string {
		v, err := b.open(sealedRe.FindStringSubmatch(s))
		if err != nil {
			bad = errors.Join(bad, err)
			return s
		}
		return write(v)
	})
	return out, bad
}
