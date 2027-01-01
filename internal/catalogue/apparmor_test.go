package catalogue

import (
	"os"
	"strings"
	"testing"
)

// Every container of an app gets the profile with NoNewPrivileges, and
// neither where the server's AppArmor lacks the profile: the app could not
// stop its own programs.
func TestAppArmor(t *testing.T) {
	for _, c := range []struct {
		apparmor      string
		nnp, profiled bool
	}{{"", true, false}, {AppProfile, true, true}, {NoAppProfile, false, false}} {
		h := host
		h.AppArmor = c.apparmor
		p, err := Resolve(immich(t), Options{Media: map[string]string{"photos": "/srv/media/p"}}, h)
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range p.Units() {
			if !strings.HasSuffix(u.Name, ".container") {
				continue
			}
			if strings.Contains(u.Text, "\nNoNewPrivileges=true\n") != c.nnp ||
				strings.Contains(u.Text, "\nPodmanArgs=--security-opt=apparmor=cirrusux-app\n") != c.profiled {
				t.Errorf("%q: %s:\n%s", c.apparmor, u.Name, u.Text)
			}
		}
	}
	b, err := os.ReadFile("../../deploy/host/files/cirrusux-app.apparmor")
	if err != nil || !strings.Contains(string(b), "\nprofile "+AppProfile+" ") {
		t.Errorf("the profile setup installs has another name: %v", err)
	}
}

// The network apps share is closed to the others.
func TestSharedNetworkApart(t *testing.T) {
	p := Plan{App: App{Name: "Demo"}, Name: "demo", Network: "cirrusux.media"}
	for _, u := range p.Units() {
		if u.Name == "cirrusux.media.network" {
			if !strings.HasSuffix(u.Text, "\nNetworkName=cirrusux.media\nOptions=isolate=true\n") {
				t.Errorf("%s:\n%s", u.Name, u.Text)
			}
			return
		}
	}
	t.Error("no unit for the shared network")
}
