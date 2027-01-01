package registry

import "testing"

func TestOlder(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.27.5-alpine", "1.28-alpine", true},
		{"1.27", "1.28.1", true},
		{"1.27.5", "1.28.0-alpine", true},
		{"v1.9.0", "1.10.0", true},
		{"1.28-alpine", "1.27.5-alpine", false},
		{"1.28", "1.28.3", false},
		{"1.28.3", "1.28", false},
		{"7.1.2-ls4", "7.1.2-ls329", false}, // another build of the same version
		{"stable", "1.28", false},
		{"1.28", "stable", false},
	} {
		if got := Older(c.a, c.b); got != c.want {
			t.Errorf("Older(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
