package store

import (
	"strings"
	"testing"
	"time"
)

// An app's envelope is signed with the same key and has an index's header,
// but it is not an index: served as one it would empty the catalogue.
func TestAppFileIsNoIndex(t *testing.T) {
	key, sec, _ := GenerateKey("extra", nil)
	src := Source{Name: "extra", Keys: []Key{key}}
	now := time.Now()
	def := []byte(`{"id":"box","name":"Box","description":"A box.","group":"Tools","image":"docker.io/library/box","tag":"1.0.0","digest":"sha256:` + strings.Repeat("a", 64) + `","ports":[{"name":"web","container":80,"host":8080}],"volumes":[]}`)
	env, _, err := SealApp("extra", 4, now.Add(time.Hour), def)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.OpenApp("box", Signed{Data: env, Sig: string(sec.Sign(env))}, now, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := src.OpenIndex(Signed{Data: env, Sig: string(sec.Sign(env))}, now, 0); err == nil || !strings.Contains(err.Error(), "not an index") {
		t.Errorf("an app's file as the index: %v", err)
	}
	for _, body := range []string{`{"source":"extra","serial":4,"expires":"2999-01-01T00:00:00Z"}`, `{"source":"extra","serial":4,"expires":"2999-01-01T00:00:00Z","apps":null}`} {
		if _, err := src.OpenIndex(Signed{Data: []byte(body), Sig: string(sec.Sign([]byte(body)))}, now, 0); err == nil {
			t.Errorf("an index without apps: %s", body)
		}
	}
	empty := []byte(`{"source":"extra","serial":4,"expires":"2999-01-01T00:00:00Z","apps":[]}`)
	if _, err := src.OpenIndex(Signed{Data: empty, Sig: string(sec.Sign(empty))}, now, 0); err != nil {
		t.Errorf("an index with an empty list: %v", err)
	}
}
