package appjob

import (
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// shapes are a secret as a log may hold it besides itself: in hex, and in
// base64. In base64 it looks different by where it starts in what was
// encoded (after "user:", say), so each of the three ways is there, without
// the ends that depend on its neighbours.
func shapes(secret string) []string {
	h := hex.EncodeToString([]byte(secret))
	out := []string{h, strings.ToUpper(h)}
	for lead := range 3 {
		for _, enc := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
			b := enc.EncodeToString([]byte(strings.Repeat("\x00", lead) + secret))
			// The first characters hold the bytes before it, the last one
			// may hold bits of the byte after it.
			b = b[(lead*8+5)/6:]
			if (lead+len(secret))%3 != 0 {
				b = b[:len(b)-1]
			}
			if len(b) >= 8 {
				out = append(out, b)
			}
		}
	}
	return out
}
