package gateway

import (
	"bytes"
	"os"
	"testing"

	"cirrusux/internal/githost"
	"cirrusux/internal/seal"
)

// testBox has a key, as a gateway in service does.
func testBox() *seal.Box {
	b, err := seal.New(bytes.Repeat([]byte{1}, seal.KeySize))
	if err != nil {
		panic(err)
	}
	return b
}

// git runs the test program as the push rules' hook, as it runs the
// gateway in service (cmd/gateway).
func TestMain(m *testing.M) {
	if hook, ok := githost.IsHookCall(os.Args); ok {
		os.Exit(githost.RunHook(hook))
	}
	noBox = testBox
	os.Exit(m.Run())
}
