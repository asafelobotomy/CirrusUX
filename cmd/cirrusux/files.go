package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// The file manager (docs/FILES.md). A path on the server starts with /.

type entry struct {
	Name     string    `json:"name"`
	Type     string    `json:"type"`
	Size     uint64    `json:"size"`
	Modified time.Time `json:"modified"`
	Owner    string    `json:"owner"`
	Mode     string    `json:"mode"`
}

type places struct {
	Drives []struct {
		Path     string `json:"path"`
		Label    string `json:"label"`
		Locked   string `json:"locked"`
		DiskSize uint64 `json:"diskSize"`
		DiskFree uint64 `json:"diskFree"`
	} `json:"drives"`
	Deleted []struct {
		ID   string    `json:"id"`
		Path string    `json:"path"`
		Size uint64    `json:"size"`
		At   time.Time `json:"at"`
	} `json:"deleted"`
}

func filesCmd(t *tool, args []string) error {
	usage := usagef("use it as: cirrusux files [PATH|get PATH|put FILE… PATH|folder PATH|move PATH TO|delete PATH|deleted|restore ID]. A path on the server starts with /")
	what := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "/") {
		what, args = args[0], args[1:]
	}
	want := map[string]int{"": len(args), "get": 1, "folder": 1, "move": 2, "delete": 1, "deleted": 0, "restore": 1, "put": max(2, len(args))}
	n, ok := want[what]
	if !ok || n != len(args) || what == "" && n > 1 {
		return usage
	}
	remote := args
	switch what {
	case "put":
		remote = args[n-1:]
	case "restore":
		remote = nil
	}
	for _, p := range remote {
		if !strings.HasPrefix(p, "/") {
			return usage
		}
	}
	if t.flags.on("output") && what != "get" {
		return usagef("--output goes with cirrusux files get")
	}
	_, s, err := t.pick()
	if err != nil {
		return err
	}
	c := newClient(s)
	switch what {
	case "":
		if len(args) == 0 {
			return t.drives(c)
		}
		return t.folder(c, args[0])
	case "get":
		return t.fileGet(c, args[0])
	case "put":
		return t.filePut(c, args[:n-1], args[n-1])
	case "folder":
		return t.finish(t.act(c, "files_folder", map[string]string{"file": path.Clean(args[0])}))
	case "move":
		return t.finish(t.act(c, "files_move", map[string]string{"file": path.Clean(args[0]), "to": path.Clean(args[1])}))
	case "delete":
		return t.finish(t.act(c, "files_delete", map[string]string{"file": path.Clean(args[0])}))
	case "deleted":
		return t.deleted(c)
	}
	return t.restore(c, args[0])
}

// read takes an action that only looks, whose answer is JSON.
func (t *tool) read(c *client, action string, args map[string]string, v any) error {
	o, err := t.act(c, action, args)
	if err != nil {
		return err
	}
	if len(o.Output) == 0 || json.Unmarshal([]byte(o.Output[0]), v) != nil {
		return errors.New("the server's answer isn't readable")
	}
	return nil
}

func (t *tool) drives(c *client) error {
	var p places
	if err := t.read(c, "files_places", nil, &p); err != nil {
		return err
	}
	if t.flags.on("json") {
		return t.printJSON(p.Drives)
	}
	rows := [][]string{}
	for _, d := range p.Drives {
		rows = append(rows, []string{d.Path, d.Label, size(d.DiskFree) + " of " + size(d.DiskSize), d.Locked})
	}
	t.table([]string{"FOLDER", "NAME", "FREE", ""}, rows)
	return nil
}

func (t *tool) folder(c *client, p string) error {
	var l struct {
		Path    string  `json:"path"`
		Entries []entry `json:"entries"`
		Total   int     `json:"total"`
	}
	if err := t.read(c, "files_list", map[string]string{"file": path.Clean(p)}, &l); err != nil {
		return err
	}
	if t.flags.on("json") {
		return t.printJSON(l)
	}
	rows := [][]string{}
	for _, e := range l.Entries {
		name, much := e.Name, size(e.Size)
		switch e.Type {
		case "folder":
			name, much = name+"/", ""
		case "file":
		default:
			much = e.Type
		}
		rows = append(rows, []string{name, much, ago(e.Modified, time.Now()), e.Owner, e.Mode})
	}
	t.table([]string{"NAME", "SIZE", "CHANGED", "OWNER", "MODE"}, rows)
	if l.Total > len(l.Entries) {
		fmt.Fprintf(t.err, "The first %d of %d.\n", len(l.Entries), l.Total)
	}
	return nil
}

func (t *tool) fileGet(c *client, p string) error {
	p = path.Clean(p)
	name := path.Base(p)
	if !t.flags.on("output") && (name != filepath.Base(name) || !filepath.IsLocal(name)) {
		return usagef("%q can't be a file's name here, so give one with --output", name)
	}
	return t.download(c, "/api/files/download?path="+url.QueryEscape(p), name)
}

// filePut sends files into the folder to, or one file under that name.
func (t *tool) filePut(c *client, names []string, to string) error {
	for _, n := range names {
		if fi, err := os.Stat(n); err != nil {
			return err
		} else if !fi.Mode().IsRegular() {
			return usagef("%s isn't a file", n)
		}
	}
	into := path.Clean(to)
	folder := len(names) > 1 || strings.HasSuffix(to, "/")
	if !folder {
		var l struct{}
		err := t.read(c, "files_list", map[string]string{"file": into}, &l)
		var e exitError
		if errors.As(err, &e) {
			return err // it may not, or the server sleeps
		}
		folder = err == nil
	}
	at := func(n string) string {
		if folder {
			return path.Join(into, filepath.Base(n))
		}
		return into
	}
	var where []string
	for _, n := range names {
		where = append(where, at(n))
	}
	if err := t.change(c, "Upload "+strings.Join(where, ", ")); err != nil {
		return err
	}
	for _, n := range names {
		if err := uploadOne(c, "/api/files/upload?path="+url.QueryEscape(at(n)), n); err != nil {
			return fmt.Errorf("%s: %w", n, err)
		}
		fmt.Fprintf(t.err, "Uploaded %s.\n", clean(at(n)))
	}
	return nil
}

func (t *tool) deleted(c *client) error {
	var p places
	if err := t.read(c, "files_places", nil, &p); err != nil {
		return err
	}
	if t.flags.on("json") {
		return t.printJSON(p.Deleted)
	}
	rows := [][]string{}
	for _, d := range p.Deleted {
		rows = append(rows, []string{d.ID, d.Path, size(d.Size), ago(d.At, time.Now())})
	}
	t.table([]string{"ID", "WAS", "SIZE", "DELETED"}, rows)
	return nil
}

func (t *tool) restore(c *client, id string) error {
	var p places
	if err := t.read(c, "files_places", nil, &p); err != nil {
		return err
	}
	for _, d := range p.Deleted {
		if d.ID == id {
			return t.finish(t.act(c, "files_restore", map[string]string{"trash": id, "file": d.Path}))
		}
	}
	return usagef("there is no deleted file %q. cirrusux files deleted lists them", id)
}
