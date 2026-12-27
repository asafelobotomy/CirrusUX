package passwords

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"cirrusux/internal/fsutil"
)

const (
	// KeepCopies is how many of the newest copies stay.
	KeepCopies = 30
	// keepHeld is how many copies from before a loss stay on top of those.
	keepHeld  = 10
	maxCopy   = 20 << 30
	ageHeader = "age-encryption.org/v1\n"
)

// A copy's name says when it was made and how many items it has.
var copyRe = regexp.MustCompile(`^proton-pass-\d{4}-\d\d-\d\d_\d{6}-(\d{1,9})-items\.tar\.age$`)

// copies are the copies' names, newest first.
func (st Store) copies() []string {
	files, _ := os.ReadDir(st.file(copiesDir))
	var out []string
	for _, f := range files {
		if f.Type().IsRegular() && copyRe.MatchString(f.Name()) {
			out = append(out, f.Name())
		}
	}
	slices.SortFunc(out, func(a, b string) int { return strings.Compare(b, a) })
	return out
}

func itemsIn(name string) int {
	n, _ := strconv.Atoi(copyRe.FindStringSubmatch(name)[1])
	return n
}

// Keep is the last part of a run, as root, however the others ended. What
// they left in run isn't trusted: only a file that begins as an age file
// does is filed, and the texts are cut to one plain line.
func (st Store) Keep(run string) error {
	s := st.state()
	if s == nil {
		return nil // switched off meanwhile
	}
	earlier := st.copies()
	last, counts, err := st.keep(run)
	if err != nil {
		last = Last{Error: err.Error()}
	}
	last.End = st.Now()
	if last.OK {
		if g := s.Good; g != nil && farFewer(last.Items, g.Items) {
			last.Before = g.Items
		}
		var less bool
		last.Shrunk, less = s.shrunk(counts)
		if (less || last.Before > 0) && len(earlier) > 0 {
			s.Held = append(s.Held, earlier[0])
			s.Held = s.Held[max(0, len(s.Held)-keepHeld):]
		}
		s.Good, s.Counts = &last, counts
		err = st.prune(s.Held)
	}
	s.Last = &last
	return errors.Join(err, fsutil.WriteJSON(st.file(stateFile), s, 0o600))
}

func farFewer(now, before int) bool { return now < before*3/4 || now == 0 && before > 0 }

// shrunk compares each vault with the last good copy, since a total hides
// one that was emptied while another grew. It counts what the owner should
// hear of; less is also true for a vault they stopped choosing.
func (s *state) shrunk(counts map[string]int) (n int, less bool) {
	for id, before := range s.Counts {
		now, there := counts[id]
		if !farFewer(now, before) {
			continue
		}
		less = true
		if there || len(s.Shares) == 0 || slices.Contains(s.Shares, id) {
			n++
		}
	}
	return n, less
}

func (st Store) keep(run string) (Last, map[string]int, error) {
	var r result
	var last Last
	f, err := openPlain(filepath.Join(run, resultFile), 1<<16)
	if err != nil {
		return last, nil, errors.New("it was stopped before the end, or took over 20 minutes")
	}
	defer f.Close()
	if err := json.NewDecoder(f).Decode(&r); err != nil {
		return last, nil, errors.New("it didn't say how it ended")
	}
	last = Last{OK: r.OK, Items: r.Items, Vaults: r.Vaults, Missing: oneLine(r.Missing), Error: oneLine(r.Error)}
	maps.DeleteFunc(r.Counts, func(id string, n int) bool { return !shareRe.MatchString(id) || n < 0 || n > 1e9 })
	if !last.OK {
		return last, nil, nil
	}
	if last.Items < 1 || last.Items > 1e9 {
		return last, nil, errors.New("it said it copied no items")
	}
	in, err := openPlain(filepath.Join(run, copyFile), maxCopy)
	if err != nil {
		return last, nil, errors.New("it left no copy")
	}
	defer in.Close()
	head := make([]byte, len(ageHeader))
	if _, err := io.ReadFull(in, head); err != nil || string(head) != ageHeader {
		return last, nil, errors.New("the copy isn't encrypted, so it wasn't kept")
	}
	if _, err := in.Seek(0, io.SeekStart); err != nil {
		return last, nil, err
	}
	name := fmt.Sprintf("proton-pass-%s-%d-items.tar.age", st.Now().UTC().Format("2006-01-02_150405"), last.Items)
	if last.Bytes, err = st.save(name, in); err != nil {
		return last, nil, fmt.Errorf("saving the copy: %v", err)
	}
	return last, r.Counts, nil
}

func (st Store) save(name string, in io.Reader) (int64, error) {
	dir := st.file(copiesDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return 0, err
	}
	tmp, err := os.CreateTemp(dir, ".new-*")
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp.Name())
	n, err := io.Copy(tmp, in)
	if err := errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
		return 0, err
	}
	return n, os.Rename(tmp.Name(), filepath.Join(dir, name))
}

// prune deletes the oldest copies beyond KeepCopies, but never the one with
// the most items or the held ones: if a vault is emptied and nobody notices
// for a month, what was in it is still here.
func (st Store) prune(held []string) error {
	all := st.copies()
	if len(all) <= KeepCopies {
		return nil
	}
	fullest := slices.MaxFunc(all, func(a, b string) int { return itemsIn(a) - itemsIn(b) })
	for _, name := range all[KeepCopies:] {
		if name == fullest || slices.Contains(held, name) {
			continue
		}
		if err := os.Remove(st.file(copiesDir, name)); err != nil {
			return err
		}
	}
	return nil
}

// openPlain opens a file another account made: not through a link, not a
// pipe or device, and not over max bytes.
func openPlain(path string, max int64) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() || fi.Size() > max {
		f.Close()
		return nil, errors.New("not a plain file")
	}
	return f, nil
}

// handOver writes the token for the account that owns the folder run.
func handOver(path, run string, token []byte) error {
	fi, err := os.Stat(run)
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("can't tell whose " + run + " is")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o400)
	if err != nil {
		return err
	}
	_, err = f.Write(token)
	return errors.Join(err, f.Chown(int(st.Uid), int(st.Gid)), f.Close())
}
