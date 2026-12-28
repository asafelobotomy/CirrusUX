package agent

import (
	"slices"
	"strings"

	"cirrusux/internal/appjob"
	"cirrusux/internal/catalogue"
	"cirrusux/internal/snapshot"
)

// With Podman, systemd runs each container of an app, and Podman deletes the
// container when it stops. The app store's records still know it.

// podmanContainers are the containers the installed Podman apps have.
func podmanContainers() []snapshot.Container {
	var out []snapshot.Container
	builtIn, _ := catalogue.Load()
	for _, r := range appjob.Records(recordsDir) {
		if r.Runtime != "podman" {
			continue
		}
		def, _ := r.Def(builtIn)
		add := func(name, image, tag string) {
			out = append(out, snapshot.Container{Name: name, Image: image, Tag: tag, State: "exited", Health: "exited", Status: "Stopped", Ports: []int{}})
		}
		add(r.App, def.Image, r.Tag)
		for _, s := range def.Services {
			add(r.App+"."+s.Name, s.Image, s.Tag)
		}
	}
	return out
}

func podmanApp(container string) bool {
	return slices.ContainsFunc(podmanContainers(), func(c snapshot.Container) bool { return c.Name == container })
}

// withStopped adds the apps' containers that aren't there to the list, as
// stopped ones, so the panel shows them and can start them.
func withStopped(cs []snapshot.Container) []snapshot.Container {
	for _, p := range podmanContainers() {
		if !slices.ContainsFunc(cs, func(c snapshot.Container) bool { return c.Name == p.Name }) {
			cs = append(cs, p)
		}
	}
	slices.SortStableFunc(cs, func(a, b snapshot.Container) int { return strings.Compare(a.Name, b.Name) })
	return cs
}
