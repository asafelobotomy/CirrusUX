package build

import (
	"strings"
	"testing"
)

func TestImagesSetting(t *testing.T) {
	const steps = "steps:\n  - name: test\n    image: alpine:3\n    commands:\n      - true\n"
	for text, want := range map[string]string{"": "", "images: kept\n": "", "images: fresh\n": ImagesFresh} {
		p, err := Parse([]byte(text + steps))
		if err != nil || p.Images != want {
			t.Errorf("%q: %q %v", text, p.Images, err)
		}
	}
	if _, err := Parse([]byte("images: always\n" + steps)); err == nil || !strings.Contains(err.Error(), "images: fresh") {
		t.Errorf("images: always: %v", err)
	}
	p, _ := Parse([]byte(steps))
	p.Images = "sometimes"
	if err := p.Validate(); err == nil {
		t.Error("a request with an unknown images setting passed")
	}
}
