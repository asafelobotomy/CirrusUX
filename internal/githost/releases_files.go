package githost

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// The files a release offers. Each is kept under its id, so its name is
// never a path here, and is read whole and summed before it is offered.

// MaxReleaseFile is the largest file a release takes.
const MaxReleaseFile = 2 << 30

const uploadPrefix = "upload-"

// ValidReleaseFile checks the name of a release's file.
func ValidReleaseFile(name string) error {
	if name == "" || len(name) > 200 || !utf8.ValidString(name) || strings.HasPrefix(name, ".") || strings.ContainsAny(name, `/\`) ||
		strings.ContainsFunc(name, func(c rune) bool { return c < 0x20 || c == 0x7f }) {
		return Errf(CodeReleaseFileName, "%q can't be the name of a release's file", name)
	}
	return nil
}

func (r *Release) file(name string) int {
	return slices.IndexFunc(r.Files, func(f ReleaseFile) bool { return f.Deleted == nil && f.Name == name })
}

// room says why a release can't take another file called name, if it can't.
func (r *Release) room(name string) error {
	if r.file(name) >= 0 {
		return Errf(CodeReleaseFileExists, "The release %s already has a file called %s", r.Tag, name)
	}
	if len(r.live().Files) >= MaxReleaseFiles {
		return Errf(CodeReleaseFull, "A release holds up to %d files", MaxReleaseFiles)
	}
	return nil
}

// AddReleaseFile reads a file from body and adds it to a release. A name
// the release already has is refused: a file people may have downloaded
// doesn't change under them.
func (h *Host) AddReleaseFile(name, id, file, who string, body io.Reader) (ReleaseFile, error) {
	if err := ValidReleaseFile(file); err != nil {
		return ReleaseFile{}, err
	}
	r, err := h.Release(name, id)
	if err != nil {
		return ReleaseFile{}, err
	}
	if err := r.room(file); err != nil { // before reading it all
		return ReleaseFile{}, err
	}
	// Held while the file is read, like a push: no rename or delete meanwhile.
	unlock, err := h.LockPush(name)
	if err != nil {
		return ReleaseFile{}, err
	}
	dir := h.releasePath(name, id)
	tmp, f, err := receiveFile(dir, body)
	unlock()
	if tmp != "" {
		defer os.Remove(tmp) // nothing to remove once it has its own name
	}
	if err != nil {
		return ReleaseFile{}, err
	}
	f.ID, f.Name, f.Who, f.Added = newReleaseID(), file, who, h.now().UTC()
	_, err = h.ChangeRelease(name, id, func(r *Release) error {
		if err := r.room(file); err != nil {
			return err
		}
		if err := os.Rename(tmp, filepath.Join(dir, f.ID)); err != nil {
			return errSaving("the file", err)
		}
		r.Files = append(r.Files, f)
		return nil
	})
	return f, err
}

func receiveFile(dir string, body io.Reader) (path string, f ReleaseFile, err error) {
	tmp, err := os.CreateTemp(dir, uploadPrefix+"*")
	if err != nil {
		return "", f, errSaving("the file", err)
	}
	sum := sha256.New()
	src := &readErr{r: io.LimitReader(body, MaxReleaseFile+1)}
	f.Size, err = io.Copy(io.MultiWriter(tmp, sum), src)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	switch {
	case src.err != nil:
		return tmp.Name(), f, Errf(CodeReleaseUpload, "The file didn't arrive whole")
	case err != nil:
		return tmp.Name(), f, errSaving("the file", err)
	case f.Size > MaxReleaseFile:
		return tmp.Name(), f, Errf(CodeReleaseFull, "A release's file can be up to %d GB", MaxReleaseFile>>30)
	}
	f.SHA256 = hex.EncodeToString(sum.Sum(nil))
	return tmp.Name(), f, nil
}

// readErr remembers a failure to read, to tell it from one to write.
type readErr struct {
	r   io.Reader
	err error
}

func (r *readErr) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		r.err = err
	}
	return n, err
}

// DeleteReleaseFile takes a file out of a release; RestoreReleaseFile can
// put it back for keepFor.
func (h *Host) DeleteReleaseFile(name, id, file string) error {
	_, err := h.ChangeRelease(name, id, func(r *Release) error {
		i := r.file(file)
		if i < 0 {
			return errNoReleaseFile(r.Tag, file)
		}
		now := h.now().UTC()
		r.Files[i].Deleted = &now
		return nil
	})
	return err
}

// RestoreReleaseFile puts back the file of that name deleted last.
func (h *Host) RestoreReleaseFile(name, id, file string) error {
	_, err := h.ChangeRelease(name, id, func(r *Release) error {
		if err := r.room(file); err != nil {
			return err
		}
		last := -1
		for i, f := range r.Files {
			if f.Name == file && f.Deleted != nil && (last < 0 || f.Deleted.After(*r.Files[last].Deleted)) {
				last = i
			}
		}
		if last < 0 {
			return errNoReleaseFile(r.Tag, file)
		}
		r.Files[last].Deleted = nil
		return nil
	})
	return err
}

func errNoReleaseFile(tag, file string) error {
	return Errf(CodeNoReleaseFile, "The release %s has no file called %s", tag, file)
}

// OpenReleaseFile opens a release's file to read.
func (h *Host) OpenReleaseFile(name string, r Release, file string) (*os.File, ReleaseFile, error) {
	i := r.file(file)
	if i < 0 {
		return nil, ReleaseFile{}, errNoReleaseFile(r.Tag, file)
	}
	f, err := os.Open(filepath.Join(h.releasePath(name, r.ID), r.Files[i].ID))
	if err != nil {
		return nil, ReleaseFile{}, errNoReleaseFile(r.Tag, file)
	}
	return f, r.Files[i], nil
}
