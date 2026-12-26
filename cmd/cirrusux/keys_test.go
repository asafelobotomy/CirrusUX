package main

import (
	"errors"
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
	r.want(r.run("y\n", "login", r.URL, "--name", "laptop", "--in-file"), 0, "", "Signed in")
	if len(f.has) != 0 || !inFile() {
		t.Errorf("--in-file kept it: %d, in the file: %v", len(f.has), inFile())
	}
	r.want(r.run("", "repos"), 0, "", "")
	f.deaf = true
	r.login()
	if !inFile() {
		t.Error("the key was lost by a store that keeps nothing")
	}
	f.deaf = false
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
