package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"cirrusux/internal/access"
	"cirrusux/internal/files"
	"cirrusux/internal/helperapi"
)

// The file manager (docs/FILES.md): internal/files does the work and holds
// the rules; this gives it root's config and the agent's request.

func init() {
	job := func(a []string) bool { return len(a) == 1 && helperapi.JobRe.MatchString(a[0]) }
	argChecks[helperapi.CmdFilesDo] = job
	argChecks[helperapi.CmdFilesGet] = job
	argChecks[helperapi.CmdFilesPut] = job
}

func (c conf) filesOn() bool {
	return (c.Files == "yes" || c.Files == "read") && len(c.places().Roots) > 0
}

// fileRules is the folders the file manager opens onto: the Storage page's,
// of which the apps, backups and archive ones are only looked at.
func (c conf) fileRules() files.Rules {
	r := files.Rules{ReadOnly: c.Files != "yes"}
	archive := ""
	if c.AppsDir != "" {
		archive = c.archiveDir()
	}
	for _, root := range c.places().Roots {
		p := files.Place{Path: root.Path, Label: root.Label}
		switch root.Path {
		case c.AppsDir:
			p.Locked = files.WhyApps
		case c.BackupDir:
			p.Locked = files.WhyBackups
		case archive:
			p.Locked = files.WhyArchive
		}
		if slices.Contains(c.AppsPlaces, root.Path) {
			p.Locked = files.WhyApps
		}
		r.Places = append(r.Places, p)
	}
	return r
}

// loginAccounts are the people who may reach the folders by SFTP or FTPS.
func loginAccounts() []files.Account {
	passwd, _ := os.ReadFile(rootFile("etc/passwd"))
	group, _ := os.ReadFile(rootFile("etc/group"))
	var out []files.Account
	for _, a := range access.ParseAccounts(string(passwd), string(group)) {
		if a.UID != 0 {
			out = append(out, files.Account{Name: a.Name, UID: a.UID, Groups: a.Groups})
		}
	}
	return out
}

func filesCommand(c conf, sub, job string) (helperapi.Result, error) {
	raw, err := readRequest(helperapi.RequestsDir, job)
	if err != nil {
		return helperapi.Result{}, err
	}
	q, err := files.ParseRequest(raw, job)
	if err != nil {
		return helperapi.Result{}, err
	}
	r := c.fileRules()
	switch sub {
	case helperapi.CmdFilesGet:
		return helperapi.Result{}, sendFile(r, q, os.Stdout)
	case helperapi.CmdFilesPut:
		if q.Op != files.OpPut {
			return helperapi.Result{}, errors.New("not an upload")
		}
		return helperapi.Result{Output: []string{"saved " + q.Path}}, r.Save(q.Path, job, q.Size, os.Stdin)
	}
	v, said, err := r.Do(q, loginAccounts, time.Now())
	if err != nil {
		return helperapi.Result{}, err
	}
	if v != nil {
		b, err := json.Marshal(v)
		return helperapi.Result{Output: []string{string(b)}}, err
	}
	return helperapi.Result{Output: []string{said}}, nil
}

// copyFiles copies or moves something, and prints how far it is, a line of
// JSON at a time. When nobody reads that any more, it stops and tidies up.
func copyFiles(r files.Rules, q files.Request, out io.Writer) error {
	// So that a closed pipe is an error to act on, not the end of this.
	signal.Ignore(syscall.SIGPIPE)
	last := time.Time{}
	enc := json.NewEncoder(out)
	return r.Copy(q.Path, q.To, q.Job, q.Move, func(p files.Progress) error {
		if !p.Ended && time.Since(last) < 300*time.Millisecond {
			return nil
		}
		last = time.Now()
		if enc.Encode(p) != nil {
			return errors.New("it was stopped")
		}
		return nil
	})
}

// sendFile prints a length on a line of its own, then that many bytes: a
// file, a part of one (its line also has the whole file's size), or the
// sizes of folders as JSON, which take longer than files-do may.
func sendFile(r files.Rules, q files.Request, out io.Writer) error {
	switch q.Op {
	case files.OpGet, files.OpPart:
	case files.OpCopy:
		return copyFiles(r, q, out)
	case files.OpSizes:
		v, err := r.Sizes(q.Path)
		if err != nil {
			return err
		}
		b, err := json.Marshal(v)
		if err == nil {
			_, err = fmt.Fprintf(out, "%d\n%s", len(b), b)
		}
		return err
	default:
		return errors.New("not a download")
	}
	f, size, err := r.Open(q.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	if q.Op == files.OpPart {
		whole := size
		from := min(q.From, whole)
		if from < 0 {
			from = max(0, whole+from)
		}
		if size = whole - from; q.Length > 0 {
			size = min(size, q.Length)
		}
		if _, err := f.Seek(from, io.SeekStart); err != nil {
			return err
		}
		if _, err := fmt.Fprintln(out, size, whole); err != nil {
			return err
		}
	} else if _, err := fmt.Fprintln(out, size); err != nil {
		return err
	}
	// As long as it said, also if the file grows meanwhile.
	n, err := io.Copy(out, io.LimitReader(f, size))
	if err == nil && n != size {
		err = errors.New("the file got shorter while it was read")
	}
	return err
}
