package gateway

import (
	"os"
	"testing"

	"cirrusux/internal/githost"
)

// git runs the test program as the push rules' hook, as it runs the
// gateway in service (cmd/gateway).
func TestMain(m *testing.M) {
	if hook, ok := githost.IsHookCall(os.Args); ok {
		os.Exit(githost.RunHook(hook))
	}
	os.Exit(m.Run())
}
