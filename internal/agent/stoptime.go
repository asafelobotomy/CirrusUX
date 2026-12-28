package agent

import (
	"context"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"cirrusux/internal/appjob"
	"cirrusux/internal/catalogue"
	"cirrusux/internal/helperapi"
)

// Stopping an app can take minutes, when its definition says so
// (stopSeconds). The agent waits that long, and goes on with other actions
// meanwhile.

// recordsDir is helperapi.AppRecordsDir; tests point it elsewhere.
var recordsDir = helperapi.AppRecordsDir

// stopTime is how long to wait for a container to stop or restart.
func stopTime(container string) time.Duration {
	id, _, _ := strings.Cut(container, ".") // an app's service: id.service
	builtIn, _ := catalogue.Load()
	for _, r := range appjob.Records(recordsDir) {
		if r.App == id {
			def, _ := r.Def(builtIn)
			return def.StopTime()
		}
	}
	return catalogue.App{}.StopTime()
}

// storeApp reports whether the container belongs to an app from the store.
func storeApp(container string) bool {
	id, _, _ := strings.Cut(container, ".")
	return slices.ContainsFunc(appjob.Records(recordsDir), func(r appjob.Record) bool { return r.App == id })
}

// stopSeconds is how long a container from outside the store may take to
// stop: its own setting, or the usual 10. A restart has to say so, as
// Podman's Docker API otherwise kills the container at once.
func (c *Collector) stopSeconds(ctx context.Context, container string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var insp struct {
		Config struct {
			StopTimeout *int `json:"StopTimeout"`
		} `json:"Config"`
	}
	if err := getJSON(ctx, c.docker(), "http://docker/containers/"+url.PathEscape(container)+"/json", &insp); err != nil {
		return 0, err
	}
	if t := insp.Config.StopTimeout; t != nil && *t >= 0 {
		return *t, nil
	}
	return 10, nil
}

// slow reports an action that may keep other ones waiting too long.
func slow(c command) bool {
	return (c.Action == "container_stop" || c.Action == "container_restart") && stopTime(c.Args["name"]) > catalogue.App{}.StopTime()
}

// handle runs an action and reports how it went.
func (a *Agent) handle(ctx context.Context, cmd command) {
	quiet := quietActions[cmd.Action]
	level := slog.LevelInfo
	if quiet {
		level = slog.LevelDebug
	}
	slog.Log(ctx, level, "running action", "action", cmd.Action, "args", cmd.Args)
	a.report(ctx, a.run(ctx, cmd))
	if quiet {
		return // nothing on the server changed
	}
	select {
	case a.pushNow <- struct{}{}:
	default:
	}
}
