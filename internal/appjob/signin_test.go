package appjob

import (
	"context"
	"slices"
	"testing"
)

func TestPullWithASignIn(t *testing.T) {
	var got [][]string
	run := func(_ context.Context, _ func(string), name string, a ...string) error {
		got = append(got, append([]string{name}, a...))
		return nil
	}
	for _, auth := range []string{"", "/run/x"} {
		_ = Docker{Exec: run}.Pull(t.Context(), "ghcr.io/me/app:1.0@sha256:00", auth, nil)
		_ = Podman{Exec: run}.Pull(t.Context(), "ghcr.io/me/app:1.0@sha256:00", auth, nil)
	}
	want := [][]string{
		{"docker", "pull", "ghcr.io/me/app:1.0@sha256:00"}, {"podman", "pull", "ghcr.io/me/app:1.0@sha256:00"},
		{"docker", "--config", "/run/x", "pull", "ghcr.io/me/app:1.0@sha256:00"}, {"podman", "pull", "--authfile", "/run/x/config.json", "ghcr.io/me/app:1.0@sha256:00"},
	}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("%q", got)
	}
	for ref, want := range map[string]string{"ghcr.io/me/app:1.0@sha256:00": "ghcr.io/me/app", "reg.example:5000/app@sha256:00": "reg.example:5000/app", "reg.example:5000/a/b:2": "reg.example:5000/a/b"} {
		if n := imageName(ref); n != want {
			t.Errorf("%s: %s", ref, n)
		}
	}
}
