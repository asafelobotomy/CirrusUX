package appjob

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"cirrusux/internal/catalogue"
)

// writeStarting writes the app's starting files (catalogue.File), for the
// apps' user. One that is there already stays as it is. The folder may be
// one the app ran on before, so nothing in it is followed out of it.
func (e *Env) writeStarting(p catalogue.Plan) error {
	for _, f := range p.Files {
		if err := e.writeSeed(f); err != nil {
			return fmt.Errorf("writing %s: %w", filepath.Join(f.Dir, f.Path), err)
		}
	}
	return nil
}

func (e *Env) writeSeed(f catalogue.SeedFile) error {
	dir, err := os.OpenRoot(f.Dir)
	if err != nil {
		return err
	}
	defer dir.Close()
	own := func(name string) error {
		if e.Chown == nil {
			return nil
		}
		return dir.Lchown(name, e.Host.UID, e.Host.GID)
	}
	at := ""
	if parent := path.Dir(f.Path); parent != "." {
		for _, part := range strings.Split(parent, "/") {
			at = path.Join(at, part)
			err := dir.Mkdir(at, 0o750)
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			if err != nil {
				return err
			}
			if err := own(at); err != nil {
				return err
			}
		}
	}
	text, err := f.Fill(randomText)
	if err != nil {
		return err
	}
	out, err := dir.OpenFile(f.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = out.WriteString(text)
	if err = errors.Join(err, out.Close()); err == nil {
		err = own(f.Path)
	}
	if err != nil {
		_ = dir.Remove(f.Path) // half a file would count as there next time
	}
	return err
}
