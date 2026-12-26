package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

type buildRun struct {
	ID       string     `json:"id"`
	Repo     string     `json:"repo"`
	Ref      string     `json:"ref"`
	Commit   string     `json:"commit"`
	Subject  string     `json:"subject"`
	Who      string     `json:"who"`
	Created  time.Time  `json:"created"`
	State    string     `json:"state"`
	Error    string     `json:"error,omitempty"`
	File     string     `json:"file,omitempty"`
	Started  *time.Time `json:"started,omitempty"`
	Finished *time.Time `json:"finished,omitempty"`
	Steps    []struct {
		Name     string     `json:"name"`
		State    string     `json:"state"`
		Started  *time.Time `json:"started,omitempty"`
		Finished *time.Time `json:"finished,omitempty"`
	} `json:"steps"`
	ArtifactsReady bool `json:"artifactsReady,omitempty"`
}

func (b buildRun) over() bool {
	return slices.Contains([]string{"passed", "failed", "cancelled"}, b.State)
}

func (b buildRun) name() string {
	n := b.Repo + " at " + b.Ref
	if b.File != "" {
		n += ", pipeline " + b.File
	}
	return n
}

// lasted is how long something ran, "" if it hasn't started.
func lasted(from, to *time.Time) string {
	if from == nil {
		return ""
	}
	end := time.Now()
	if to != nil {
		end = *to
	}
	return end.Sub(*from).Round(time.Second).String()
}

const buildsUsage = "use it as: cirrusux builds [run|show|log|again|cancel|files] [BUILD]"

func builds(t *tool, args []string) error {
	if len(args) == 0 {
		return t.buildList()
	}
	if args[0] == "run" && len(args) == 1 {
		return t.buildRun()
	}
	if len(args) > 2 {
		return usagef(buildsUsage)
	}
	what := map[string]func(*client, buildRun) error{"show": t.buildShow, "log": t.buildLog, "again": t.buildAgain, "cancel": t.buildCancel, "files": t.buildFiles}[args[0]]
	if what == nil {
		return usagef(buildsUsage)
	}
	c, b, err := t.aBuild(args[1:])
	if err != nil {
		return err
	}
	return what(c, b)
}

// aBuild is the build with that number, or the repository's newest.
func (t *tool) aBuild(id []string) (*client, buildRun, error) {
	if len(id) == 1 {
		_, s, err := t.pick()
		if err != nil {
			return nil, buildRun{}, err
		}
		c := newClient(s)
		b, err := c.build(id[0])
		return c, b, err
	}
	c, repo, err := t.aRepo()
	if err != nil {
		return nil, buildRun{}, err
	}
	var list []buildRun
	if err := c.call(context.Background(), "GET", repoPath(repo, "builds"), nil, &list); err != nil {
		return nil, buildRun{}, err
	}
	if len(list) == 0 {
		return nil, buildRun{}, fmt.Errorf("%s has no builds yet", repo)
	}
	return c, slices.MaxFunc(list, func(a, b buildRun) int { return a.Created.Compare(b.Created) }), nil
}

func buildPath(id string) string { return "/api/git/builds/" + url.PathEscape(id) }

func (c *client) build(id string) (buildRun, error) {
	var b buildRun
	err := c.call(context.Background(), "GET", buildPath(id), nil, &b)
	return b, err
}

// buildList shows the builds of --repo or this folder's repository, and
// of every one elsewhere.
func (t *tool) buildList() error {
	_, s, err := t.pick()
	if err != nil {
		return err
	}
	path := "/api/git/builds"
	repo := t.flags["repo"]
	if repo == "" && !t.flags.on("all") {
		repo = t.repoHere(s)
	}
	if repo != "" {
		path = repoPath(repo, "builds")
	}
	var list []buildRun
	if err := newClient(s).call(context.Background(), "GET", path, nil, &list); err != nil {
		return err
	}
	if t.flags.on("json") {
		return t.printJSON(list)
	}
	rows := [][]string{}
	for _, b := range list[:min(len(list), 30)] {
		rows = append(rows, []string{b.ID, b.State, b.name(), b.Subject, ago(b.Created, time.Now()), lasted(b.Started, b.Finished)})
	}
	t.table([]string{"BUILD", "STATE", "OF", "COMMIT", "STARTED", "TOOK"}, rows)
	return nil
}

func (t *tool) buildRun() error {
	c, repo, err := t.aRepo()
	if err != nil {
		return err
	}
	ref := t.flags["ref"]
	if ref == "" {
		// As the panel does: the default branch, not what is checked out here.
		var r repoInfo
		if err := c.call(context.Background(), "GET", repoPath(repo), nil, &r); err != nil {
			return err
		}
		ref = r.DefaultBranch
	}
	what := "Build " + repo + " at " + ref
	if p := t.flags["pipeline"]; p != "" {
		what += ", pipeline " + p
	}
	if err := t.change(c, what); err != nil {
		return err
	}
	return t.started(c, repoPath(repo, "builds"), map[string]string{"ref": ref, "pipeline": t.flags["pipeline"]})
}

