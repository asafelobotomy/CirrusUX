package appjob

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"cirrusux/internal/applink"
)

// editSeerr changes Seerr's settings file. Seerr writes it from memory, so
// it is stopped for that, and only when there is something to change.
func (e *Env) editSeerr(ctx context.Context, s side, change func([]byte) ([]byte, error)) error {
	name := applink.KeyFiles["seerr"]
	edit := func(write bool) (bool, error) {
		old, err := readInside(s.config, name)
		if err != nil {
			return false, fmt.Errorf("%s's settings can't be read", s.Name)
		}
		now, err := change(old)
		if err != nil || string(now) == string(old) {
			return false, err
		}
		if write {
			err = replaceInside(s.config, name, now)
		}
		return true, err
	}
	if differs, err := edit(false); err != nil || !differs {
		return err
	}
	appDir := filepath.Join(e.Host.AppsDir, s.ID)
	if err := e.Runtime.Stop(ctx, s.ID, appDir); err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	_, err := edit(true)
	if uerr := e.up(context.WithoutCancel(ctx), s.plan, appDir); uerr != nil {
		return errors.Join(err, fmt.Errorf("%s didn't start again: %w", s.Name, uerr))
	}
	if url := e.healthURL(s.plan.App, s.plan); err == nil && url != "" {
		err = e.waitHealthy(ctx, url)
	}
	return err
}

// replaceInside puts text in the place of an app's own file, for the same
// owner and with the same mode, without following a link out of its folder.
func replaceInside(folder, name string, text []byte) error {
	dir, err := os.OpenRoot(folder)
	if err != nil {
		return err
	}
	defer dir.Close()
	fi, err := dir.Lstat(name)
	if err != nil || !fi.Mode().IsRegular() {
		return errors.Join(errors.New("not a file"), err)
	}
	tmp := name + ".cirrusux"
	_ = dir.Remove(tmp) // left by one that was cut short
	f, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer dir.Remove(tmp)
	_, err = f.Write(text)
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		err = errors.Join(err, f.Chown(int(st.Uid), int(st.Gid)))
	}
	if err = errors.Join(err, f.Chmod(fi.Mode().Perm()), f.Sync(), f.Close()); err != nil {
		return err
	}
	return dir.Rename(tmp, name)
}
