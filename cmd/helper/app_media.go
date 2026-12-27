package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"cirrusux/internal/appjob"
	"cirrusux/internal/catalogue"
	"cirrusux/internal/helperapi"
)

// An app's media folders are looked at again each time it starts: another
// app that can write there may have put a link in one's place since.

// containerRe is a container's name, as Docker and Podman allow it.
var containerRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,200}$`)

// appMedia is for the panel's start and restart, which don't go through the
// app's unit.
func appMedia(c conf, container string) (helperapi.Result, error) {
	env, err := appEnv(c)
	if err != nil {
		return helperapi.Result{}, err
	}
	return helperapi.Result{Output: []string{}}, env.CheckStart(container)
}

func mediaArgs(a []string) bool {
	for _, p := range a {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p {
			return false
		}
	}
	return len(a) > 0
}

// mediaCheck is for apps' units (catalogue's mediaCheck). It ends with
// MediaRefused for no, and also when it can't tell.
func mediaCheck(folders []string) {
	c, err := loadAll(configPath, confDir)
	for _, f := range folders {
		if err == nil {
			err = appjob.MediaStays(c.MediaRoots, f)
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "cirrusux-helper: not starting the app: %v\n", err)
		os.Exit(catalogue.MediaRefused)
	}
}
