package main

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeKeys struct {
	has    map[string]string
	locked bool
	deaf   bool // it says yes and keeps nothing
}

func (f *fakeKeys) get(a string) (string, error) {
	if k, ok := f.has[a]; ok && !f.locked {
		return k, nil
	}
	return "", errors.New("it is locked")
}

func (f *fakeKeys) set(a, k string) error {
	if f.locked {
		return errors.New("it is locked")
	}
	if !f.deaf {
		f.has[a] = k
	}
	return nil
}

func (f *fakeKeys) remove(a string) error { delete(f.has, a); return nil }

// fileKeys is a password store in a folder, for the tests in which git
// starts this program again.
type fileKeys string

func (f fileKeys) path(a string) string { return filepath.Join(string(f), "store-"+url.QueryEscape(a)) }
func (f fileKeys) get(a string) (string, error) {
	b, err := os.ReadFile(f.path(a))
	return string(b), err
}
func (f fileKeys) set(a, k string) error { return os.WriteFile(f.path(a), []byte(k), 0o600) }
func (f fileKeys) remove(a string) error { return os.Remove(f.path(a)) }

func TestPasswordStore(t *testing.T) {
	r := newRig(t)
	f := &fakeKeys{has: map[string]string{}}
	r.keys = f
	inFile := func() bool {
		b, err := os.ReadFile(filepath.Join(r.dir, "cirrusux", "config.json"))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Contains(string(b), "cxl_")
	}
	r.login()
	if len(f.has) != 1 || inFile() {
		t.Fatalf("kept: %d, in the file: %v", len(f.has), inFile())
	}
	r.want(r.run("", "repos"), 0, "", "None.")
	// Signing in again ends the key before.
	r.login()
	if _, body := r.owner("GET", r.URL+"/api/cli", nil); strings.Count(body, `"laptop"`) != 1 {
		t.Errorf("keys: %s", body)
	}
	f.locked = true
	r.want(r.run("", "repos"), exitSignin, "", "it is locked. Run cirrusux login")
	f.locked = false
	// Without a store that keeps things no key is made or written.
	file := filepath.Join(r.dir, "cirrusux", "config.json")
	was, _ := os.ReadFile(file)
	for _, broken := range []keyStore{nil, &fakeKeys{has: map[string]string{}, deaf: true}, &fakeKeys{has: map[string]string{}, locked: true}} {
		r.keys = broken
		r.want(r.run("y\n", "login", r.URL, "--name", "other"), exitSignin, "", "CIRRUSUX_TOKEN")
		if b, _ := os.ReadFile(file); string(b) != string(was) {
			t.Error("login changed the settings")
		}
	}
	if _, body := r.owner("GET", r.URL+"/api/cli", nil); strings.Contains(body, `"other"`) {
		t.Errorf("a key was made with nowhere to go: %s", body)
	}
	r.keys = f
	// One that an earlier version left in the file moves.
	key := f.has[r.URL]
	host := strings.TrimPrefix(r.URL, "https://")
	left := strings.Replace(string(was), `"keep": "system"`, `"key": "`+key+`"`, 1)
	if left == string(was) {
		t.Fatalf("settings: %s", was)
	}
	os.WriteFile(file, []byte(left), 0o600)
	f.locked = true
	r.want(r.run("", "repos"), 0, "", "Warning: your key for "+host+" is unencrypted")
	f.locked, f.has = false, map[string]string{}
	r.want(r.run("", "repos"), 0, "", "None.")
	if inFile() || f.has[r.URL] != key {
		t.Error("the key stayed in the file")
	}
	r.want(r.run("", "repos"), 0, "", "None.")
	r.login()
	r.want(r.run("", "logout"), 0, "", "Signed out")
	if len(f.has) != 0 {
		t.Error("logout left the key")
	}
}

// TestSystemStore uses this computer's own store, so only when asked.
func TestSystemStore(t *testing.T) {
	k := systemKeys()
	if os.Getenv("CIRRUSUX_TEST_KEYS") == "" || k == nil {
		t.Skip("CIRRUSUX_TEST_KEYS isn't set, or there is no password store")
	}
	const at = "https://keys-test.example.com:8443"
	for _, key := range []string{"cxl_first-A_1", "cxl_second-B_2"} {
		if err := k.set(at, key); err != nil {
			t.Fatal(err)
		}
		if got, err := k.get(at); err != nil || got != key {
			t.Errorf("got %q %v", got, err)
		}
	}
	if err := k.remove(at); err != nil {
		t.Error(err)
	}
	if got, err := k.get(at); err == nil && got != "" {
		t.Errorf("it is still there: %q", got)
	}
}
