package agent

import (
	"context"
	"log/slog"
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
