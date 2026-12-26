package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Repositories, and which one a command is about.

type repoInfo struct {
	Name          string     `json:"name"`
	Description   string     `json:"description"`
	DefaultBranch string     `json:"defaultBranch"`
	Empty         bool       `json:"empty"`
	LastCommit    *time.Time `json:"lastCommit"`
	CloneURL      string     `json:"cloneUrl"`
}

func repos(t *tool, args []string) error {
	if len(args) == 2 && args[0] == "create" {
		return t.simple("git_create", map[string]string{"name": args[1]})
	}
	if len(args) != 0 && (args[0] != "clone" || len(args) < 2 || len(args) > 3) {
		return usagef("use it as: cirrusux repos [create NAME|clone NAME [FOLDER]]")
	}
	name, s, err := t.pick()
	if err != nil {
		return err
	}
	c := newClient(s)
	if len(args) > 0 {
		return t.clone(name, c, args[1], args[2:])
	}
	var list []repoInfo
	if err := c.call(context.Background(), "GET", "/api/git/repos", nil, &list); err != nil {
		return err
	}
	if t.flags.on("json") {
		return t.printJSON(list)
	}
	rows := [][]string{}
	for _, r := range list {
		when := "empty"
		if r.LastCommit != nil {
			when = ago(*r.LastCommit, time.Now())
		}
		rows = append(rows, []string{r.Name, when, r.Description})
	}
	t.table([]string{"NAME", "CHANGED", "ABOUT"}, rows)
	return nil
}

// clone runs git clone. What git needs to sign in goes into the clone's
// own settings, so fetching and pushing there work too.
func (t *tool) clone(server string, c *client, name string, folder []string) error {
	var r repoInfo
	if err := c.call(context.Background(), "GET", "/api/git/repos/"+url.PathEscape(name), nil, &r); err != nil {
		return err
	}
	p, err := c.gitPass()
	if err != nil {
		return err
	}
	if !strings.HasPrefix(r.CloneURL, p.URL+"/git/") {
		return fmt.Errorf("the panel's answer isn't readable: it says to clone from %s", clean(r.CloneURL))
	}
	if err := t.keepGitURL(server, p.URL); err != nil {
		return err
	}
	conf, err := t.gitConfig(c, p.URL)
	if err != nil {
		return err
	}
	args := []string{"clone"}
	for _, kv := range conf {
		args = append(args, "-c", kv[0]+"="+kv[1])
	}
	cmd := exec.Command("git", append(append(args, "--", r.CloneURL), folder...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, t.err, t.err
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git clone: %w", err)
	}
	return nil
}

// aRepo is what a command about one repository starts with: the server,
// and --repo's or the one this folder is a clone of.
func (t *tool) aRepo() (*client, string, error) {
	_, s, err := t.pick()
	if err != nil {
		return nil, "", err
	}
	c := newClient(s)
	if t.flags.on("repo") {
		return c, t.flags["repo"], nil
	}
	if name := t.repoHere(s); name != "" {
		return c, name, nil
	}
	return nil, "", usagef("this folder isn't a clone from %s, so say which repository with --repo NAME", s.URL)
}

// repoHere is the repository this folder is a clone of, "" if of none on
// this server. origin counts before other remotes.
func (t *tool) repoHere(s server) string {
	out, err := t.runGit("config", "--get-regexp", `^remote\..*\.url$`)
	if err != nil {
		return ""
	}
	found := ""
	for line := range strings.Lines(out) {
		key, at, _ := strings.Cut(strings.TrimSpace(line), " ")
		u, err := url.Parse(at)
		if err != nil {
			continue
		}
		name, isGit := strings.CutPrefix(u.Path, "/git/")
		base := u.Scheme + "://" + strings.ToLower(u.Host)
		if !isGit || base != s.URL && base != s.Git {
			continue
		}
		if name = strings.TrimSuffix(strings.TrimSuffix(name, "/"), ".git"); key == "remote.origin.url" {
			return name
		} else if found == "" {
			found = name
		}
	}
	return found
}

func repoPath(repo string, more ...string) string {
	p := "/api/git/repos/" + url.PathEscape(repo)
	for _, m := range more {
		p += "/" + url.PathEscape(m)
	}
	return p
}

// change asks before something that isn't an action of its own.
func (t *tool) change(c *client, what string) error {
	u, _ := url.Parse(c.URL)
	fmt.Fprintf(t.err, "%s on %s.\n", clean(what), u.Host)
	return t.confirm("")
}
