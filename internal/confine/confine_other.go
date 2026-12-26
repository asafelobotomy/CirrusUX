//go:build !linux || (!amd64 && !arm64)

package confine

import "os/exec"

// Supported reports whether Start can work here.
func Supported() bool { return false }

// Start always fails here.
func Start(*exec.Cmd, Rules) error { return ErrUnsupported }
