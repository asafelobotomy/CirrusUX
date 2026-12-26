package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"cirrusux/internal/hostsetup"
)

// setupMachine points the setup commands at a scratch machine.
func setupMachine(t *testing.T, env string) string {
	t.Helper()
	dir := t.TempDir()
	c, w, l, o := hostConfig, setupWindow, setupLock, ownerCheck
	t.Cleanup(func() { hostConfig, setupWindow, setupLock, ownerCheck = c, w, l, o })
	hostConfig, setupWindow, setupLock = filepath.Join(dir, "host.env"), filepath.Join(dir, "window"), filepath.Join(dir, "lock")
	ownerCheck = func(*os.File) error { return nil }
	if env != "" {
		if err := os.WriteFile(hostConfig, []byte(env), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func packed(t *testing.T, s hostsetup.Settings) string {
	t.Helper()
	w, err := s.Encode()
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestSetupArgs(t *testing.T) {
	thirty := 30
	good := packed(t, hostsetup.Settings{Sleep: &thirty})
	if !validArgs([]string{"setup-apply", "aaaa1111", good}) {
		t.Error("good settings refused")
	}
	for _, a := range [][]string{{"setup-apply"}, {"setup-apply", "aaaa1111"}, {"setup-apply", "../x", good}, {"setup-apply", "aaaa1111", "SLEEP_IDLE_MIN=1"},
		{"setup-apply", "aaaa1111", good, "x"}, {"tailscale-signin"}, {"tailscale-signin", "x y"}, {"setup-status", "x"}, {"av-run", "x"}} {
		if validArgs(a) {
			t.Errorf("%q accepted", a)
		}
	}
}

// Without the window a page can't be switched on, nor Tailscale signed in
// to: whoever holds the agent's or the gateway's account gains nothing.
func TestSetupNeedsTheWindow(t *testing.T) {
	setupMachine(t, "CIRRUS_ROLE=single\n")
	on := packed(t, hostsetup.Settings{Pages: &[]string{"accounts"}})
	if _, err := checkSetup(on); err == nil {
		t.Error("a page switched on with no window")
	}
	if _, err := tailscaleSignin(t.Context(), "aaaa1111"); err == nil {
		t.Error("Tailscale sign-in with no window")
	}
	if err := os.WriteFile(setupWindow, []byte(strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := checkSetup(on); err != nil {
		t.Errorf("refused in the window: %v", err)
	}
	// A window someone other than root could have written doesn't count.
	ownerCheck = rootOnly
	if os.Getuid() == 0 {
		_ = os.Chmod(setupWindow, 0o666)
	}
	if openWindow() != nil {
		t.Error("a window that isn't root's own counts")
	}
}

func TestSetupStatusWithoutHostEnv(t *testing.T) {
	setupMachine(t, "")
	st, err := setupStatus()
	if err != nil || st.Managed {
		t.Errorf("got %+v, %v", st, err)
	}
}

func TestSettingsArgs(t *testing.T) {
	never := 0
	got := settingsArgs(hostsetup.Settings{Sleep: &never, Scan: "off", Finish: true})
	if want := []string{"settings", "--finish", "SLEEP_IDLE_MIN=0", "SEC_AV_SCHEDULE=off"}; !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestOneSetupAtATime(t *testing.T) {
	setupMachine(t, "")
	release, err := oneSetup()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := oneSetup(); err == nil {
		t.Error("two at once")
	}
	release()
	again, err := oneSetup()
	if err != nil {
		t.Fatalf("not released: %v", err)
	}
	again()
}

// Only a plain https link is passed on to the panel.
func TestSigninStep(t *testing.T) {
	link := "https://login.tailscale.com/a/1b2c3d4e5f"
	if _, d := signinStep(tailscaleState{BackendState: "NeedsLogin", AuthURL: link}); d != link {
		t.Errorf("link: %q", d)
	}
	for _, u := range []string{"", "http://login.tailscale.com/a/1", "javascript:alert(1)", "https://x.example/a?b=<script>", "https://x.example/a b"} {
		if step, d := signinStep(tailscaleState{BackendState: "NeedsLogin", AuthURL: u}); step != "" || d != "" {
			t.Errorf("%q passed on", u)
		}
	}
	if step, d := signinStep(tailscaleState{BackendState: "Running", AuthURL: link}); step == "" || d != "" {
		t.Errorf("running: %q %q", step, d)
	}
}
