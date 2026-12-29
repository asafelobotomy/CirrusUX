//go:build !linux

package files

import (
	"errors"
	"io/fs"
	"os"
)

func permOnly(*os.File, fs.FileMode) error {
	return errors.New("changing that folder's permissions isn't supported on this kind of computer")
}
