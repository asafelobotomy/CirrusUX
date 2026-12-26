// cirrusux is the command line tool: everything the panel does, but for
// changing who signs in, from a terminal or a script (docs/CLI.md). It
// talks only to the gateway, with a key of its own that the panel can
// cut off.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"cirrusux/internal/version"
)

// What the exit code says.
const (
	exitFailed  = 1 // it was tried and went wrong
	exitUsage   = 2 // the command was wrong, or needs an answer nobody can give
	exitRefused = 3 // this key may not
	exitSignin  = 4 // there is no key, or it isn't accepted
	exitAsleep  = 5 // the server is asleep
)

// exitError is a failure with its own exit code.
type exitError struct {
	code int
	msg  string
}

func (e exitError) Error() string { return e.msg }

func usagef(format string, a ...any) error { return exitError{exitUsage, fmt.Sprintf(format, a...)} }

// tool is one run, with what tests replace.
type tool struct {
	in       io.Reader
	out, err io.Writer
	getenv   func(string) string
	// asks: somebody is there to answer a question.
	asks bool
	// screen: what is printed goes to a terminal, not to a file or program.
	screen bool
	dir    string // where the settings are kept
	browse func(url string) error

	flags flags
}

type command struct {
	name, args, about string
	flags             []string // the flags it takes besides everyFlag
	run               func(t *tool, args []string) error
}

var commands []command

func init() {
	commands = []command{
		{"login", "ADDRESS", "Sign in to a server through the browser", []string{"name", "key", "fingerprint"}, login},
		{"logout", "", "Sign out, and remove this computer's key", nil, logout},
		{"servers", "[use NAME]", "List your servers, or choose the usual one", nil, servers},
		{"status", "", "Show how the server is doing", nil, status},
		{"apps", "[start|stop|restart NAME]", "List the apps' containers, or act on one", nil, apps},
		{"backup", "[run]", "Show the backups, or start one", []string{"wait"}, backup},
		{"wake", "", "Wake the server", []string{"wait"}, wake},
		{"sleep", "", "Put the server to sleep", nil, sleepNow},
		{"awake", "30|120|forever|off", "Keep the server awake, in minutes", nil, awake},
		{"logs", "NAME", "Show an app's recent log", []string{"lines"}, logs},
		{"activity", "", "Show what was changed lately", []string{"limit"}, activity},
		{"repos", "[create NAME|clone NAME [FOLDER]]", "List the Git repositories, make one or clone one", nil, repos},
		{"pr", "[create|show N|merge N|close N|reopen N|comment N TEXT]", "Pull requests", []string{"repo", "all", "title", "body", "base", "head", "method", "after-builds"}, pr},
		{"builds", "[run|show|log|again|cancel|files] [BUILD]", "Builds; without BUILD, the newest", []string{"repo", "all", "ref", "pipeline", "wait", "follow", "output"}, builds},
		{"releases", "[create|show|upload|download|publish|delete] TAG [FILE…]", "Releases and their files", []string{"repo", "ref", "title", "notes", "draft", "output"}, releases},
		{"secrets", "[set NAME|remove NAME]", "Values a repository's builds can use", []string{"repo"}, secrets},
		{"git", "setup|remove", "Let git sign in with this tool", nil, git},
		{"actions", "[ACTION]", "List every action, or explain one", nil, actions},
		{"do", "ACTION [NAME=VALUE…]", "Take any action by name", nil, do},
		{"api", "[METHOD] PATH", "Call any of the panel's addresses", []string{"data"}, apiCall},
		{"version", "", "Show the version", nil, func(t *tool, _ []string) error {
			fmt.Fprintln(t.out, "cirrusux", version.String())
			return nil
		}},
	}
}

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = ""
	}
	t := &tool{in: os.Stdin, out: os.Stdout, err: os.Stderr, getenv: os.Getenv, asks: isTerminal(os.Stdin) && isTerminal(os.Stderr), screen: isTerminal(os.Stdout), dir: dir, browse: openBrowser}
	os.Exit(t.main(os.Args[1:]))
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0 && f.Name() != os.DevNull
}

func (t *tool) main(args []string) int {
	err := t.run(args)
	if err == nil {
		return 0
	}
	fmt.Fprintln(t.err, "cirrusux:", clean(err.Error()))
	var e exitError
	if errors.As(err, &e) {
		return e.code
	}
	return exitFailed
}

