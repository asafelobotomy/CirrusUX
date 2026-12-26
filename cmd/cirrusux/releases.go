package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type release struct {
	ID         string    `json:"id"`
	Tag        string    `json:"tag"`
	Title      string    `json:"title"`
	Notes      string    `json:"notes"`
	Draft      bool      `json:"draft"`
	Prerelease bool      `json:"prerelease"`
	Latest     bool      `json:"latest"`
	Created    time.Time `json:"created"`
	Files      []struct {
		Name   string `json:"name"`
		Size   uint64 `json:"size"`
		SHA256 string `json:"sha256"`
	} `json:"files"`
}

const releasesUsage = "use it as: cirrusux releases [create TAG [FILE…]|show TAG|upload TAG FILE…|download TAG [FILE…]|publish TAG|delete TAG]"

func releases(t *tool, args []string) error {
	c, repo, err := t.aRepo()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return t.releaseList(c, repo)
	}
	if len(args) == 1 {
		return usagef(releasesUsage)
	}
	what, tag, files := args[0], args[1], args[2:]
	if what == "create" {
		return t.releaseCreate(c, repo, tag, files)
	}
	list, err := c.releases(repo)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(r release) bool { return r.Tag == tag || tag == "latest" && r.Latest })
	if i < 0 {
		return fmt.Errorf("%s has no release %s", repo, tag)
	}
	r := list[i]
	switch {
	case what == "upload" && len(files) > 0:
		if err := t.change(c, "Add "+strings.Join(files, ", ")+" to the release "+r.Tag+" of "+repo); err != nil {
			return err
		}
		return t.upload(c, repo, r, files)
	case what == "download":
		return t.releaseDownload(c, repo, r, files)
	case len(files) > 0:
		return usagef(releasesUsage)
	case what == "show":
		return t.releaseShow(r)
	case what == "publish":
		if !r.Draft {
			return errors.New("that release isn't a draft")
		}
		if err := t.change(c, "Publish the draft release "+r.Tag+" of "+repo); err != nil {
			return err
		}
		if err := c.call(context.Background(), "PUT", repoPath(repo, "releases", r.ID), map[string]bool{"draft": false}, nil); err != nil {
			return err
		}
		fmt.Fprintf(t.err, "Released %s.\n", r.Tag)
		return nil
	case what == "delete":
		return t.finish(t.act(c, "git_release_delete", map[string]string{"name": repo, "id": r.ID, "tag": r.Tag}))
	}
	return usagef(releasesUsage)
}

func (c *client) releases(repo string) ([]release, error) {
	var list []release
	err := c.call(context.Background(), "GET", repoPath(repo, "releases"), nil, &list)
	return list, err
}

func (t *tool) releaseList(c *client, repo string) error {
	list, err := c.releases(repo)
	if err != nil {
		return err
	}
	if t.flags.on("json") {
		return t.printJSON(list)
	}
	rows := [][]string{}
	for _, r := range list {
		rows = append(rows, []string{r.Tag, r.kind(), r.Title, fmt.Sprint(len(r.Files)), ago(r.Created, time.Now())})
	}
	t.table([]string{"TAG", "KIND", "TITLE", "FILES", "MADE"}, rows)
	return nil
}

func (r release) kind() string {
	switch {
	case r.Draft:
		return "draft"
	case r.Latest:
		return "latest"
	case r.Prerelease:
		return "prerelease"
	}
	return "release"
}

func (t *tool) releaseShow(r release) error {
	if t.flags.on("json") {
		return t.printJSON(r)
	}
	t.print(fmt.Sprintf("%s  %s\n%s, made %s\n\n%s\n", r.Tag, r.Title, r.kind(), ago(r.Created, time.Now()), strings.TrimSpace(r.Notes)))
	if len(r.Files) > 0 {
		t.print("\n")
		rows := [][]string{}
		for _, f := range r.Files {
			rows = append(rows, []string{f.Name, size(f.Size), f.SHA256})
		}
		t.table([]string{"FILE", "SIZE", "SHA256"}, rows)
	}
	return nil
}

func (t *tool) releaseCreate(c *client, repo, tag string, files []string) error {
	for _, f := range files {
		if fi, err := os.Stat(f); err != nil {
			return err
		} else if !fi.Mode().IsRegular() {
			return usagef("%s isn't a file", f)
		}
	}
	// With files it starts as a draft, so nobody sees it half filled.
	draft := t.flags.on("draft")
	in := map[string]any{"tag": tag, "target": t.flags["ref"], "draft": draft || len(files) > 0}
	if t.flags.on("title") {
		in["title"] = t.flags["title"]
	}
	if t.flags.on("notes") {
		b, err := t.readAll(t.flags["notes"])
		if err != nil {
			return err
		}
		in["notes"] = string(b)
	}
	what := "Release " + repo + " " + tag
	if draft {
		what = "Make a draft release of " + repo + " " + tag
	}
	if ref := t.flags["ref"]; ref != "" {
		what += ", from " + ref
	}
	if len(files) > 0 {
		what += ", with " + strings.Join(files, ", ")
	}
	if err := t.change(c, what); err != nil {
		return err
	}
	var r release
	if err := c.call(context.Background(), "POST", repoPath(repo, "releases"), in, &r); err != nil {
		return err
	}
	if len(files) > 0 {
		if err := t.upload(c, repo, r, files); err != nil {
			return fmt.Errorf("the release is still a draft: %w", err)
		}
		if !draft {
			if err := c.call(context.Background(), "PUT", repoPath(repo, "releases", r.ID), map[string]bool{"draft": false}, &r); err != nil {
				return fmt.Errorf("the release is still a draft: %w", err)
			}
		}
	}
	if t.flags.on("json") {
		return t.printJSON(r)
	}
	fmt.Fprintf(t.err, "Made %s.\n", clean(r.Tag))
	return nil
}

