package files

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Entry is one file or folder in a listing.
type Entry struct {
	Name     string    `json:"name"`
	Type     string    `json:"type"` // folder, file, link, other
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	Owner    string    `json:"owner"`
	Group    string    `json:"group"`
	Mode     string    `json:"mode"` // three digits, such as 755
	// Special is the bits beside those: u (runs as its owner), g (a folder
	// gives its group to what is put in it) and t (only the owner of
	// something in the folder may delete it).
	Special string `json:"special,omitempty"`
	// Locked says why it can't be changed or downloaded.
	Locked string `json:"locked,omitempty"`
}

// Listing is a folder as the panel shows it.
type Listing struct {
	Path  string `json:"path"`
	Place string `json:"place"`
	Label string `json:"label"`
	// Locked says why nothing here can be changed.
	Locked   string  `json:"locked,omitempty"`
	ReadOnly bool    `json:"readOnly,omitempty"`
	Self     Entry   `json:"self"`
	Entries  []Entry `json:"entries"`
	// Total counts the folder's things that match, shown or not.
	Total int `json:"total"`
	// Sort and Down are the order the entries are in, and so which of them
	// are left out when there are more than fit.
	Sort string `json:"sort"`
	Down bool   `json:"down,omitempty"`
}

// A listing travels to the gateway as an action's result, so it holds at
// most MaxEntries things, and fewer when their names are long.
const (
	MaxEntries = 500
	maxListing = 150 << 10
)

// The orders a listing can be in. Folders always come first.
const (
	SortName     = "name"
	SortSize     = "size"
	SortModified = "modified"
)

// names turns user and group numbers into names, looking each up once.
type names struct{ users, groups map[uint32]string }

func newNames() *names { return &names{map[uint32]string{}, map[uint32]string{}} }

func (n *names) user(id uint32) string {
	if s, ok := n.users[id]; ok {
		return s
	}
	s := strconv.FormatUint(uint64(id), 10)
	if u, err := user.LookupId(s); err == nil {
		s = u.Username
	}
	n.users[id] = s
	return s
}

func (n *names) group(id uint32) string {
	if s, ok := n.groups[id]; ok {
		return s
	}
	s := strconv.FormatUint(uint64(id), 10)
	if g, err := user.LookupGroupId(s); err == nil {
		s = g.Name
	}
	n.groups[id] = s
	return s
}

func (n *names) entry(name string, fi fs.FileInfo) Entry {
	e := Entry{Name: name, Type: "other", Modified: fi.ModTime(), Mode: fmt.Sprintf("%03o", fi.Mode().Perm())}
	for _, b := range []struct {
		bit    fs.FileMode
		letter string
	}{{fs.ModeSetuid, "u"}, {fs.ModeSetgid, "g"}, {fs.ModeSticky, "t"}} {
		if fi.Mode()&b.bit != 0 {
			e.Special += b.letter
		}
	}
	switch m := fi.Mode(); {
	case m.IsDir():
		e.Type = "folder"
	case m.IsRegular():
		e.Type, e.Size = "file", fi.Size()
	case m&fs.ModeSymlink != 0:
		e.Type = "link"
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		e.Owner, e.Group = n.user(st.Uid), n.group(st.Gid)
	}
	return e
}

// less orders a listing: folders first, then by what was asked for, then by
// name. Folders have no size here, so they stay in name order by size.
func less(by string, down bool) func(a, b Entry) bool {
	return func(a, b Entry) bool {
		if (a.Type == "folder") != (b.Type == "folder") {
			return a.Type == "folder"
		}
		if down {
			a, b = b, a
		}
		switch {
		case by == SortSize && a.Size != b.Size:
			return a.Size < b.Size
		case by == SortModified && !a.Modified.Equal(b.Modified):
			return a.Modified.Before(b.Modified)
		}
		if x, y := strings.ToLower(a.Name), strings.ToLower(b.Name); x != y {
			return x < y
		}
		return a.Name < b.Name
	}
}

// List shows a folder by name. match keeps only names that hold it, any case.
func (r Rules) List(p, match string) (Listing, error) {
	return r.ListBy(p, match, SortName, false)
}