func (t *tool) run(args []string) error {
	rest, f, err := parseFlags(args)
	if err != nil {
		return err
	}
	t.flags = f
	if len(rest) > 0 && rest[0] == "help" {
		rest, f["help"] = rest[1:], "yes"
	}
	if len(rest) == 0 {
		if f.on("version") {
			rest = []string{"version"}
		} else {
			t.help()
			if f.on("help") {
				return nil
			}
			return usagef("say what to do")
		}
	}
	if rest[0] == "git-credential" {
		return gitCredential(t, rest[1:]) // git runs this, not a person
	}
	i := slices.IndexFunc(commands, func(c command) bool { return c.name == rest[0] })
	if i < 0 {
		return usagef("there is no command %q. cirrusux help lists them", rest[0])
	}
	c := commands[i]
	if f.on("help") {
		fmt.Fprintf(t.out, "cirrusux %s\n\n%s.\n", strings.TrimSpace(c.name+" "+c.args), c.about)
		for _, name := range append(slices.Clone(c.flags), everyFlag...) {
			fmt.Fprintf(t.out, "  %-20s %s\n", flagForm(name), flagAbout[name])
		}
		return nil
	}
	for name := range f {
		if !slices.Contains(everyFlag, name) && !slices.Contains(c.flags, name) {
			return usagef("%s doesn't take --%s", c.name, name)
		}
	}
	return c.run(t, rest[1:])
}

func (t *tool) help() {
	fmt.Fprint(t.out, "cirrusux: your CirrusUX server from the command line\n\n")
	for _, c := range commands {
		use := c.name + " " + c.args
		if len(use) > 36 {
			use = c.name + " …"
		}
		fmt.Fprintf(t.out, "  %-37s %s\n", use, c.about)
	}
	fmt.Fprint(t.out, "\ncirrusux help COMMAND says more. The guide is docs/CLI.md.\n")
}

// ---- flags ----

// flags are those given: a switch's value is "yes".
type flags map[string]string

func (f flags) on(name string) bool { return f[name] != "" }

// everyFlag are the flags that every command takes.
var everyFlag = []string{"json", "yes", "confirm", "no-input", "server", "help"}

var flagAbout = map[string]string{
	"json":         "Print JSON, for scripts",
	"yes":          "Don't ask before a change",
	"confirm":      "Confirm a change that can't be undone, by its name",
	"no-input":     "Never ask anything: fail instead",
	"server":       "Use this server instead of the usual one",
	"help":         "Explain the command",
	"version":      "Show the version",
	"name":         "What to call this computer in the panel",
	"key":          "Read a key made in the panel from standard input",
	"fingerprint":  "Accept the certificate with this fingerprint",
	"wait":         "Wait until it is finished",
	"lines":        "How many lines, up to 1000",
	"limit":        "How many entries, up to 1000",
	"data":         "Send this file, or - for standard input",
	"repo":         "The repository, instead of the one this folder is a clone of",
	"all":          "Show closed pull requests, or every repository's builds",
	"title":        "Its title",
	"body":         "What it is about",
	"base":         "The branch it goes into, instead of the default one",
	"head":         "The branch it brings, instead of the one checked out",
	"method":       "How to merge: merge, squash or forward",
	"after-builds": "Merge once its builds have passed",
	"ref":          "The branch, tag or commit, instead of the default branch",
	"pipeline":     "Run .cirrus/NAME.yml instead of .cirrus/build.yml",
	"follow":       "Go on showing it until the build ends",
	"output":       "Save it as this file, or - for standard output",
	"notes":        "Take the notes from this file, or - for standard input",
	"draft":        "Make a draft, which only you see",
}

// flagTakes are the flags with a value, and what stands for it in the help.
var flagTakes = map[string]string{"confirm": "NAME", "server": "NAME", "name": "NAME", "fingerprint": "SHA256", "lines": "N", "limit": "N", "data": "FILE",
	"repo": "NAME", "title": "TEXT", "body": "TEXT", "base": "BRANCH", "head": "BRANCH", "method": "HOW", "ref": "REF", "pipeline": "NAME", "output": "FILE", "notes": "FILE"}

func flagForm(name string) string {
	if v := flagTakes[name]; v != "" {
		return "--" + name + " " + v
	}
	return "--" + name
}

var shortFlags = map[string]string{"-y": "--yes", "-h": "--help"}

// parseFlags takes the flags out of a command line, wherever they stand.
// After -- everything is an argument.
func parseFlags(args []string) ([]string, flags, error) {
	f := flags{}
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return append(rest, args[i+1:]...), f, nil
		}
		if long := shortFlags[a]; long != "" {
			a = long
		}
		if len(a) < 2 || a[0] != '-' {
			rest = append(rest, a)
			continue
		}
		name, value, given := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		if !strings.HasPrefix(a, "--") || flagAbout[name] == "" {
			return nil, nil, usagef("there is no flag %s", a)
		}
		switch takes := flagTakes[name] != ""; {
		case !takes && given:
			return nil, nil, usagef("--%s takes no value", name)
		case !takes:
			value = "yes"
		case !given:
			if i++; i >= len(args) {
				return nil, nil, usagef("--%s needs a value", name)
			}
			value = args[i]
		}
		if value == "" {
			return nil, nil, usagef("--%s needs a value", name)
		}
		f[name] = value
	}
	return rest, f, nil
}