func (t *tool) upload(c *client, repo string, r release, files []string) error {
	for _, name := range files {
		if err := uploadOne(c, repoPath(repo, "releases", r.ID, "files", filepath.Base(name)), name); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		fmt.Fprintf(t.err, "Added %s.\n", filepath.Base(name))
	}
	return nil
}

func uploadOne(c *client, path, name string) error {
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	res, err := c.send(context.Background(), "PUT", path, f, "application/octet-stream")
	if err != nil {
		return err
	}
	return res.Body.Close()
}

func (t *tool) releaseDownload(c *client, repo string, r release, names []string) error {
	if len(names) == 0 {
		for _, f := range r.Files {
			names = append(names, f.Name)
		}
	}
	if len(names) == 0 {
		return errors.New("that release has no files")
	}
	if len(names) > 1 && t.flags.on("output") {
		return usagef("--output is for one file")
	}
	for _, n := range names {
		if n != filepath.Base(n) || !filepath.IsLocal(n) {
			return fmt.Errorf("%q isn't a file's name", n)
		}
		if err := t.download(c, repoPath(repo, "releases", r.ID, "files", n), n); err != nil {
			return err
		}
	}
	return nil
}

// readAll reads a file, or standard input for "-".
func (t *tool) readAll(name string) ([]byte, error) {
	if name != "-" {
		return os.ReadFile(name)
	}
	return io.ReadAll(t.in)
}

// secrets are the values a repository's builds can ask for.
func secrets(t *tool, args []string) error {
	if len(args) != 0 && (len(args) != 2 || args[0] != "set" && args[0] != "remove") {
		return usagef("use it as: cirrusux secrets [set|remove NAME]")
	}
	c, repo, err := t.aRepo()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		var list []struct {
			Name    string    `json:"name"`
			Updated time.Time `json:"updated"`
		}
		if err := c.call(context.Background(), "GET", repoPath(repo, "secrets"), nil, &list); err != nil {
			return err
		}
		if t.flags.on("json") {
			return t.printJSON(list)
		}
		rows := [][]string{}
		for _, s := range list {
			rows = append(rows, []string{s.Name, ago(s.Updated, time.Now())})
		}
		t.table([]string{"NAME", "SET"}, rows)
		return nil
	}
	path := repoPath(repo, "secrets", args[1])
	if args[0] == "remove" {
		fmt.Fprintf(t.err, "Delete the build secret %s of %s for good.\n", clean(args[1]), clean(repo))
		if err := t.confirm(args[1]); err != nil {
			return err
		}
		if err := c.call(context.Background(), "DELETE", path, nil, nil); err != nil {
			return err
		}
		fmt.Fprintln(t.err, "Deleted.")
		return nil
	}
	value, err := t.hidden(args[1])
	if err != nil {
		return err
	}
	if err := c.call(context.Background(), "PUT", path, map[string]string{"value": value}, nil); err != nil {
		return err
	}
	fmt.Fprintf(t.err, "Set %s for builds of %s.\n", args[1], repo)
	return nil
}

// hidden reads a value from standard input: all of it from a file or a
// program, one line from a person, who doesn't see it on the screen.
// Typing it is the yes to setting it; from a program, --yes is.
func (t *tool) hidden(name string) (string, error) {
	if !t.canAsk() {
		if !t.flags.on("yes") {
			return "", usagef("this changes something, so it needs --yes when nobody is there to ask")
		}
		b, err := io.ReadAll(io.LimitReader(t.in, 1<<20))
		return strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r"), err
	}
	fmt.Fprintf(t.err, "Value of %s (it isn't shown): ", clean(name))
	defer fmt.Fprintln(t.err)
	if echo(false) == nil {
		defer func() { _ = echo(true) }()
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, os.Interrupt)
		defer signal.Stop(stop)
		go func() {
			<-stop
			_ = echo(true)
			os.Exit(exitFailed)
		}()
	}
	v := readLine(bufio.NewReader(t.in))
	if v == "" {
		return "", errNotDone
	}
	return v, nil
}

// echo turns showing what is typed on or off, where stty can.
func echo(on bool) error {
	arg := "-echo"
	if on {
		arg = "echo"
	}
	cmd := exec.Command("stty", arg)
	cmd.Stdin = os.Stdin
	return cmd.Run()
}
