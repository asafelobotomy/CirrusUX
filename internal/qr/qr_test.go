package qr

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

// The hashes are of codes that OpenCV read back correctly, one for each
// kind of version: with and without alignment marks, a version block, and
// a two-byte length.
func TestEncode(t *testing.T) {
	text := "otpauth://totp/CirrusUX:sam?secret=JBSWY3DPEHPK3PXP&issuer=CirrusUX&x=" + strings.Repeat("aB3-", 60)
	for n, want := range map[int]string{5: "e623c9dda52a6efc", 60: "e473bf393be04e26", 120: "e767128c74a595c4", 213: "1b1f5ec46a3cee84"} {
		c, err := Encode(text[:n])
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(fmt.Sprint(c)))
		if got := hex.EncodeToString(sum[:8]); got != want {
			t.Errorf("%d bytes: %s, want %s", n, got, want)
		}
	}
	if _, err := Encode(text[:214]); err == nil {
		t.Error("too long a text was encoded")
	}
	c, _ := Encode("hello")
	if svg := c.SVG(); !strings.HasPrefix(svg, "<svg ") || strings.Contains(svg, "script") {
		t.Error(svg[:40])
	}
}
