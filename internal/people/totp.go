package people

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// TOTP is a person's two-step verification: the secret their authenticator
// app shares, and codes for when the app is lost (RFC 6238 with the
// settings every app knows: SHA-1, 6 digits, 30 seconds).
type TOTP struct {
	Secret string `json:"secret"`
	// Last is the newest 30-second step a code was accepted for: a code
	// works once, even within its own half minute.
	Last int64 `json:"last"`
	// Recovery are SHA-256 hashes of the unused recovery codes.
	Recovery []string `json:"recovery"`
}

const (
	step          = 30
	RecoveryCodes = 8
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func NewSecret() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return b32.EncodeToString(b)
}

// URI is what an authenticator app reads from the QR code.
func URI(secret, issuer, id string) string {
	return "otpauth://totp/" + url.PathEscape(issuer+":"+id) + "?secret=" + secret + "&issuer=" + url.QueryEscape(issuer)
}

// leastSecret is the shortest secret codes are taken from, in bytes (RFC
// 4226 asks for 128 bits): a shorter one, or none at all, could be guessed.
const leastSecret = 16

func codeAt(secret string, n int64) string {
	key, err := b32.DecodeString(secret)
	if err != nil || len(key) < leastSecret {
		return ""
	}
	h := hmac.New(sha1.New, key)
	_ = binary.Write(h, binary.BigEndian, n)
	sum := h.Sum(nil)
	at := sum[len(sum)-1] & 0xf
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[at:])&0x7fffffff)%1_000_000)
}

// CheckCode finds the step a code is for, one either side of now being
// close enough, and later than last. It returns 0 when there is none.
func CheckCode(secret, code string, last int64, now time.Time) int64 {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	found := int64(0)
	if len(code) != 6 {
		return 0
	}
	for n := now.Unix()/step - 1; n <= now.Unix()/step+1; n++ {
		want := codeAt(secret, n)
		if want != "" && subtle.ConstantTimeCompare([]byte(code), []byte(want)) == 1 && n > last {
			found = n
		}
	}
	return found
}

const codeLetters = "abcdefghjkmnpqrstuvwxyz23456789"

// NewRecoveryCodes are codes such as 7kq2-m4xp-w3t9, and their hashes.
func NewRecoveryCodes() (codes, hashes []string) {
	for range RecoveryCodes {
		var b strings.Builder
		for b.Len() < 14 {
			if b.Len()%5 == 4 {
				b.WriteByte('-')
				continue
			}
			var r [1]byte
			_, _ = rand.Read(r[:])
			if int(r[0]) < 256/len(codeLetters)*len(codeLetters) {
				b.WriteByte(codeLetters[int(r[0])%len(codeLetters)])
			}
		}
		codes, hashes = append(codes, b.String()), append(hashes, hashCode(b.String()))
	}
	return codes, hashes
}

func hashCode(c string) string {
	c = strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' {
			return -1
		}
		return r
	}, strings.ToLower(strings.TrimSpace(c)))
	sum := sha256.Sum256([]byte(c))
	return hex.EncodeToString(sum[:])
}

// use accepts a code from the app or a recovery code, once each.
func (t *TOTP) use(code string, now time.Time) bool {
	if n := CheckCode(t.Secret, code, t.Last, now); n > 0 {
		t.Last = n
		return true
	}
	h := []byte(hashCode(code))
	for i, r := range t.Recovery {
		if subtle.ConstantTimeCompare(h, []byte(r)) == 1 {
			t.Recovery = append(t.Recovery[:i:i], t.Recovery[i+1:]...)
			return true
		}
	}
	return false
}
