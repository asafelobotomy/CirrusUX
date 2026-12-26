package gateway

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The local address's password (local.go) is kept as a PBKDF2-SHA256 hash
// in CIRRUS_DATA_DIR/local-password, mode 600: one line,
// pbkdf2-sha256:<iterations>:<salt>:<key>, both base64. The password itself
// is never stored. `cirrusux-gateway -set-password` (and so
// `cirrusux-setup panel-passwd`) writes it; the gateway reads it afresh
// whenever the file changes, and a new password signs everyone out.

const (
	localPasswordFile = "local-password"
	minPasswordLen    = 12
)

// pbkdf2Iter is OWASP's figure for PBKDF2-HMAC-SHA256; tests lower it to
// the least verifyLocalPassword accepts.
var pbkdf2Iter = 600_000

var errNoPassword = errors.New("no password has been set for the local address")

// HashLocalPassword makes the stored form of a password.
func HashLocalPassword(pw string) (string, error) {
	if err := checkNewPassword(pw); err != nil {
		return "", err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, pw, salt, pbkdf2Iter, 32)
	if err != nil {
		return "", err
	}
	b := base64.RawStdEncoding
	return fmt.Sprintf("pbkdf2-sha256:%d:%s:%s", pbkdf2Iter, b.EncodeToString(salt), b.EncodeToString(key)), nil
}

func checkNewPassword(pw string) error {
	switch n := utf8.RuneCountInString(pw); {
	case !utf8.ValidString(pw), strings.ContainsAny(pw, "\r\n\x00"):
		return errors.New("the password must be one line of text")
	case n < minPasswordLen:
		return fmt.Errorf("the password must be at least %d characters", minPasswordLen)
	case len(pw) > 1024:
		return errors.New("the password must be under 1024 bytes")
	}
	return nil
}

// verifyLocalPassword checks a password against its stored form, taking
// the same time whether or not it matches.
func verifyLocalPassword(stored, pw string) bool {
	parts := strings.Split(strings.TrimSpace(stored), ":")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" || len(pw) > 1024 {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 100_000 || iter > 10_000_000 {
		return false
	}
	b := base64.RawStdEncoding
	salt, err1 := b.DecodeString(parts[2])
	want, err2 := b.DecodeString(parts[3])
	if err1 != nil || err2 != nil || len(salt) < 16 || len(want) != 32 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pw, salt, iter, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// passwordTag names one password without giving it away: sessions carry it,
// so a new password ends them.
func passwordTag(stored string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(stored)))
	return hex.EncodeToString(sum[:8])
}

// SetLocalPassword stores a new password in dataDir, readable only by
// this user: run it as the gateway's own user.
func SetLocalPassword(dataDir, pw string) error {
	stored, err := HashLocalPassword(pw)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dataDir, localPasswordFile), []byte(stored+"\n"))
}

// readLocalPassword returns the stored form, or errNoPassword.
func readLocalPassword(path string) (string, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", errNoPassword
	}
	if err != nil {
		return "", err
	}
	s := strings.TrimSpace(string(b))
	if s == "" {
		return "", errNoPassword
	}
	return s, nil
}
