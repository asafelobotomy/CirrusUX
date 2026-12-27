package appjob

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"cirrusux/internal/catalogue"
)

// The owner's media folders. One that isn't there yet is made, inside a
// media folder that is, and only while its disk is mounted: otherwise the
// app would fill the system disk instead. One that is there is never
// changed, but an app that couldn't use it is refused, with what to do.

// hiddenFromAgent are folders the agent's unit hides (ProtectHome), so a
// check made inside it can't see them. The job runs outside it.
var hiddenFromAgent = []string{"/home/", "/root/", "/run/user/"}

// checkMedia checks the folders p has that before didn't (all of them for
// an install, with an empty before).
func (e *Env) checkMedia(p, before catalogue.Plan, inJob bool) error {
	for _, m := range p.Mounts {
		if e.owns(p.Name, m.Host) || !inJob && slices.ContainsFunc(hiddenFromAgent, func(h string) bool { return strings.HasPrefix(m.Host, h) }) {
			continue
		}
		if err := e.mounted(m.Host); err != nil {
			return err
		}
		if err := e.staysInMedia(m.Host); err != nil {
			return err
		}
		fi, err := os.Stat(m.Host)
		if errors.Is(err, fs.ErrNotExist) {
			root := catalogue.MediaRoot(e.Host, m.Host)
			if fi, err := os.Stat(root); root == m.Host || err != nil || !fi.IsDir() {
				return fmt.Errorf("the media folder %s doesn't exist on the server", root)
			}
			continue // makeMedia makes it
		}
		if err != nil || !fi.IsDir() {
			return fmt.Errorf("%s isn't a folder on the server", m.Host)
		}
		had := slices.ContainsFunc(before.Mounts, func(x catalogue.Mount) bool { return x.Host == m.Host && (m.ReadOnly || !x.ReadOnly) })
		if had || e.CanUse == nil || !p.AsAppsUser() || e.CanUse(m.Host, !m.ReadOnly) {
			continue
		}
		if m.ReadOnly {
			return fmt.Errorf("apps can't read %s: they run as user %d, group %d. Let that user read it, or see APPS_MEDIA_UID in docs/CONFIG.md", m.Host, e.Host.UID, e.Host.GID)
		}
		return fmt.Errorf("apps can't write to %s: they run as user %d, group %d. Give that user the folder, or see APPS_MEDIA_UID in docs/CONFIG.md", m.Host, e.Host.UID, e.Host.GID)
	}
	return nil
}

// staysInMedia refuses a folder that is, or is reached through, a link out
// of the media folders. Apps can write there, so one could plant a link to
// /etc and wait for the owner to pick its name for another app.
func (e *Env) staysInMedia(folder string) error {
	real, err := filepath.EvalSymlinks(folder)
	if errors.Is(err, fs.ErrNotExist) {
		if fi, err := os.Lstat(folder); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s is a link to something that doesn't exist", folder)
		}
		return nil // not there yet: makeMedia's steps can't leave the media folder
	}
	if err != nil {
		return fmt.Errorf("%s can't be followed: %w", folder, err)
	}
	inside := catalogue.Host{}
	for _, r := range e.Host.MediaRoots {
		if r, err := filepath.EvalSymlinks(r); err == nil {
			inside.MediaRoots = append(inside.MediaRoots, r)
		}
	}
	if catalogue.MediaRoot(inside, real) == "" {
		return fmt.Errorf("%s leads out of the media folders, to %s. If you made that link, add the folder it leads to to APPS_MEDIA_ROOTS in host.env", folder, real)
	}
	return nil
}

// makeMedia makes the media folders that aren't there, for the apps' user,
// open to its group. Apps can write in a media folder, so every step stays
// inside it: a link planted there can't lead root anywhere else.
func (e *Env) makeMedia(st *Status, p catalogue.Plan) error {
	for _, m := range p.Mounts {
		if e.owns(p.Name, m.Host) {
			continue
		}
		if _, err := os.Stat(m.Host); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		e.step(st, "Making the folder "+m.Host, "")
		top := catalogue.MediaRoot(e.Host, m.Host)
		if err := e.makeInside(top, strings.TrimPrefix(m.Host, strings.TrimSuffix(top, "/")+"/")); err != nil {
			return fmt.Errorf("making the folder %s: %w", m.Host, err)
		}
		// An app that writes there may have been quicker, with a link.
		if err := e.staysInMedia(m.Host); err != nil {
			return err
		}
	}
	return nil
}

func (e *Env) makeInside(top, rel string) error {
	dir, err := os.OpenRoot(top)
	if err != nil {
		return err
	}
	defer dir.Close()
	at := ""
	for _, part := range strings.Split(rel, "/") {
		at = filepath.Join(at, part)
		err := dir.Mkdir(at, 0o775)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		if e.Chown != nil {
			if err := dir.Lchown(at, e.Host.UID, e.Host.GID); err != nil {
				return err
			}
		}
		if err := dir.Chmod(at, 0o775|fs.ModeSetgid); err != nil {
			return err
		}
	}
	return nil
}
