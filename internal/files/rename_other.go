//go:build !linux

package files

import (
	"errors"
	"os"
)

var errOtherDisk = errors.New("on another disk")

// The helper runs on Linux only; this lets the rest build elsewhere.
func rename(_ *os.Root, _ string, _ *os.Root, _ string) error {
	return errors.New("moving files works on Linux only")
}
