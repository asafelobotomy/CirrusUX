package deps

import (
	"slices"
	"testing"
)

func TestChanges(t *testing.T) {
	was := []Package{{"npm", "a", "1.0.0"}, {"npm", "b", "1.0.0"}, {"npm", "b", "2.0.0"}, {"npm", "gone", "1.0.0"}, {"npm", "same", "1.0.0"}}
	is := []Package{{"npm", "a", "1.1.0"}, {"npm", "b", "2.0.0"}, {"npm", "new", "3.0.0"}, {"npm", "same", "1.0.0"}}
	want := []Change{{"a", "1.0.0", "1.1.0"}, {"b", "1.0.0, 2.0.0", "2.0.0"}, {"gone", "1.0.0", ""}, {"new", "", "3.0.0"}}
	if got := Changes(was, is); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
