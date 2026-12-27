package people

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/seal"
)

var box = newBox(1)

func newBox(b byte) *seal.Box {
	x, err := seal.New(bytes.Repeat([]byte{b}, seal.KeySize))
	if err != nil {
		panic(err)
	}
	return x
}

// The two-step secret is never plain in the file, also one from before, and
// a file it can't be opened in lets nobody skip the second step.
func TestTwoStepSecretLocked(t *testing.T) {
	file := filepath.Join(t.TempDir(), "people.json")
	secret := NewSecret()
	old := `{"people":[{"id":"ana","name":"Ana","role":"owner","tailscale":"ana@example.com","totp":{"secret":"` + secret + `"}}],"rules":{}}`
	if err := os.WriteFile(file, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		st := Load(file, box, nil, false)
		if st.Broken() != nil || st.d.People[0].TOTP.Secret != secret {
			t.Fatalf("%v, %+v", st.Broken(), st.d.People)
		}
		if raw, _ := os.ReadFile(file); strings.Contains(string(raw), secret) || !strings.Contains(string(raw), "sealed:1:two-step/ana:") {
			t.Fatalf("on disk: %s", raw)
		}
	}
	if st := Load(file, newBox(2), nil, false); st.Broken() == nil {
		t.Error("another key: the accounts were used without the second step")
	}
}
