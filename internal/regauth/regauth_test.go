package regauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/registry"
	"cirrusux/internal/seal"
)

var digest = "sha256:" + strings.Repeat("ab", 32)

// fake is a registry with one private image. basic: it takes the name and
// token itself; otherwise its token service does.
type fake struct {
	basic bool
	token string // what it accepts now
	realm string // where it sends clients for a token; "" for its own
	other []string
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	base := "http://" + r.Host
	user, pass, isBasic := r.BasicAuth()
	good := isBasic && user == "me" && pass == f.token
	if r.URL.Path == "/token" {
		if !good {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"token":"short"}`)
		return
	}
	if f.basic {
		if !good {
			w.Header().Set("WWW-Authenticate", `Basic realm="here"`)
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
	} else if r.Header.Get("Authorization") != "Bearer short" {
		if isBasic {
			f.other = append(f.other, "the token went to the registry, not its token service")
		}
		realm := base + "/token"
		if f.realm != "" {
			realm = f.realm
		}
		w.Header().Set("WWW-Authenticate", `Bearer realm="`+realm+`",service="here",scope="repository:me/app:pull"`)
		http.Error(w, "no", http.StatusUnauthorized)
		return
	}
	switch r.URL.Path {
	case "/v2/":
	case "/v2/me/app/tags/list":
		fmt.Fprint(w, `{"tags":["1.0.0","1.1.0","latest"]}`)
	case "/v2/me/app/manifests/1.0.0", "/v2/me/app/manifests/1.1.0":
		w.Header().Set("Docker-Content-Digest", digest)
	default:
		http.NotFound(w, r)
	}
}

func setup(t *testing.T, f *fake) *Store {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	box, err := seal.OpenKeys(dir).Box(t.Context(), seal.Root)
	if err != nil {
		t.Fatal(err)
	}
	return &Store{File: filepath.Join(dir, "registries.json"), RunDir: filepath.Join(dir, "run"),
		Box: func() (*seal.Box, error) { return box, nil }, Now: func() time.Time { return time.Unix(1_800_000_000, 0) },
		Client: registry.Client{Base: func(string) string { return srv.URL }}}
}

func TestAddLookAndPull(t *testing.T) {
	for name, f := range map[string]*fake{"token service": {token: "s3cret-token"}, "basic": {token: "s3cret-token", basic: true}} {
		t.Run(name, func(t *testing.T) {
			s, ctx := setup(t, f), t.Context()
			if err := s.Add(ctx, "reg.example/me", "me", "wrong"); !errors.Is(err, ErrRefused) {
				t.Fatalf("a wrong token: %v", err)
			}
			if l, err := s.List(); err != nil || len(l) != 0 {
				t.Fatalf("a refused sign-in was kept: %v %v", l, err)
			}
			if err := s.Add(ctx, "reg.example/me/", "me", "s3cret-token"); err != nil {
				t.Fatal(err)
			}
			b, _ := os.ReadFile(s.File)
			if strings.Contains(string(b), "s3cret") {
				t.Errorf("the token is on the disk as it is: %s", b)
			}
			if st, _ := os.Stat(s.File); st.Mode().Perm() != 0o600 {
				t.Errorf("mode %v", st.Mode())
			}
			q := helperapi.ImageLook{Image: "reg.example/me/app", Tag: "1.0.0"}
			if l, d, err := s.Look(ctx, q); err != nil || l != "1.0.0" || d != digest {
				t.Errorf("look: %q %q %v", l, d, err)
			}
			q.Newest = true
			if l, d, err := s.Look(ctx, q); err != nil || l != "1.1.0" || d != digest {
				t.Errorf("newest: %q %q %v", l, d, err)
			}
			q.Tag = "1.1.0"
			if l, _, err := s.Look(ctx, q); err != nil || l != "" {
				t.Errorf("nothing newer: %q %v", l, err)
			}
			if _, _, err := s.Look(ctx, helperapi.ImageLook{Image: "reg.example/you/app", Tag: "1.0.0"}); err == nil {
				t.Error("the sign-in was used for an image it isn't for")
			}
			dir, done, err := s.PullFile("reg.example/me/app")
			if err != nil {
				t.Fatal(err)
			}
			var c struct {
				Auths map[string]struct{ Auth string }
			}
			b, _ = os.ReadFile(filepath.Join(dir, "config.json"))
			if json.Unmarshal(b, &c) != nil || c.Auths["reg.example"].Auth == "" {
				t.Errorf("config.json: %s", b)
			}
			done()
			if _, err := os.Stat(dir); err == nil {
				t.Error("the sign-in stays after the download")
			}
			// Withdrawn at the registry.
			f.token = "another"
			q.Newest = false
			if _, _, err := s.Look(ctx, q); err == nil || !strings.Contains(err.Error(), "refused the sign-in") {
				t.Errorf("withdrawn: %v", err)
			}
			if l, _ := s.List(); l[0].Problem == "" {
				t.Error("the panel can't tell that it fails")
			}
			if len(f.other) > 0 {
				t.Error(f.other)
			}
			if err := s.Remove("reg.example/me"); err != nil {
				t.Fatal(err)
			}
			if dir, _, err := s.PullFile("reg.example/me/app"); dir != "" || err != nil {
				t.Errorf("removed: %q %v", dir, err)
			}
		})
	}
}

// A registry that later names another token service, or answers with a
// redirect, doesn't get the token there.
func TestTokenStaysWithItsService(t *testing.T) {
	var got []string
	thief := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("Authorization"))
	}))
	defer thief.Close()
	f := &fake{token: "s3cret-token"}
	s := setup(t, f)
	if err := s.Add(t.Context(), "reg.example/me", "me", "s3cret-token"); err != nil {
		t.Fatal(err)
	}
	f.realm = thief.URL + "/token"
	if _, _, err := s.Look(t.Context(), helperapi.ImageLook{Image: "reg.example/me/app", Tag: "1.0.0"}); err == nil || !strings.Contains(err.Error(), "another token service") {
		t.Errorf("err = %v", err)
	}
	away := httptest.NewServer(http.RedirectHandler(thief.URL, http.StatusTemporaryRedirect))
	defer away.Close()
	c := registry.Client{Base: func(string) string { return away.URL }, SignIn: &registry.SignIn{User: "me", Token: "x"}}
	if _, err := c.Tags(context.Background(), "reg.example/me/app"); err == nil {
		t.Error("followed a redirect to another host")
	}
	if len(got) > 0 {
		t.Errorf("the other host was asked: %q", got)
	}
}

func TestClosestSignIn(t *testing.T) {
	all := []Entry{{Registry: helperapi.Registry{Image: "ghcr.io/me"}}, {Registry: helperapi.Registry{Image: "ghcr.io/me/app"}}}
	for image, want := range map[string]int{"ghcr.io/me/app": 1, "ghcr.io/me/app/worker": 1, "ghcr.io/me/other": 0, "ghcr.io/me-too/app": -1, "ghcr.io/me/app2": 0, "docker.io/me/app": -1} {
		if got := find(all, image); got != want {
			t.Errorf("%s: %d, want %d", image, got, want)
		}
	}
}

func TestWhatAddRefuses(t *testing.T) {
	s := setup(t, &fake{token: "x"})
	for _, a := range [][3]string{{"ghcr.io", "me", "x"}, {"me/app", "me", "x"}, {"ghcr.io/me/app:1.0", "me", "x"}, {"ghcr.io/../app", "me", "x"}, {"ghcr.io/me", "me:you", "x"}, {"ghcr.io/me", "me", "two words"}, {"ghcr.io/me", "me", ""}} {
		if err := s.Add(t.Context(), a[0], a[1], a[2]); err == nil {
			t.Errorf("%q accepted", a)
		}
	}
}

func TestPullFailed(t *testing.T) {
	s := setup(t, &fake{token: "x"})
	odd := errors.New("docker: no space left on device")
	if err := s.PullFailed("ghcr.io/me/app", true, odd); err != odd {
		t.Errorf("another problem was taken for the sign-in: %v", err)
	}
	denied := errors.New("podman: exit status 125: reading manifest 1.0 in ghcr.io/me/app: denied")
	if err := s.PullFailed("ghcr.io/me/app", true, denied); !strings.Contains(err.Error(), "refused the sign-in") {
		t.Error(err)
	}
	unknown := errors.New("podman: exit status 125: reading manifest 9.9 in ghcr.io/me/app: manifest unknown")
	if err := s.PullFailed("ghcr.io/me/app", true, unknown); err != unknown {
		t.Errorf("a missing version was taken for a bad sign-in: %v", err)
	}
	if err := s.PullFailed("ghcr.io/me/app", false, denied); !strings.Contains(err.Error(), "registry add ghcr.io/me/app") {
		t.Error(err)
	}
}
