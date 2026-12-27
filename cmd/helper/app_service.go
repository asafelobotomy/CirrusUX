package main

import (
	"context"
	"errors"
	"slices"

	"cirrusux/internal/appjob"
	"cirrusux/internal/helperapi"
)

func serviceArgs(a []string) bool {
	return len(a) == 2 && slices.Contains([]string{"start", "stop", "restart"}, a[0]) && containerRe.MatchString(a[1])
}

// appService starts, stops or restarts an app's service. Only apps have a
// unit file in podmanUnits under such a name, so no other service is in reach.
func appService(ctx context.Context, c conf, verb, container string) (helperapi.Result, error) {
	if c.ContainerRuntime != "podman" {
		return helperapi.Result{}, errors.New("apps don't run with Podman here")
	}
	p := appjob.Podman{Exec: appjob.RunCommand, UnitDir: podmanUnits}
	if err := p.Service(ctx, verb, container); err != nil {
		return helperapi.Result{}, err
	}
	return helperapi.Result{Output: []string{container + ": " + verb + " done"}}, nil
}
