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

// The two-step secret is never plain in the file, and a
// file it can't be opened in lets nobody skip the second step.
func TestTwoStepSecretLocked(t *testing.T) {
	file := filepath.Join(t.TempDir(), "people.json")
	secret := NewSecret()
	must(t, Load(file, box, nil, false).Add(Person{ID: "ana", Name: "Ana", Role: Owner, Tailscale: "ana@example.com", TOTP: &TOTP{Secret: secret}}))
	raw, _ := os.ReadFile(file)
	if strings.Contains(string(raw), secret) || !strings.Contains(string(raw), "sealed:1:two-step/ana:") {
		t.Fatalf("on disk: %s", raw)
	}
	if st := Load(file, box, nil, false); st.Broken() != nil || st.d.People[0].TOTP.Secret != secret {
		t.Fatalf("%v, %+v", st.Broken(), st.d.People)
	}
	if st := Load(file, newBox(2), nil, false); st.Broken() == nil {
		t.Error("another key: the accounts were used without the second step")
	}
}
