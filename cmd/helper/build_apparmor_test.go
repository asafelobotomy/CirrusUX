package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"cirrusux/internal/build"
)

// Steps get the profile with Podman and AppArmor, and Podman's own when it
// can't be loaded; no-new-privileges stays either way.
func TestStepsAppArmorProfile(t *testing.T) {
	for _, c := range []struct {
		runtime string
		on      bool
		err     error
		want    bool
	}{{"podman", true, nil, true}, {"podman", true, errors.New("no parser"), false}, {"podman", true, exec.ErrNotFound, false}, {"podman", false, nil, false}, {"docker", true, nil, false}} {
		dir, calls := fakeBuild(t, func([]string) int { return 0 })
		oldOn, oldParse := appArmorOn, parseProfile
		t.Cleanup(func() { appArmorOn, parseProfile = oldOn, oldParse })
		appArmorOn = func() bool { return c.on }
		parseProfile = func(_ context.Context, text string) error {
			if !strings.Contains(text, "profile "+build.AppArmorProfile+" ") {
				t.Error("another profile")
			}
			return c.err
		}
		conf := testConf
		conf.ContainerRuntime = c.runtime
		buildRun(conf, testJob)
		if st := readStatus(t, dir); st.State != build.Passed {
			t.Fatalf("%+v: %+v", c, st)
		}
		log, _ := os.ReadFile(filepath.Join(dir, "log"))
		if without := strings.Contains(string(log), "run without AppArmor"); without != (c.err == exec.ErrNotFound) {
			t.Errorf("%+v: log %s", c, log)
		}
		for _, line := range *calls {
			if !strings.HasPrefix(line, c.runtime+" run ") {
				continue
			}
			if strings.Contains(line, "apparmor=cirrusux-build") != c.want || !strings.Contains(line, "--security-opt no-new-privileges") {
				t.Errorf("%+v: %s", c, line)
			}
		}
	}
}
