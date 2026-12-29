package main

import "testing"

// A job's last line counts in words: never "1 package update(s)".
func TestPackageUpdatesInWords(t *testing.T) {
	for n, want := range map[int]string{0: "0 package updates", 1: "1 package update", 12: "12 package updates"} {
		if got := packageUpdates(n); got != want {
			t.Errorf("packageUpdates(%d) = %q, want %q", n, got, want)
		}
	}
}
