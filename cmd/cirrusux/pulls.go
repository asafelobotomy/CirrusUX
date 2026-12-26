package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type pull struct {
	Number  int        `json:"number"`
	Title   string     `json:"title"`
	Body    string     `json:"body"`
	Base    string     `json:"base"`
	Head    string     `json:"head"`
	State   string     `json:"state"`
	Author  string     `json:"author"`
	Opened  time.Time  `json:"opened"`
	Updated time.Time  `json:"updated"`
	Wait    *struct{}  `json:"wait,omitempty"`
	Notes   []pullNote `json:"notes,omitempty"`
	Changes struct {
		Ahead int `json:"ahead"`
		Files []struct {
			Path string `json:"path"`
		} `json:"files"`
	} `json:"changes"`
	Merge *struct {
		Clean   bool     `json:"clean"`
		Clashes []string `json:"clashes"`
	} `json:"merge"`
	MustWait bool `json:"mustWait"`
}

type pullNote struct {
	At   time.Time `json:"at"`
	Who  string    `json:"who"`
	Body string    `json:"body"`
}

const prUsage = "use it as: cirrusux pr [create|show N|merge N|close N|reopen N|comment N TEXT]"

func pr(t *tool, args []string) error {
	c, repo, err := t.aRepo()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return t.pullList(c, repo)
	}
	if args[0] == "create" && len(args) == 1 {
		return t.pullCreate(c, repo)
	}
	n := 0
	if len(args) > 1 {
		n, _ = strconv.Atoi(strings.TrimPrefix(args[1], "#"))
	}
	if n < 1 || len(args) > 2 && args[0] != "comment" || len(args) != 3 && args[0] == "comment" {
		return usagef(prUsage)
	}
	at := repoPath(repo, "pulls", strconv.Itoa(n))
	name := fmt.Sprintf("pull request %d of %s", n, repo)
	switch args[0] {
	case "show":
		return t.pullShow(c, "GET", at, nil)
	case "merge":
		return t.pullMerge(c, repo, n)
	case "close", "reopen":
		if err := t.change(c, map[string]string{"close": "Close ", "reopen": "Reopen "}[args[0]]+name); err != nil {
			return err
		}
		return t.pullShow(c, "PUT", at, map[string]string{"state": map[string]string{"close": "closed", "reopen": "open"}[args[0]]})
	case "comment":
		if err := t.change(c, "Add a note to "+name); err != nil {
			return err
		}
		return t.pullShow(c, "POST", at+"/notes", map[string]string{"body": args[2]})
	}
	return usagef(prUsage)
}

func (t *tool) pullList(c *client, repo string) error {
	var list []pull
	if err := c.call(context.Background(), "GET", repoPath(repo, "pulls"), nil, &list); err != nil {
		return err
	}
	shown := []pull{}
	for _, p := range list {
		if p.State == "open" || t.flags.on("all") {
			shown = append(shown, p)
		}
	}
	if t.flags.on("json") {
		return t.printJSON(shown)
	}
	rows := [][]string{}
	for _, p := range shown {
		rows = append(rows, []string{strconv.Itoa(p.Number), p.stateWords(), p.Head + " → " + p.Base, p.Title, ago(p.Updated, time.Now())})
	}
	t.table([]string{"NUMBER", "STATE", "BRANCHES", "TITLE", "CHANGED"}, rows)
	return nil
}

func (p pull) stateWords() string {
	if p.State == "open" && p.Wait != nil {
		return "waits for builds"
	}
	return p.State
}

// pullShow makes a request that answers with a pull request, and shows it.
func (t *tool) pullShow(c *client, method, path string, in any) error {
	if t.flags.on("json") {
		var raw any
		if err := c.call(context.Background(), method, path, in, &raw); err != nil {
			return err
		}
		return t.printJSON(raw)
	}
	var p pull
	if err := c.call(context.Background(), method, path, in, &p); err != nil {
		return err
	}
	now := time.Now()
	t.print(fmt.Sprintf("%d  %s\n%s, %s → %s, opened %s by %s\n", p.Number, p.Title, p.stateWords(), p.Head, p.Base, ago(p.Opened, now), p.Author))
	t.print(fmt.Sprintf("Commits: %d, files changed: %d\n", p.Changes.Ahead, len(p.Changes.Files)))
	switch m := p.Merge; {
	case m == nil:
	case !m.Clean && len(m.Clashes) > 0:
		t.print("It can't be merged: both sides changed " + strings.Join(m.Clashes, ", ") + "\n")
	case !m.Clean:
		t.print("It can't be merged as it is\n")
	case p.MustWait:
		t.print("It can be merged once its builds pass (--after-builds)\n")
	default:
		t.print("It can be merged\n")
	}
	if p.Body != "" {
		t.print("\n" + strings.TrimSpace(p.Body) + "\n")
	}
	for _, n := range p.Notes {
		t.print(fmt.Sprintf("\n%s, %s:\n%s\n", n.Who, ago(n.At, now), strings.TrimSpace(n.Body)))
	}
	return nil
}

func (t *tool) pullCreate(c *client, repo string) error {
	in := map[string]string{"title": t.flags["title"], "body": t.flags["body"], "base": t.flags["base"], "head": t.flags["head"]}
	if in["base"] == "" {
		var r repoInfo
		if err := c.call(context.Background(), "GET", repoPath(repo), nil, &r); err != nil {
			return err
		}
		in["base"] = r.DefaultBranch
	}
	here := t.repoHere(c.server) == repo
	if in["head"] == "" && here {
		in["head"], _ = t.runGit("branch", "--show-current")
	}
	if in["head"] == "" {
		return usagef("say which branch to bring with --head BRANCH")
	}
	if in["title"] == "" && here {
		in["title"], _ = t.runGit("log", "-1", "--format=%s", in["head"], "--")
	}
	if in["title"] == "" {
		return usagef("give it a title with --title TEXT")
	}
	if err := t.change(c, fmt.Sprintf("Open the pull request %q in %s, to bring %s into %s", in["title"], repo, in["head"], in["base"])); err != nil {
		return err
	}
	return t.pullShow(c, "POST", repoPath(repo, "pulls"), in)
}

func (t *tool) pullMerge(c *client, repo string, n int) error {
	args := map[string]string{"name": repo, "number": strconv.Itoa(n), "method": "merge"}
	if t.flags.on("method") {
		args["method"] = t.flags["method"]
	}
	action := "git_pull_merge"
	if t.flags.on("after-builds") {
		action = "git_pull_wait"
	}
	return t.finish(t.act(c, action, args))
}