func (t *tool) buildAgain(c *client, b buildRun) error {
	if err := t.change(c, "Build "+b.name()+" again"); err != nil {
		return err
	}
	return t.started(c, buildPath(b.ID)+"/again", nil)
}

// started starts a build, and with --wait follows it to its end.
func (t *tool) started(c *client, path string, in any) error {
	var b buildRun
	if err := c.call(context.Background(), "POST", path, in, &b); err != nil {
		return err
	}
	if t.flags.on("wait") {
		fmt.Fprintf(t.err, "Build %s started.\n", clean(b.ID))
		return t.follow(c, b.ID, !t.flags.on("json"))
	}
	if t.flags.on("json") {
		return t.printJSON(b)
	}
	fmt.Fprintf(t.err, "Build %s started. Follow it with: cirrusux builds log %s --follow\n", clean(b.ID), clean(b.ID))
	return nil
}

func (t *tool) buildShow(_ *client, b buildRun) error {
	if t.flags.on("json") {
		return t.printJSON(b)
	}
	t.print(fmt.Sprintf("Build %s: %s\n%s, commit %.8s: %s\nStarted %s by %s\n", b.ID, b.State, b.name(), b.Commit, b.Subject, ago(b.Created, time.Now()), b.Who))
	if b.Error != "" {
		t.print(b.Error + "\n")
	}
	if b.ArtifactsReady {
		t.print("It kept files: cirrusux builds files " + b.ID + "\n")
	}
	rows := [][]string{}
	for _, s := range b.Steps {
		rows = append(rows, []string{s.Name, s.State, lasted(s.Started, s.Finished)})
	}
	t.table([]string{"STEP", "STATE", "TOOK"}, rows)
	return nil
}

func (t *tool) buildLog(c *client, b buildRun) error {
	if t.flags.on("follow") {
		return t.follow(c, b.ID, true)
	}
	_, err := t.logFrom(c, b.ID, 0)
	return err
}

// logFrom prints a build's log from a place on, and returns where it ended.
func (t *tool) logFrom(c *client, id string, from int64) (int64, error) {
	for {
		var part struct {
			Text string `json:"text"`
			Next int64  `json:"next"`
		}
		if err := c.call(context.Background(), "GET", buildPath(id)+"/log?from="+strconv.FormatInt(from, 10), nil, &part); err != nil {
			return from, err
		}
		if part.Next <= from {
			return from, nil
		}
		t.print(part.Text)
		from = part.Next
	}
}

const followEvery = 2 * time.Second

// follow waits for a build to end, printing its log as it grows. One that
// didn't pass is an error.
func (t *tool) follow(c *client, id string, log bool) error {
	var at int64
	missed := 0
	for {
		// The state first, so that the log read after it is all there is.
		b, err := c.build(id)
		if err == nil && log {
			at, err = t.logFrom(c, id, at)
		}
		var e exitError
		switch {
		case errors.As(err, &e):
			return err
		case err != nil:
			if missed++; missed >= pollTries {
				return fmt.Errorf("lost touch. The build may still be going: cirrusux builds show %s: %w", id, err)
			}
		case b.over():
			if t.flags.on("json") && !log {
				if err := t.printJSON(b); err != nil {
					return err
				}
			}
			if b.State != "passed" {
				return errors.New(strings.TrimSuffix("the build "+map[string]string{"failed": "failed", "cancelled": "was cancelled"}[b.State]+": "+b.Error, ": "))
			}
			fmt.Fprintln(t.err, "The build passed.")
			return nil
		default:
			missed = 0
		}
		time.Sleep(followEvery)
	}
}

func (t *tool) buildCancel(c *client, b buildRun) error {
	if b.over() {
		return errors.New("the build has already ended")
	}
	if err := t.change(c, "Cancel the build of "+b.name()); err != nil {
		return err
	}
	if err := c.call(context.Background(), "POST", buildPath(b.ID)+"/cancel", nil, nil); err != nil {
		return err
	}
	fmt.Fprintln(t.err, "Cancelled.")
	return nil
}

func (t *tool) buildFiles(c *client, b buildRun) error {
	if !b.ArtifactsReady {
		return errors.New("that build has no files to download")
	}
	return t.download(c, buildPath(b.ID)+"/artifacts", b.Repo+"-"+b.ID+"-files.tar.gz")
}

// download saves an answer as --output, or under name in this folder. It
// never replaces a file unless --output names it.
func (t *tool) download(c *client, path, name string) error {
	how := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if out := t.flags["output"]; out != "" {
		name, how = out, os.O_WRONLY|os.O_CREATE|os.O_TRUNC
	}
	res, err := c.send(context.Background(), "GET", path, nil, "")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if name == "-" {
		_, err := io.Copy(t.out, res.Body)
		return err
	}
	f, err := os.OpenFile(name, how, 0o644)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, res.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("%s isn't whole: %w", name, err)
	}
	fmt.Fprintf(t.err, "Saved %s (%s).\n", name, size(uint64(n)))
	return nil
}