// ListBy shows a folder in an order (SortName, SortSize or SortModified;
// down turns it round). A folder with more than fit is cut after sorting,
// so the first of that order are the ones shown.
func (r Rules) ListBy(p, match, by string, down bool) (Listing, error) {
	if by != SortSize && by != SortModified {
		by = SortName
	}
	s, err := r.at(p, false)
	if err != nil {
		return Listing{}, err
	}
	defer s.close()
	dir, err := s.folder()
	if err != nil {
		return Listing{}, plain(err, p)
	}
	defer dir.Close()
	self, err := dir.Stat(".")
	if err != nil {
		return Listing{}, plain(err, p)
	}
	f, err := dir.Open(".")
	if err != nil {
		return Listing{}, plain(err, p)
	}
	defer f.Close()
	found, err := f.ReadDir(-1)
	if err != nil {
		return Listing{}, plain(err, p)
	}
	who := newNames()
	l := Listing{Path: p, Place: s.place.Path, Label: s.place.Label, Locked: s.place.Locked, ReadOnly: r.ReadOnly,
		Self: who.entry(filepath.Base(p), self), Entries: []Entry{}, Sort: by, Down: down}
	match = strings.ToLower(match)
	for _, d := range found {
		if match != "" && !strings.Contains(strings.ToLower(d.Name()), match) {
			continue
		}
		if d.Name() == trashDir {
			continue // shown as deleted files, not as a folder
		}
		fi, err := dir.Lstat(d.Name())
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return l, plain(err, p)
		}
		l.Entries = append(l.Entries, who.entry(d.Name(), fi))
	}
	order := less(by, down)
	sort.Slice(l.Entries, func(i, j int) bool { return order(l.Entries[i], l.Entries[j]) })
	l.Total = len(l.Entries)
	if len(l.Entries) > MaxEntries {
		l.Entries = l.Entries[:MaxEntries]
	}
	size := 0
	for i := range l.Entries {
		e := &l.Entries[i]
		full := filepath.Join(p, e.Name)
		if pl, ok := r.place(full); ok {
			e.Locked = r.locked(full, pl)
		}
		if e.Locked == "" && e.Type == "link" {
			e.Locked = "Links aren't followed."
		}
		if e.Locked == "" && ValidName(e.Name) != nil {
			e.Locked = whyName
		}
		if size += 170 + 2*len(e.Name) + len(e.Locked); size > maxListing {
			l.Entries = l.Entries[:i]
			break
		}
	}
	return l, nil
}

// Drive is a place with the disk it is on, and who can reach it.
type Drive struct {
	Path     string `json:"path"`
	Label    string `json:"label"`
	Locked   string `json:"locked,omitempty"`
	DiskSize uint64 `json:"diskSize"`
	DiskFree uint64 `json:"diskFree"`
	Owner    string `json:"owner"`
	Group    string `json:"group"`
	Mode     string `json:"mode"`
	// Reach is what each login account may do in it: read or change.
	// Accounts that can do neither are left out.
	Reach map[string]string `json:"reach"`
}

// Account is a login account, for working out who reaches what.
type Account struct {
	Name   string
	UID    int
	Groups []string
}

// Overview is every place, and what was deleted from them.
type Overview struct {
	ReadOnly bool      `json:"readOnly,omitempty"`
	Drives   []Drive   `json:"drives"`
	Deleted  []Deleted `json:"deleted"`
}

// Overview lists the places. A place that isn't there is left out.
func (r Rules) Overview(accounts []Account) Overview {
	o := Overview{ReadOnly: r.ReadOnly, Drives: []Drive{}, Deleted: []Deleted{}}
	who := newNames()
	for _, pl := range r.Places {
		fi, err := os.Stat(pl.Path)
		if err != nil || !fi.IsDir() {
			continue
		}
		e := who.entry("", fi)
		d := Drive{Path: pl.Path, Label: pl.Label, Locked: pl.Locked, Owner: e.Owner, Group: e.Group, Mode: e.Mode, Reach: map[string]string{}}
		if d.Locked == "" {
			d.Locked = r.closed(pl.Path, pl)
		}
		var st syscall.Statfs_t
		if syscall.Statfs(pl.Path, &st) == nil {
			d.DiskSize, d.DiskFree = st.Blocks*uint64(st.Bsize), st.Bavail*uint64(st.Bsize)
		}
		for _, a := range accounts {
			if can := reach(a, pl.Path, who); can != "" {
				d.Reach[a.Name] = can
			}
		}
		o.Drives = append(o.Drives, d)
		if d.Locked == "" {
			o.Deleted = append(o.Deleted, listTrash(pl)...)
		}
	}
	sort.Slice(o.Deleted, func(i, j int) bool { return o.Deleted[i].At.After(o.Deleted[j].At) })
	if len(o.Deleted) > 200 {
		o.Deleted = o.Deleted[:200]
	}
	return o
}

// reach is what an account may do in a folder, by the ordinary owner,
// group and everyone permissions of it and of the folders above it.
func reach(a Account, p string, who *names) string {
	for up := filepath.Dir(p); ; up = filepath.Dir(up) {
		if bits(a, up, who)&1 == 0 {
			return ""
		}
		if up == "/" || up == "." {
			break
		}
	}
	switch b := bits(a, p, who); {
	case b&3 == 3:
		return "change"
	case b&5 == 5:
		return "read"
	}
	return ""
}

// bits is the read (4), write (2) and enter (1) an account has on a folder.
func bits(a Account, p string, who *names) fs.FileMode {
	fi, err := os.Stat(p)
	if err != nil {
		return 0
	}
	if a.UID == 0 {
		return 7
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0
	}
	m := fi.Mode().Perm()
	if int(st.Uid) == a.UID {
		return m >> 6 & 7
	}
	g := who.group(st.Gid)
	for _, x := range a.Groups {
		if x == g {
			return m >> 3 & 7
		}
	}
	return m & 7
}
