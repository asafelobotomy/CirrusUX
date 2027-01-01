package appjob

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func picard(job, action string) Request { return Request{Job: job, Action: action, App: "picard"} }

func installPicard(t *testing.T, e *Env, media, job string) {
	t.Helper()
	r := picard(job, "install")
	r.Options.Media = map[string]string{"music": media + "/music"}
	if err := e.Run(context.Background(), r); err != nil {
		t.Fatal(err)
	}
}

// The password is given out once, also after an update and a restart of the
// helper; a new install and a new password are each shown once again.
func TestLoginShownOnce(t *testing.T) {
	e, rt, media := testEnv(t)
	ctx := context.Background()
	installPicard(t, e, media, "aaaa0001")
	user, first, err := e.ShowLogin("picard")
	if err != nil || user != "admin" || len(first) != 24 || envOf(rt.last, "WEB_AUTHENTICATION_PASSWORD") != first {
		t.Fatalf("%q %q %v", user, first, err)
	}
	if _, p, err := e.ShowLogin("picard"); !errors.Is(err, ErrShown) || p != "" {
		t.Fatalf("shown twice: %q %v", p, err)
	}
	if raw, _ := os.ReadFile(e.secretsFile("picard")); strings.Contains(string(raw), first) {
		t.Error("stored in the open")
	}

	// A new one replaces it, and is shown once.
	if err := e.Run(ctx, picard("aaaa0002", "password")); err != nil {
		t.Fatal(err)
	}
	_, second, err := e.ShowLogin("picard")
	if err != nil || second == first || envOf(rt.last, "WEB_AUTHENTICATION_PASSWORD") != second {
		t.Fatalf("new password: %q %v", second, err)
	}

	// One that doesn't start goes back, and isn't shown again.
	healthy := e.Healthy
	e.Healthy, e.HealthTimeout = func(context.Context, string) error { return errors.New("502") }, 50*time.Millisecond
	if err := e.Run(ctx, picard("aaaa0003", "password")); err == nil || !strings.Contains(err.Error(), "back on its old one") {
		t.Fatalf("failed change: %v", err)
	}
	if got := envOf(rt.last, "WEB_AUTHENTICATION_PASSWORD"); got != second {
		t.Errorf("went back to %q", got)
	}
	if _, _, err := e.ShowLogin("picard"); !errors.Is(err, ErrShown) {
		t.Errorf("after going back: %v", err)
	}
	e.Healthy = healthy

	if err := e.Run(ctx, picard("aaaa0004", "remove")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.ShowLogin("picard"); err == nil {
		t.Error("shown for a removed app")
	}
	if left, _ := e.VaultSecrets(); len(left) != 0 {
		t.Errorf("kept after the removal: %+v", left)
	}
	installPicard(t, e, media, "aaaa0005")
	if _, third, err := e.ShowLogin("picard"); err != nil || third == second {
		t.Errorf("installed again: %q %v", third, err)
	}
}

// Nothing but a login's password is ever given out, and not during a job.
func TestShowLoginRefuses(t *testing.T) {
	e, _, media := testEnv(t)
	if err := e.Run(context.Background(), navidrome(media)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.ShowLogin("navidrome"); err == nil {
		t.Error("an app without a login")
	}
	if err := e.Run(context.Background(), Request{Job: "aaaa0002", Action: "password", App: "navidrome"}); err == nil {
		t.Error("a new password for an app without a login")
	}
	installPicard(t, e, media, "aaaa0003")
	unlock, err := e.tryLockApp("picard")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.ShowLogin("picard"); err == nil || !strings.Contains(err.Error(), "being changed") {
		t.Errorf("during a job: %v", err)
	}
	unlock()
	if _, _, err := e.ShowLogin("picard"); err != nil {
		t.Error(err)
	}
}

func TestVaultSecretsAndMask(t *testing.T) {
	e, rt, media := testEnv(t)
	installPicard(t, e, media, "aaaa0001")
	password := envOf(rt.last, "WEB_AUTHENTICATION_PASSWORD")
	list, err := e.VaultSecrets()
	if err != nil || len(list) != 1 || !list[0].Login || list[0].User != "admin" || list[0].Shown != nil || list[0].Made == nil || list[0].Removed {
		t.Fatalf("%+v %v", list, err)
	}
	for _, box := range []string{"picard", "picard.helper"} {
		got, err := e.MaskSecrets(box, strings.NewReader("+ echo "+password+"\nready\n"))
		if err != nil || got != "+ echo ********\nready\n" {
			t.Errorf("%s: %q %v", box, got, err)
		}
	}
	if got, err := e.MaskLines("other", []string{"a", "b"}); err != nil || !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("%v %v", got, err)
	}
	// A removed app keeps what its files need to be used again, such as a
	// database's password, but not the one for signing in.
	have, _ := e.readSecrets("picard")
	have["db"] = kept{Value: "databasePassword123", Made: e.Now()}
	if err := e.saveSecrets("picard", have); err != nil {
		t.Fatal(err)
	}
	if err := e.Run(context.Background(), picard("aaaa0002", "remove")); err != nil {
		t.Fatal(err)
	}
	if list, _ := e.VaultSecrets(); len(list) != 1 || !list[0].Removed || list[0].Login || list[0].Name != "db" {
		t.Errorf("removed: %+v", list)
	}
}

// A new password doesn't make links again that the owner deleted.
func TestPasswordIsNoFreshInstall(t *testing.T) {
	src, err := os.ReadFile("links.go")
	if err != nil || !strings.Contains(string(src), `action != "password"`) {
		t.Fatal("link must count a new password with update and configure")
	}
}
