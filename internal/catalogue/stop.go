package catalogue

import (
	"fmt"
	"time"

	"cirrusux/internal/version"
)

// How long an app may take to stop. Docker and Podman kill a container that
// hasn't stopped after 10 seconds, which is too short for one that has work
// to finish first, such as writing out a large database.

// StopSince is the first CirrusUX that knows stopSeconds. A definition that
// sets it must set minVersion to this or later, as for secrets.
const StopSince = "0.17.0"

// MaxStopSeconds is the longest stopSeconds. With APPS_RUNTIME=docker the
// setup's apps module lets Docker itself take this long at shutdown.
const MaxStopSeconds = 600

// stopSpare is what systemd waits beyond an app's own time, so it is the
// runtime that ends a container that takes too long, not systemd.
const stopSpare = 30

func (a App) checkStop() error {
	switch {
	case a.StopSeconds < 0 || a.StopSeconds > MaxStopSeconds:
		return fmt.Errorf("stopSeconds: up to %d", MaxStopSeconds)
	case a.StopSeconds > 0 && (a.MinVersion == "" || !version.AtLeast(a.MinVersion, StopSince)):
		return fmt.Errorf("it uses stopSeconds: set minVersion to %s or later", StopSince)
	}
	return nil
}

// StopTime is how long to wait for one of the app's containers to stop,
// with time to spare; never less than a minute and a half.
func (a App) StopTime() time.Duration {
	return time.Duration(max(90, a.StopSeconds+stopSpare)) * time.Second
}
